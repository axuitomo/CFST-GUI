package utils

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const (
	DefaultOutput      = "result.csv"
	DefaultMaxDelay    = 9999 * time.Millisecond
	DefaultMinDelay    = 0 * time.Millisecond
	DefaultPrintNum    = 10
	DefaultMaxLossRate = float32(0.15)
	MaxAllowedLossRate = float32(1)

	DownloadSpeedMetricAverage = "average"
	DownloadSpeedMetricMax     = "max"

	CSVEncodingUTF8    = "utf-8"
	CSVEncodingUTF8BOM = "utf-8-bom"
	utf8BOM            = "\xEF\xBB\xBF"

	CSVPortPolicySeparateColumn = "separate_column"
	CSVPortPolicySameColumn     = "same_column"
)

type PingData struct {
	IP       *net.IPAddr
	Sended   int
	Received int
	Delay    time.Duration
	Colo     string
	// Note 是结果备注列的内容。探测流程不写这一列（没测到速率的候选一律丢弃），
	// 保留它是为了读回历史 CSV 时不丢信息。
	Note string
}

type CloudflareIPData struct {
	*PingData
	MCISPrefix        string
	MCISConnectMS     int64
	MCISTLSMS         int64
	MCISTTFBMS        int64
	MCISTotalMS       int64
	MCISPrefixSamples int
	MCISPrefixOK      int
	MCISPrefixFail    int
	lossRate          float32
	TestPort          int
	HeadDelay         time.Duration
	DownloadSpeed     float64
	MaxDownloadSpeed  float64
}

type FilterConfig struct {
	MaxDelay    time.Duration
	MinDelay    time.Duration
	MaxLossRate float32
	DebugEvent  func(event string, payload map[string]any)
}

type CSVWriter struct {
	Path       string
	Append     bool
	Encoding   string
	PortPolicy string
}

// 计算丢包率
func (cf *CloudflareIPData) getLossRate() float32 {
	if cf.Sended <= 0 {
		return 1
	}
	pingLost := cf.Sended - cf.Received
	if pingLost < 0 {
		pingLost = 0
	}
	cf.lossRate = float32(pingLost) / float32(cf.Sended)
	return cf.lossRate
}

func (cf *CloudflareIPData) toString() []string {
	result := make([]string, 7)
	result[0] = cf.IP.String()
	result[1] = strconv.Itoa(cf.Sended)
	result[2] = strconv.Itoa(cf.Received)
	result[3] = strconv.FormatFloat(float64(cf.getLossRate()), 'f', 2, 32)
	result[4] = strconv.FormatFloat(cf.Delay.Seconds()*1000, 'f', 2, 32)
	result[5] = strconv.FormatFloat(cf.DownloadSpeed/1024/1024, 'f', 2, 32)
	// 如果 Colo 为空，则使用 "N/A" 表示
	if cf.Colo == "" {
		result[6] = "N/A"
	} else {
		result[6] = cf.Colo
	}
	return result
}

func (cf *CloudflareIPData) toCSVString() []string {
	return cf.toCSVStringWithPortPolicy(CSVPortPolicySeparateColumn)
}

func (cf *CloudflareIPData) toCSVStringWithPortPolicy(portPolicy string) []string {
	colo := "N/A"
	if cf.Colo != "" {
		colo = cf.Colo
	}
	if NormalizeCSVPortPolicy(portPolicy) == CSVPortPolicySameColumn {
		result := make([]string, 11)
		result[0] = FormatCSVAddressWithPort(cf.IP.String(), cf.TestPort)
		result[1] = strconv.Itoa(cf.Sended)
		result[2] = strconv.Itoa(cf.Received)
		result[3] = strconv.FormatFloat(float64(cf.getLossRate()), 'f', 2, 32)
		result[4] = strconv.FormatFloat(cf.Delay.Seconds()*1000, 'f', 2, 32)
		result[5] = strconv.FormatFloat(cf.DownloadSpeed/1024/1024, 'f', 2, 32)
		result[6] = strconv.FormatFloat(cf.maxDownloadSpeed()/1024/1024, 'f', 2, 32)
		result[7] = colo
		result[8] = ColoCountryName(colo)
		result[9] = strconv.FormatFloat(DurationMilliseconds(cf.HeadDelay), 'f', 2, 64)
		result[10] = cf.Note
		return result
	}
	result := make([]string, 12)
	result[0] = cf.IP.String()
	if cf.TestPort > 0 {
		result[1] = strconv.Itoa(cf.TestPort)
	}
	result[2] = strconv.Itoa(cf.Sended)
	result[3] = strconv.Itoa(cf.Received)
	result[4] = strconv.FormatFloat(float64(cf.getLossRate()), 'f', 2, 32)
	result[5] = strconv.FormatFloat(cf.Delay.Seconds()*1000, 'f', 2, 32)
	result[6] = strconv.FormatFloat(cf.DownloadSpeed/1024/1024, 'f', 2, 32)
	result[7] = strconv.FormatFloat(cf.maxDownloadSpeed()/1024/1024, 'f', 2, 32)
	result[8] = colo
	result[9] = ColoCountryName(colo)
	result[10] = strconv.FormatFloat(DurationMilliseconds(cf.HeadDelay), 'f', 2, 64)
	result[11] = cf.Note
	return result
}

