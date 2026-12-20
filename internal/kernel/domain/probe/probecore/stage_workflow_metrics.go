package probecore

import (
	"math"
	"slices"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

func EstimateDownloadProbeCount(candidateCount int) int {
	if candidateCount <= 0 {
		return 0
	}
	return candidateCount
}

func SortAndLimitPingDelaySet(ipSet utils.PingDelaySet, limit int) utils.PingDelaySet {
	result := append(utils.PingDelaySet(nil), ipSet...)
	slices.SortStableFunc(result, func(left, right utils.CloudflareIPData) int {
		if left.Delay < right.Delay {
			return -1
		}
		if left.Delay > right.Delay {
			return 1
		}
		return 0
	})
	if limit > 0 && len(result) > limit {
		return result[:limit]
	}
	return result
}

func SortAndLimitHeadDelaySet(ipSet utils.PingDelaySet, limit int) utils.PingDelaySet {
	result := append(utils.PingDelaySet(nil), ipSet...)
	slices.SortStableFunc(result, func(left, right utils.CloudflareIPData) int {
		if left.HeadDelay <= 0 && right.HeadDelay > 0 {
			return 1
		}
		if left.HeadDelay > 0 && right.HeadDelay <= 0 {
			return -1
		}
		if left.HeadDelay < right.HeadDelay {
			return -1
		}
		if left.HeadDelay > right.HeadDelay {
			return 1
		}
		return 0
	})
	if limit > 0 && len(result) > limit {
		return result[:limit]
	}
	return result
}

func StageFailedCount(total, passed int) int {
	failed := total - passed
	if failed < 0 {
		return 0
	}
	return failed
}

func lastStage(stages []string) string {
	if len(stages) == 0 {
		return ""
	}
	return stages[len(stages)-1]
}

// stageSampleLimit 限制逐 IP 抽样条数：全量明细在数千 IP 的任务里会把日志归档挤掉。
const stageSampleLimit = 10

func (adapter StageWorkflowAdapter) emitStageEvent(event string, fields map[string]any) {
	if adapter.EmitEvent == nil {
		return
	}
	adapter.EmitEvent(event, fields)
}

// emitStageTruncation 记录阶段间排序截断丢掉多少 IP；此前这些 IP 在日志里静默消失。
func (adapter StageWorkflowAdapter) emitStageTruncation(stage, limitKind string, input, kept, limit int) {
	if input <= kept {
		return
	}
	adapter.emitStageEvent("stage.detail", map[string]any{
		"counts":     map[string]any{"dropped": input - kept, "input": input, "kept": kept},
		"limit":      limit,
		"limit_kind": limitKind,
		"message":    i18n.Text("阶段间排序截断，只保留排序靠前的 IP 进入后续阶段。", "Inter-stage sorted truncation: only top-ranked IPs proceed to the next stage."),
		"reason":     "stage_limit_dropped",
		"stage":      stage,
	})
}

// emitStageMetrics 输出阶段指标分位数与逐 IP 抽样，让漏斗计数带上分布形态。
func (adapter StageWorkflowAdapter) emitStageMetrics(stage, unit string, values []float64, samples []map[string]any) {
	if len(values) == 0 {
		return
	}
	adapter.emitStageEvent("stage.detail", map[string]any{
		"counts":  map[string]any{"count": len(values)},
		"message": i18n.Text("阶段指标分布。", "Stage metric distribution."),
		"metrics": metricPercentiles(values),
		"reason":  "stage_distribution",
		"stage":   stage,
		"unit":    unit,
	})
	if len(samples) == 0 {
		return
	}
	adapter.emitStageEvent("stage.detail", map[string]any{
		"counts":  map[string]any{"sampled": len(samples)},
		"message": i18n.Text("阶段逐 IP 抽样明细。", "Stage per-IP sample details."),
		"reason":  "stage_sample",
		"samples": samples,
		"stage":   stage,
	})
}

func metricPercentiles(values []float64) map[string]any {
	sorted := append([]float64(nil), values...)
	slices.Sort(sorted)
	pick := func(quantile float64) float64 {
		// 秩取最近整数：样本很少时 p90 不该低于 max。
		return roundMetric(sorted[int(math.Round(quantile*float64(len(sorted)-1)))])
	}
	return map[string]any{
		"max": roundMetric(sorted[len(sorted)-1]), "min": roundMetric(sorted[0]),
		"p50": pick(0.5), "p90": pick(0.9), "p99": pick(0.99),
	}
}

func roundMetric(value float64) float64 {
	return math.Round(value*100) / 100
}

func pingDelayValues(data utils.PingDelaySet, head bool) []float64 {
	values := make([]float64, 0, len(data))
	for _, item := range data {
		if item.PingData == nil {
			continue
		}
		delay := item.Delay
		if head {
			delay = item.HeadDelay
		}
		if delay <= 0 {
			continue
		}
		values = append(values, delay.Seconds()*1000)
	}
	return values
}

func downloadSpeedValues(data utils.DownloadSpeedSet) []float64 {
	values := make([]float64, 0, len(data))
	for _, item := range data {
		values = append(values, item.DownloadSpeed/1024/1024)
	}
	return values
}

func samplePingRows(data utils.PingDelaySet, limit int) []map[string]any {
	rows := make([]map[string]any, 0, limit)
	for _, item := range data {
		if len(rows) >= limit || item.PingData == nil {
			continue
		}
		row := map[string]any{"delay_ms": roundMetric(item.Delay.Seconds() * 1000), "ip": item.IP.String()}
		if item.Colo != "" {
			row["colo"] = item.Colo
		}
		if item.HeadDelay > 0 {
			row["head_delay_ms"] = roundMetric(item.HeadDelay.Seconds() * 1000)
		}
		if item.Sended > 0 {
			row["received"], row["sent"] = item.Received, item.Sended
			row["loss_rate"] = roundMetric(float64(item.Sended-item.Received) / float64(item.Sended))
		}
		rows = append(rows, row)
	}
	return rows
}

func sampleSpeedRows(data utils.DownloadSpeedSet, limit int) []map[string]any {
	rows := make([]map[string]any, 0, limit)
	for _, item := range data {
		if len(rows) >= limit || item.PingData == nil {
			continue
		}
		row := map[string]any{"ip": item.IP.String(), "speed_mb_s": roundMetric(item.DownloadSpeed / 1024 / 1024)}
		if item.Colo != "" {
			row["colo"] = item.Colo
		}
		if item.MaxDownloadSpeed > 0 {
			row["max_speed_mb_s"] = roundMetric(item.MaxDownloadSpeed / 1024 / 1024)
		}
		rows = append(rows, row)
	}
	return rows
}
