package utils

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func csvTestPortHeader() string {
	return i18n.Text("测速端口", "Test Port")
}

func csvCountryHeader() string {
	return i18n.Text("国家/地区", "Country/Region")
}

// alignCSVCountryColumn 在追加前把缺少「测速端口」或「国家/地区」列的旧版 CSV 补齐：
// 表头分别在「IP 地址」右侧与「地区码」右侧插入缺失列，历史行按各自字段补齐，其余列保持原顺序。
// 只读表头判断，已对齐的文件不会被重读；空文件或无法解析的旧文件一律原样保留。
func alignCSVCountryColumn(path string) error {
	_, err := alignCSVCountryColumnWithPortPolicy(path, CSVPortPolicySeparateColumn)
	return err
}

func alignCSVCountryColumnWithPortPolicy(path string, portPolicy string) (string, error) {
	normalizedPolicy := NormalizeCSVPortPolicy(portPolicy)
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		return normalizedPolicy, nil
	}
	header, err := readCSVHeaderLine(path)
	if err != nil || len(header) == 0 {
		return normalizedPolicy, nil
	}
	_, portAligned := csvTestPortInsertColumn(header)
	_, countryAligned := csvCountryInsertColumn(header)
	if portAligned {
		normalizedPolicy = CSVPortPolicySeparateColumn
	}
	needsPortAlign := normalizedPolicy == CSVPortPolicySeparateColumn && !portAligned
	if !needsPortAlign && countryAligned {
		return normalizedPolicy, nil
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return normalizedPolicy, err
	}
	hasBOM := bytes.HasPrefix(raw, []byte(utf8BOM))
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte(utf8BOM))))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil || len(records) == 0 {
		// 读不懂的旧文件不重写：列不齐也比重写一份用户看不懂的内容安全。
		return normalizedPolicy, nil
	}

	if needsPortAlign {
		if insertPortAt, aligned := csvTestPortInsertColumn(records[0]); !aligned {
			records[0] = insertCSVCell(records[0], insertPortAt, csvTestPortHeader())
			for index := 1; index < len(records); index++ {
				records[index] = insertCSVCell(records[index], insertPortAt, "")
			}
		}
	}

	if insertAt, aligned := csvCountryInsertColumn(records[0]); !aligned {
		// 新列插在「地区码」之后，所以先取当前表头的地区码下标，插入后它仍然有效。
		coloIndex := csvHeaderColumnIndexAny(records[0], "地区码", "COLO")
		records[0] = insertCSVCell(records[0], insertAt, csvCountryHeader())
		for index := 1; index < len(records); index++ {
			country := "N/A"
			if coloIndex >= 0 && coloIndex < len(records[index]) {
				country = ColoCountryName(records[index][coloIndex])
			}
			records[index] = insertCSVCell(records[index], insertAt, country)
		}
	}

	var buffer bytes.Buffer
	if hasBOM {
		buffer.WriteString(utf8BOM)
	}
	if err := csv.NewWriter(&buffer).WriteAll(records); err != nil {
		return normalizedPolicy, err
	}
	return normalizedPolicy, replaceFileAtomically(path, buffer.Bytes(), info.Mode())
}

func readCSVHeaderLine(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	// 表头没有内嵌换行，读一行就够；整份读入留到确实需要重写时再做。
	line, err := bufio.NewReader(file).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	records, err := csv.NewReader(strings.NewReader(line)).Read()
	if err != nil {
		return nil, err
	}
	return records, nil
}

// csvTestPortInsertColumn 返回「测速端口」应写入的列下标；aligned 为 true 表示表头已有该列。
func csvTestPortInsertColumn(header []string) (index int, aligned bool) {
	if csvHeaderColumnIndexAny(header, "测速端口", "Test Port") >= 0 {
		return 0, true
	}
	if ipIndex := csvHeaderColumnIndexAny(header, "IP 地址", "IP Address"); ipIndex >= 0 {
		return ipIndex + 1, false
	}
	return 1, false
}

// csvCountryInsertColumn 返回「国家/地区」应写入的列下标；aligned 为 true 表示表头已有该列。
func csvCountryInsertColumn(header []string) (index int, aligned bool) {
	coloIndex := csvHeaderColumnIndexAny(header, "地区码", "COLO")
	if csvHeaderColumnIndexAny(header, "国家/地区", "Country/Region") >= 0 {
		return 0, true
	}
	if coloIndex >= 0 {
		return coloIndex + 1, false
	}
	return len(header), false
}

func csvHeaderColumnIndexAny(header []string, targets ...string) int {
	for _, target := range targets {
		if idx := csvHeaderColumnIndex(header, target); idx >= 0 {
			return idx
		}
	}
	return -1
}

func csvHeaderColumnIndex(header []string, target string) int {
	for index, name := range header {
		if strings.TrimSpace(strings.TrimPrefix(name, "\ufeff")) == target {
			return index
		}
	}
	return -1
}

// insertCSVCell 在 index 处插入 value；行比 index 短时先补空列，避免旧文件残缺行错位。
func insertCSVCell(record []string, index int, value string) []string {
	if index > len(record) {
		record = append(record, make([]string, index-len(record))...)
	}
	result := make([]string, 0, len(record)+1)
	result = append(result, record[:index]...)
	result = append(result, value)
	return append(result, record[index:]...)
}

func replaceFileAtomically(path string, raw []byte, mode os.FileMode) error {
	temp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()
	if _, err := temp.Write(raw); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Chmod(mode.Perm()); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}