func (cf *CloudflareIPData) maxDownloadSpeed() float64 {
	if cf.MaxDownloadSpeed > 0 {
		return cf.MaxDownloadSpeed
	}
	if cf.DownloadSpeed > 0 {
		return cf.DownloadSpeed
	}
	return 0
}

func NormalizeDownloadSpeedMetric(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case DownloadSpeedMetricMax, "peak", "highest":
		return DownloadSpeedMetricMax
	case DownloadSpeedMetricAverage, "avg", "mean":
		return DownloadSpeedMetricAverage
	default:
		return DownloadSpeedMetricAverage
	}
}

func NormalizeCSVPortPolicy(value string) string {
	switch normalizedCSVEncodingKey(value) {
	case "same-column", "samecolumn", "inline", "with-ip", "withip":
		return CSVPortPolicySameColumn
	default:
		return CSVPortPolicySeparateColumn
	}
}

func IsKnownCSVPortPolicy(value string) bool {
	switch normalizedCSVEncodingKey(value) {
	case "", "separate-column", "separatecolumn", "new-column", "newcolumn", "same-column", "samecolumn", "inline", "with-ip", "withip":
		return true
	default:
		return false
	}
}

func FormatCSVAddressWithPort(ip string, port int) string {
	trimmed := strings.TrimSpace(ip)
	if trimmed == "" || port <= 0 {
		return trimmed
	}
	if strings.HasPrefix(trimmed, "[") {
		if strings.Contains(trimmed, "]:") {
			return trimmed
		}
		if strings.Contains(trimmed, "]") {
			return trimmed + ":" + strconv.Itoa(port)
		}
		return "[" + trimmed + "]:" + strconv.Itoa(port)
	}
	if strings.Contains(trimmed, ":") {
		return "[" + trimmed + "]:" + strconv.Itoa(port)
	}
	return trimmed + ":" + strconv.Itoa(port)
}

func NormalizeCSVEncoding(value string) string {
	switch normalizedCSVEncodingKey(value) {
	case "", "utf8", "utf-8":
		return CSVEncodingUTF8
	case "utf8-bom", "utf-8-bom", "utf8-with-bom", "utf-8-with-bom", "utf-8-sig", "bom":
		return CSVEncodingUTF8BOM
	default:
		return CSVEncodingUTF8
	}
}

func IsKnownCSVEncoding(value string) bool {
	switch normalizedCSVEncodingKey(value) {
	case "", "utf8", "utf-8", "utf8-bom", "utf-8-bom", "utf8-with-bom", "utf-8-with-bom", "utf-8-sig", "bom":
		return true
	default:
		return false
	}
}

func CSVEncodingBOM(value string) []byte {
	if NormalizeCSVEncoding(value) != CSVEncodingUTF8BOM {
		return nil
	}
	return []byte(utf8BOM)
}

func TrimUTF8BOM(value string) string {
	return strings.TrimPrefix(value, "\ufeff")
}

func normalizedCSVEncodingKey(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	normalized = strings.ReplaceAll(normalized, "_", "-")
	normalized = strings.ReplaceAll(normalized, " ", "-")
	for strings.Contains(normalized, "--") {
		normalized = strings.ReplaceAll(normalized, "--", "-")
	}
	return normalized
}

func DownloadSpeedForMetric(item CloudflareIPData, metric string) float64 {
	if NormalizeDownloadSpeedMetric(metric) == DownloadSpeedMetricMax {
		return item.maxDownloadSpeed()
	}
	if item.DownloadSpeed > 0 {
		return item.DownloadSpeed
	}
	return 0
}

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

func SelectTopWeightedResults(data []CloudflareIPData, limit int) []CloudflareIPData {
	return SelectTopWeightedResultsByMetric(data, limit, DownloadSpeedMetricAverage)
}

