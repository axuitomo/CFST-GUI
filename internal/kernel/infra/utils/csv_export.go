package utils

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func (writer CSVWriter) ExportContext(ctx context.Context, data []CloudflareIPData, checkpoints ...func()) error {
	if strings.TrimSpace(writer.Path) == "" || len(data) == 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	flags := os.O_CREATE | os.O_WRONLY
	if writer.Append {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	writeHeader := true
	effectivePortPolicy := NormalizeCSVPortPolicy(writer.PortPolicy)
	if writer.Append {
		if info, statErr := os.Stat(writer.Path); statErr == nil && info.Size() > 0 {
			writeHeader = false
			// 旧版 CSV 可能缺少「测速端口」或「国家/地区」列：先把历史行补齐再追加，避免新行比旧表头错列。
			resolvedPolicy, alignErr := alignCSVCountryColumnWithPortPolicy(writer.Path, effectivePortPolicy)
			if alignErr != nil {
				return fmt.Errorf("%s: %w", i18n.Text("补齐 CSV 历史列失败", "Failed to align legacy CSV columns"), alignErr)
			}
			effectivePortPolicy = resolvedPolicy
		}
	}
	raw, err := encodeCSVContextWithOptions(ctx, data, writeHeader, writer.Encoding, effectivePortPolicy, checkpoints)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	fp, err := os.OpenFile(writer.Path, flags, 0o644)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.Textf("创建文件[%s]失败", "Failed to create file [%s]", writer.Path), err)
	}
	defer fp.Close()
	if _, err := fp.Write(raw); err != nil {
		return fmt.Errorf("%s: %w", i18n.Text("写入 CSV 失败", "Failed to write CSV"), err)
	}
	return nil
}

func encodeCSVContextWithEncoding(ctx context.Context, data []CloudflareIPData, writeHeader bool, encoding string, checkpoints []func()) ([]byte, error) {
	return encodeCSVContextWithOptions(ctx, data, writeHeader, encoding, CSVPortPolicySeparateColumn, checkpoints)
}

// CSVHeaders returns localized CSV column headers for the given port policy.
func CSVHeaders(portPolicy string) []string {
	normalizedPolicy := NormalizeCSVPortPolicy(portPolicy)
	if i18n.IsEnglish() {
		if normalizedPolicy == CSVPortPolicySameColumn {
			return []string{"IP Address", "Sent", "Received", "Loss Rate", "TCP Latency (ms)", "Avg Speed (MB/s)", "Peak Speed (MB/s)", "COLO", "Country/Region", "Trace Latency (ms)", "Note"}
		}
		return []string{"IP Address", "Test Port", "Sent", "Received", "Loss Rate", "TCP Latency (ms)", "Avg Speed (MB/s)", "Peak Speed (MB/s)", "COLO", "Country/Region", "Trace Latency (ms)", "Note"}
	}
	if normalizedPolicy == CSVPortPolicySameColumn {
		return []string{"IP 地址", "已发送", "已接收", "丢包率", "TCP延迟(ms)", "平均速率(MB/s)", "最高速率(MB/s)", "地区码", "国家/地区", "追踪延迟(ms)", "备注"}
	}
	return []string{"IP 地址", "测速端口", "已发送", "已接收", "丢包率", "TCP延迟(ms)", "平均速率(MB/s)", "最高速率(MB/s)", "地区码", "国家/地区", "追踪延迟(ms)", "备注"}
}

func encodeCSVContextWithOptions(ctx context.Context, data []CloudflareIPData, writeHeader bool, encoding, portPolicy string, checkpoints []func()) ([]byte, error) {
	var buffer bytes.Buffer
	if writeHeader {
		buffer.Write(CSVEncodingBOM(encoding))
	}
	w := csv.NewWriter(&buffer)
	normalizedPolicy := NormalizeCSVPortPolicy(portPolicy)
	if writeHeader {
		header := CSVHeaders(normalizedPolicy)
		if err := w.Write(header); err != nil {
			return nil, err
		}
	}
	for _, item := range data {
		for _, checkpoint := range checkpoints {
			if checkpoint != nil {
				checkpoint()
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := w.Write(item.toCSVStringWithPortPolicy(normalizedPolicy)); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func convertToCSVString(data []CloudflareIPData) [][]string {
	result := make([][]string, 0)
	for _, v := range data {
		result = append(result, v.toCSVString())
	}
	return result
}

func convertToString(data []CloudflareIPData) [][]string {
	result := make([][]string, 0)
	for _, v := range data {
		result = append(result, v.toString())
	}
	return result
}
