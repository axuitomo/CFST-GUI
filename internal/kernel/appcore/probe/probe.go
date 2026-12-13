package probe

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func ReadProbeResultRowsFromCSV(path string) ([]contracts.ProbeResultRow, error) {
	page, err := QueryProbeResultRowsFromCSV(path, contracts.TaskResultsRequest{})
	if err != nil {
		return nil, err
	}
	return page.Results, nil
}

func QueryProbeResultRowsFromCSV(path string, request contracts.TaskResultsRequest) (contracts.TaskResultsPage, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return contracts.TaskResultsPage{}, errors.New(i18n.Text("结果文件路径为空。", "Result file path is empty."))
	}
	file, err := os.Open(path)
	if err != nil {
		return contracts.TaskResultsPage{}, fmt.Errorf("%s: %w", i18n.Text("读取结果文件失败", "Failed to read result file"), err)
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.ReuseRecord = true
	reader.FieldsPerRecord = -1
	headerRecord, err := reader.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return contracts.TaskResultsPage{}, errors.New(i18n.Text("结果文件为空。", "Result file is empty."))
		}
		return contracts.TaskResultsPage{}, fmt.Errorf("%s: %w", i18n.Text("解析结果 CSV 失败", "Failed to parse result CSV"), err)
	}
	header := csvHeaderIndex(headerRecord)
	if len(header) == 0 {
		return contracts.TaskResultsPage{}, errors.New(i18n.Text("结果文件缺少表头。", "Result file is missing a header."))
	}

	rows := make([]contracts.ProbeResultRow, 0)
	for {
		record, readErr := reader.Read()
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return contracts.TaskResultsPage{}, fmt.Errorf("%s: %w", i18n.Text("解析结果 CSV 失败", "Failed to parse result CSV"), readErr)
		}
		row, ok := probeResultRowFromCSVRecord(record, header)
		if !ok {
			continue
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return contracts.TaskResultsPage{}, errors.New(i18n.Text("结果文件没有可读取的结果行。", "Result file contains no readable result rows."))
	}
	page := PageTaskResults(rows, request)
	page.Found = true
	page.SourceKind = "csv"
	page.SourcePath = path
	return page, nil
}

func probeResultRowFromCSVRecord(record []string, header map[string]int) (contracts.ProbeResultRow, bool) {
	address := strings.TrimSpace(csvField(record, header, "IP 地址", "IP Address", "ip", "address"))
	if address == "" {
		return contracts.ProbeResultRow{}, false
	}
	testPort := csvIntPtr(csvField(record, header, "测速端口", "测试端口", "实际测速端口", "Test Port", "test_port", "testPort"))
	if host, portStr, err := net.SplitHostPort(address); err == nil && strings.TrimSpace(host) != "" {
		address = strings.TrimSpace(host)
		if testPort == nil {
			testPort = csvIntPtr(portStr)
		}
	}
	downloadSpeed := csvFloatPtr(csvField(record, header, "平均速率(MB/s)", "下载速度(MB/s)", "Avg Speed (MB/s)", "downloadSpeedMb", "download_mbps"))
	maxDownloadSpeed := csvFloatPtr(csvField(record, header, "最高速率(MB/s)", "Peak Speed (MB/s)", "maxDownloadSpeedMb", "max_download_mbps", "maxDownloadMbps"))
	if maxDownloadSpeed == nil {
		maxDownloadSpeed = downloadSpeed
	}
	return contracts.ProbeResultRow{
		Address:         address,
		Colo:            stringPtrOrNil(strings.TrimSpace(csvField(record, header, "地区码", "Region Code", "colo"))),
		DownloadMbps:    downloadSpeed,
		ExportStatus:    "exported",
		StageStatus:     "completed",
		MaxDownloadMbps: maxDownloadSpeed,
		Note:            stringPtrOrNil(strings.TrimSpace(csvField(record, header, "备注", "Note", "note"))),
		SourceDomain:    stringPtrOrNil(strings.TrimSpace(csvField(record, header, "域名来源", "Domain Source", "source_domain", "sourceDomain"))),
		SourcePort:      csvIntPtr(csvField(record, header, "输入源端口", "Source Port", "source_port", "sourcePort")),
		TCPLatencyMS:    csvFloatPtr(csvField(record, header, "TCP延迟(ms)", "平均延迟", "TCP Latency (ms)", "delayMs", "tcp_latency_ms")),
		TestPort:        testPort,
		TraceLatencyMS:  csvFloatPtr(csvField(record, header, "追踪延迟(ms)", "Trace Latency (ms)", "traceDelayMs", "trace_latency_ms")),
	}, true
}