func SelectTopWeightedResultsByMetric(data []CloudflareIPData, limit int, metric string) []CloudflareIPData {
	if len(data) <= 1 {
		return data
	}

	minDelay, maxDelay := data[0].Delay, data[0].Delay
	firstSpeed := DownloadSpeedForMetric(data[0], metric)
	minSpeed, maxSpeed := firstSpeed, firstSpeed
	for _, item := range data[1:] {
		if item.Delay < minDelay {
			minDelay = item.Delay
		}
		if item.Delay > maxDelay {
			maxDelay = item.Delay
		}
		itemSpeed := DownloadSpeedForMetric(item, metric)
		if itemSpeed < minSpeed {
			minSpeed = itemSpeed
		}
		if itemSpeed > maxSpeed {
			maxSpeed = itemSpeed
		}
	}

	type scoredResult struct {
		item  CloudflareIPData
		score float64
	}
	scored := make([]scoredResult, 0, len(data))
	for _, item := range data {
		itemSpeed := DownloadSpeedForMetric(item, metric)
		delayScore := 1.0
		if maxDelay > minDelay {
			delayScore = float64(maxDelay-item.Delay) / float64(maxDelay-minDelay)
		}
		speedScore := 0.0
		if maxSpeed > minSpeed {
			speedScore = (itemSpeed - minSpeed) / (maxSpeed - minSpeed)
		} else if maxSpeed > 0 {
			speedScore = 1.0
		}
		scored = append(scored, scoredResult{
			item:  item,
			score: delayScore*0.3 + speedScore*0.7,
		})
	}

	slices.SortStableFunc(scored, func(a, b scoredResult) int {
		if a.score != b.score {
			if a.score > b.score {
				return -1
			}
			return 1
		}
		aSpeed, bSpeed := DownloadSpeedForMetric(a.item, metric), DownloadSpeedForMetric(b.item, metric)
		if aSpeed != bSpeed {
			if aSpeed > bSpeed {
				return -1
			}
			return 1
		}
		if a.item.Delay != b.item.Delay {
			if a.item.Delay < b.item.Delay {
				return -1
			}
			return 1
		}
		aLossRate, bLossRate := a.item.getLossRate(), b.item.getLossRate()
		if aLossRate != bLossRate {
			if aLossRate < bLossRate {
				return -1
			}
			return 1
		}
		return strings.Compare(a.item.IP.String(), b.item.IP.String())
	})

	selectedLimit := len(scored)
	if limit > 0 && limit < selectedLimit {
		selectedLimit = limit
	}
	selected := make([]CloudflareIPData, 0, selectedLimit)
	for _, item := range scored[:selectedLimit] {
		selected = append(selected, item.item)
	}
	return selected
}

// 延迟丢包排序
type PingDelaySet []CloudflareIPData

// 延迟条件过滤
func FilterPingDelay(s PingDelaySet, config FilterConfig) (data PingDelaySet) {
	if config.DebugEvent == nil {
		config.DebugEvent = func(string, map[string]any) {}
	}
	if config.MaxDelay > DefaultMaxDelay || config.MinDelay < DefaultMinDelay { // 当输入的延迟条件不在默认范围内时，不进行过滤
		return s
	}
	if config.MaxDelay == DefaultMaxDelay && config.MinDelay == DefaultMinDelay { // 当输入的延迟条件为默认值时，不进行过滤
		return s
	}
	for _, v := range s {
		if v.Delay > config.MaxDelay { // 平均延迟上限，延迟大于条件最大值时，后面的数据都不满足条件，直接跳出循环
			config.DebugEvent("stage.reject", map[string]any{
				"ip":      v.IP.String(),
				"message": i18n.Text("TCP 平均延迟超过上限，淘汰该 IP。", "TCP average latency exceeded the upper limit; IP rejected."),
				"reason":  "tcp_delay_above_limit",
				"stage":   "stage1_tcp",
				"tcp": map[string]any{
					"delay_ms":     v.Delay.Seconds() * 1000,
					"max_delay_ms": config.MaxDelay.Seconds() * 1000,
				},
			})
			break
		}
		if v.Delay < config.MinDelay { // 平均延迟下限，延迟小于条件最小值时，不满足条件，跳过
			config.DebugEvent("stage.reject", map[string]any{
				"ip":      v.IP.String(),
				"message": i18n.Text("TCP 平均延迟低于下限，淘汰该 IP。", "TCP average latency fell below the lower limit; IP rejected."),
				"reason":  "tcp_delay_below_min",
				"stage":   "stage1_tcp",
				"tcp": map[string]any{
					"delay_ms":     v.Delay.Seconds() * 1000,
					"min_delay_ms": config.MinDelay.Seconds() * 1000,
				},
			})
			continue
		}
		data = append(data, v) // 延迟满足条件时，添加到新数组中
	}
	return
}

