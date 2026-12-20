package utils

import (
	"fmt"
	"slices"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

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