func csvHeaderIndex(header []string) map[string]int {
	index := make(map[string]int, len(header))
	for i, name := range header {
		key := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, "\ufeff")))
		key = strings.ReplaceAll(key, " ", "")
		index[key] = i
	}
	return index
}

func csvField(record []string, header map[string]int, names ...string) string {
	for _, name := range names {
		key := strings.ToLower(strings.TrimSpace(name))
		key = strings.ReplaceAll(key, " ", "")
		if index, ok := header[key]; ok && index >= 0 && index < len(record) {
			return record[index]
		}
	}
	return ""
}

func csvFloatPtr(value string) *float64 {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "N/A") {
		return nil
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil || parsed < 0 {
		return nil
	}
	return &parsed
}

func csvIntPtr(value string) *int {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "N/A") {
		return nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return nil
	}
	return &parsed
}

func stringPtrOrNil(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "N/A") {
		return nil
	}
	return &value
}

func FilterSortProbeResultRows(rows []contracts.ProbeResultRow, sortBy, order, filter, ipFilter string) []contracts.ProbeResultRow {
	filtered := make([]contracts.ProbeResultRow, 0, len(rows))
	for _, row := range rows {
		if !matchesProbeResultFilter(row, filter) {
			continue
		}
		if !matchesProbeIPFilter(row, ipFilter) {
			continue
		}
		filtered = append(filtered, row)
	}

	desc := strings.EqualFold(strings.TrimSpace(order), "desc")
	slices.SortStableFunc(filtered, func(a, b contracts.ProbeResultRow) int {
		compare := compareProbeResultRows(a, b, sortBy)
		if desc {
			return -compare
		}
		return compare
	})
	return filtered
}

func PaginateProbeResultRows(rows []contracts.ProbeResultRow, limit, offset int) []contracts.ProbeResultRow {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		return append([]contracts.ProbeResultRow(nil), rows...)
	}
	if offset >= len(rows) {
		return []contracts.ProbeResultRow{}
	}
	end := offset + limit
	if end > len(rows) {
		end = len(rows)
	}
	return append([]contracts.ProbeResultRow(nil), rows[offset:end]...)
}

func PageTaskResults(rows []contracts.ProbeResultRow, request contracts.TaskResultsRequest) contracts.TaskResultsPage {
	filtered := FilterSortProbeResultRows(rows, request.SortBy, request.Order, request.Filter, request.IPFilter)
	totalCount := len(filtered)
	paged := PaginateProbeResultRows(filtered, request.Limit, request.Offset)
	if paged == nil {
		paged = []contracts.ProbeResultRow{}
	}
	return contracts.TaskResultsPage{
		Count:       len(paged),
		Results:     paged,
		TotalCount:  totalCount,
		SourceCount: len(rows),
	}
}

func matchesProbeResultFilter(row contracts.ProbeResultRow, filter string) bool {
	switch strings.ToLower(strings.TrimSpace(filter)) {
	case "exported":
		return row.ExportStatus == "exported"
	case "failed":
		return row.StageStatus == "failed" || (row.LastErrorCode != nil && strings.TrimSpace(*row.LastErrorCode) != "")
	case "pending":
		return row.ExportStatus != "exported" && row.StageStatus != "failed"
	default:
		return true
	}
}

func matchesProbeIPFilter(row contracts.ProbeResultRow, ipFilter string) bool {
	address := strings.TrimSpace(row.Address)
	switch strings.ToLower(strings.TrimSpace(ipFilter)) {
	case "ipv4":
		return strings.Count(address, ".") == 3 && !strings.Contains(address, ":")
	case "ipv6":
		return strings.Contains(address, ":")
	default:
		return true
	}
}

