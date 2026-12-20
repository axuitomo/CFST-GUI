package utils

import (
	"net"
	"strconv"
	"strings"
	"time"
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