// 丢包条件过滤
func FilterPingLossRate(s PingDelaySet, config FilterConfig) (data PingDelaySet) {
	if config.DebugEvent == nil {
		config.DebugEvent = func(string, map[string]any) {}
	}
	maxLossRate := config.MaxLossRate
	if maxLossRate < 0 || maxLossRate > MaxAllowedLossRate {
		maxLossRate = MaxAllowedLossRate
	}
	for _, v := range s {
		lossRate := v.getLossRate()
		if lossRate > maxLossRate { // 丢包几率上限
			config.DebugEvent("stage.reject", map[string]any{
				"ip":      v.IP.String(),
				"message": i18n.Text("TCP 丢包率超过上限，淘汰该 IP。", "TCP packet loss exceeded the upper limit; IP rejected."),
				"reason":  "tcp_loss_above_limit",
				"stage":   "stage1_tcp",
				"tcp": map[string]any{
					"loss_rate":     lossRate,
					"max_loss_rate": maxLossRate,
					"received":      v.Received,
					"sent":          v.Sended,
				},
			})
			continue
		}
		data = append(data, v) // 丢包率满足条件时，添加到新数组中
	}
	return
}

func (s PingDelaySet) Len() int {
	return len(s)
}
func (s PingDelaySet) Less(i, j int) bool {
	iRate, jRate := s[i].getLossRate(), s[j].getLossRate()
	if iRate != jRate {
		return iRate < jRate
	}
	return s[i].Delay < s[j].Delay
}
func (s PingDelaySet) Swap(i, j int) {
	s[i], s[j] = s[j], s[i]
}

// 下载速度排序
type DownloadSpeedSet []CloudflareIPData

func (s DownloadSpeedSet) Len() int {
	return len(s)
}
func (s DownloadSpeedSet) Less(i, j int) bool {
	return s[i].DownloadSpeed > s[j].DownloadSpeed
}
func (s DownloadSpeedSet) Swap(i, j int) {
	s[i], s[j] = s[j], s[i]
}

func (s DownloadSpeedSet) PrintLimit(limit int, outputPath string) {
	if limit == 0 {
		return
	}
	if len(s) <= 0 { // IP数组长度(IP数量) 大于 0 时继续
		fmt.Println(i18n.Text("\n[信息] 完整测速结果 IP 数量为 0，跳过输出结果。", "\n[INFO] No IPs in full speed test results; skipping output."))
		return
	}
	dateString := convertToString(s)          // 转为多维数组 [][]String
	if limit < 0 || len(dateString) < limit { // 如果IP数组长度(IP数量) 小于打印次数，则次数改为IP数量
		limit = len(dateString)
	}
	headFormat := "%-16s%-5s%-5s%-5s%-6s%-12s%-5s\n"
	dataFormat := "%-18s%-8s%-8s%-8s%-10s%-16s%-8s\n"
	for i := 0; i < limit; i++ { // 如果要输出的 IP 中包含 IPv6，那么就需要调整一下间隔
		if len(dateString[i][0]) > 15 {
			headFormat = "%-40s%-5s%-5s%-5s%-6s%-12s%-5s\n"
			dataFormat = "%-42s%-8s%-8s%-8s%-10s%-16s%-8s\n"
			break
		}
	}
	Cyan.Printf(
		headFormat,
		i18n.Text("IP 地址", "IP Address"),
		i18n.Text("已发送", "Sent"),
		i18n.Text("已接收", "Received"),
		i18n.Text("丢包率", "Loss Rate"),
		i18n.Text("平均延迟", "Avg Latency"),
		i18n.Text("下载速度(MB/s)", "Download Speed (MB/s)"),
		i18n.Text("地区码", "COLO"),
	)
	for i := 0; i < limit; i++ {
		fmt.Printf(dataFormat, dateString[i][0], dateString[i][1], dateString[i][2], dateString[i][3], dateString[i][4], dateString[i][5], dateString[i][6])
	}
	if strings.TrimSpace(outputPath) != "" {
		fmt.Printf(i18n.Text("\n完整测速结果已写入 %v 文件，可使用记事本/表格软件查看。\n", "\nFull speed test results have been written to %v; open it with a text editor or spreadsheet app.\n"), outputPath)
	}
}