func compareProbeResultRows(left, right contracts.ProbeResultRow, sortBy string) int {
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "stage":
		return strings.Compare(left.StageStatus, right.StageStatus)
	case "tcp":
		return compareFloat64(probeResultNumber(left.TCPLatencyMS, 1<<30), probeResultNumber(right.TCPLatencyMS, 1<<30))
	case "trace":
		return compareFloat64(probeResultNumber(left.TraceLatencyMS, 1<<30), probeResultNumber(right.TraceLatencyMS, 1<<30))
	case "download":
		compare := compareFloat64(probeResultNumber(left.DownloadMbps, -1), probeResultNumber(right.DownloadMbps, -1))
		if compare != 0 {
			return compare
		}
		return compareFloat64(probeResultNumber(left.MaxDownloadMbps, -1), probeResultNumber(right.MaxDownloadMbps, -1))
	case "max_download":
		return compareFloat64(probeResultNumber(left.MaxDownloadMbps, -1), probeResultNumber(right.MaxDownloadMbps, -1))
	case "export_status":
		return strings.Compare(left.ExportStatus, right.ExportStatus)
	default:
		return strings.Compare(left.Address, right.Address)
	}
}

func probeResultNumber(value *float64, fallback float64) float64 {
	if value == nil {
		return fallback
	}
	return *value
}

func compareFloat64(left, right float64) int {
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

func ResultRowsToProbeRows(rows []contracts.ProbeResultRow) []probecore.ProbeRow {
	result := make([]probecore.ProbeRow, 0, len(rows))
	for _, row := range rows {
		item := probecore.ProbeRow{IP: strings.TrimSpace(row.Address)}
		if row.Colo != nil {
			item.Colo = strings.TrimSpace(*row.Colo)
		}
		if row.TCPLatencyMS != nil {
			item.DelayMS = *row.TCPLatencyMS
		}
		if row.DownloadMbps != nil {
			item.DownloadSpeedMB = *row.DownloadMbps
		}
		if row.MaxDownloadMbps != nil {
			item.MaxDownloadSpeedMB = *row.MaxDownloadMbps
		}
		if row.SourceDomain != nil {
			item.SourceDomain = strings.TrimSpace(*row.SourceDomain)
		}
		if row.SourcePort != nil {
			item.SourcePort = *row.SourcePort
		}
		if row.TestPort != nil {
			item.TestPort = *row.TestPort
		}
		if row.TraceLatencyMS != nil {
			item.TraceDelayMS = *row.TraceLatencyMS
		}
		if row.Note != nil {
			item.Note = strings.TrimSpace(*row.Note)
		}
		if item.IP == "" {
			continue
		}
		result = append(result, item)
	}
	return result
}

func ProbeRowsToResultRows(rows []probecore.ProbeRow) []contracts.ProbeResultRow {
	resultRows := make([]contracts.ProbeResultRow, 0, len(rows))
	for _, row := range rows {
		colo := strings.TrimSpace(row.Colo)
		if strings.EqualFold(colo, "N/A") {
			colo = ""
		}
		result := contracts.ProbeResultRow{
			Address:      strings.TrimSpace(row.IP),
			ExportStatus: "exported",
			StageStatus:  "completed",
		}
		if colo != "" {
			value := colo
			result.Colo = &value
		}
		if row.DelayMS > 0 {
			value := row.DelayMS
			result.TCPLatencyMS = &value
		}
		if row.TraceDelayMS > 0 {
			value := row.TraceDelayMS
			result.TraceLatencyMS = &value
		}
		if row.DownloadSpeedMB >= 0 {
			value := row.DownloadSpeedMB
			result.DownloadMbps = &value
		}
		if row.MaxDownloadSpeedMB >= 0 {
			value := row.MaxDownloadSpeedMB
			result.MaxDownloadMbps = &value
		}
		if row.SourcePort > 0 {
			value := row.SourcePort
			result.SourcePort = &value
		}
		if domain := strings.TrimSpace(row.SourceDomain); domain != "" {
			value := domain
			result.SourceDomain = &value
		}
		if row.TestPort > 0 {
			value := row.TestPort
			result.TestPort = &value
		}
		if note := strings.TrimSpace(row.Note); note != "" {
			value := note
			result.Note = &value
		}
		resultRows = append(resultRows, result)
	}
	return resultRows
}
