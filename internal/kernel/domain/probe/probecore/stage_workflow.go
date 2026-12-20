package probecore

import (
	"errors"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

const (
	StageTCP      = "stage1_tcp"
	StageTrace    = "stage2_trace"
	StageDownload = "stage3_get"
)

var ErrProbeCanceled = errors.New("task canceled")

type StageWorkflowConfig struct {
	DisableDownload     bool
	DisableResultLimit  bool
	DownloadSpeedMetric string
	PrintNum            int
	Stage2Limit         int
	Stage3Limit         int
	TCPPort             int
}

type StageWorkflowRequest struct {
	Config         StageWorkflowConfig
	ConfigWarnings []string
	DebugWarnings  []string
	SourceDomains  map[string]string
	SourcePorts    map[string]int
	Source         SourceSummary
	TaskContext    TaskContext
}

type StageInfo struct {
	DurationMS int64
	Failed     int
	Input      int
	Passed     int
	Processed  int
	Skipped    int
	Stage      string
	Total      int
}

type StageWorkflowAdapter struct {
	AfterStage         func(StageInfo) error
	BeforeStage        func(StageInfo) error
	ConfigureProgress  func(StageInfo)
	DownloadStageStats func() (processed, passed, failed, skipped int, ok bool)
	EmitEvent          func(event string, fields map[string]any)
	EstimateTraceTotal func(int) int
	Now                func() time.Time
	RunDownload        func(utils.PingDelaySet) utils.DownloadSpeedSet
	RunTCP             func() (utils.PingDelaySet, error)
	RunTrace           func(utils.PingDelaySet) utils.PingDelaySet
}

type StageWorkflowResult struct {
	CompletedStages []string
	CurrentStage    string
	RawResults      []utils.CloudflareIPData
	Results         []ProbeRow
	Summary         ProbeSummary
	TaskContext     TaskContext
	Warnings        []string
}

func RunProbeStages(req StageWorkflowRequest, adapter StageWorkflowAdapter) (StageWorkflowResult, error) {
	if adapter.RunTCP == nil {
		return StageWorkflowResult{}, errors.New("probe stage workflow missing RunTCP adapter")
	}
	if adapter.RunTrace == nil {
		return StageWorkflowResult{}, errors.New("probe stage workflow missing RunTrace adapter")
	}

	now := time.Now
	if adapter.Now != nil {
		now = adapter.Now
	}

	completedStages := make([]string, 0, 3)
	baseWarnings := append([]string(nil), req.ConfigWarnings...)
	baseWarnings = append(baseWarnings, req.DebugWarnings...)

	stage1 := StageInfo{Input: req.Source.ValidCount, Stage: StageTCP, Total: req.Source.ValidCount}
	tcpData, err := runTCPStage(stage1, adapter, now)
	if err != nil {
		return failedStageWorkflowResult(req, baseWarnings, completedStages, StageTCP), err
	}
	completedStages = append(completedStages, StageTCP)

	if len(tcpData) == 0 {
		warnings := BuildProbeWarnings(req.Source)
		warnings = append(warnings, req.ConfigWarnings...)
		warnings = append(warnings, req.DebugWarnings...)
		warnings = append(warnings, i18n.Text("TCP 测延迟未获得可用候选，后续追踪与文件测速未执行。", "TCP latency test yielded no usable candidates; subsequent trace and file speed test were skipped."))
		return emptyStageWorkflowResult(req, warnings, completedStages, StageTCP), nil
	}
	traceInput := SortAndLimitPingDelaySet(tcpData, req.Config.Stage2Limit)
	adapter.emitStageTruncation(StageTrace, "stage2_limit", len(tcpData), len(traceInput), req.Config.Stage2Limit)
	traceTotal := len(traceInput)
	if adapter.EstimateTraceTotal != nil {
		traceTotal = adapter.EstimateTraceTotal(len(traceInput))
	}
	stage2 := StageInfo{Stage: StageTrace, Input: len(traceInput), Total: traceTotal}
	traceData, err := runTraceStage(stage2, traceInput, adapter, now)
	if err != nil {
		return failedStageWorkflowResult(req, baseWarnings, completedStages, StageTrace), err
	}
	completedStages = append(completedStages, StageTrace)

	warnings := BuildProbeWarnings(req.Source)
	warnings = append(warnings, req.ConfigWarnings...)
	warnings = append(warnings, req.DebugWarnings...)
	if len(traceData) == 0 {
		warnings = append(warnings, i18n.Text("追踪探测未命中可用候选，后续文件测速未执行。", "Trace probe matched no usable candidates; subsequent file speed test was skipped."))
		return emptyStageWorkflowResult(req, warnings, completedStages, StageTrace), nil
	}

	resultData := []utils.CloudflareIPData(traceData)
	summaryTotal := req.Source.CandidateCount
	var stage3Result *StageInfo
	if !req.Config.DisableDownload {
		downloadInput := SortAndLimitHeadDelaySet(traceData, req.Config.Stage3Limit)
		adapter.emitStageTruncation(StageDownload, "stage3_limit", len(traceData), len(downloadInput), req.Config.Stage3Limit)
		downloadTotal := EstimateDownloadProbeCount(len(downloadInput))
		stage3 := StageInfo{Stage: StageDownload, Input: len(downloadInput), Total: downloadTotal}
		speedData, completedStage3, err := runDownloadStage(stage3, downloadInput, adapter, now)
		if err != nil {
			if errors.Is(err, ErrProbeCanceled) && len(speedData) > 0 {
				return cancelledDownloadStageResult(req, warnings, completedStages, speedData, completedStage3, adapter), err
			}
			return failedStageWorkflowResult(req, warnings, completedStages, StageDownload), err
		}
		completedStages = append(completedStages, StageDownload)
		resultData = []utils.CloudflareIPData(speedData)
		summaryTotal = downloadTotal
		stage3Result = &completedStage3
	}

	if !req.Config.DisableResultLimit {
		limited := LimitFinalResults(resultData, req.Config.PrintNum, req.Config.DownloadSpeedMetric)
		adapter.emitStageTruncation("result", "result_limit", len(resultData), len(limited), req.Config.PrintNum)
		resultData = limited
	}
	rows := make([]ProbeRow, 0, len(resultData))
	for index := range resultData {
		if resultData[index].TestPort <= 0 && req.Config.TCPPort > 0 {
			resultData[index].TestPort = req.Config.TCPPort
		}
		ip := resultData[index].IP.String()
		rows = append(rows, ConvertProbeRowWithSource(resultData[index], sourcePortForIP(req.SourcePorts, ip), sourceDomainForIP(req.SourceDomains, ip), resultData[index].TestPort))
	}

	taskContext := req.TaskContext
	if taskContext.PortPolicy == "" {
		taskContext = TaskContext{
			CurrentTestPort: req.Config.TCPPort,
			GlobalTCPPort:   req.Config.TCPPort,
			PortPolicy:      PortPolicyFixedGlobal,
		}
	}
	if taskContext.CurrentTestPort <= 0 {
		taskContext.CurrentTestPort = req.Config.TCPPort
	}

	summary := SummarizeProbeRows(rows, summaryTotal)
	if stage3Result != nil {
		// 阶段 3 的失败数只统计实际测速失败的候选；达到成功上限跳过或 PrintNum 截断的 IP 不计入失败。
		summary.Failed = stage3Result.Failed
		summary.Processed = stage3Result.Processed
		summary.Skipped = stage3Result.Skipped
	} else {
		summary.Processed = summaryTotal
	}

	return StageWorkflowResult{
		CompletedStages: completedStages,
		CurrentStage:    lastStage(completedStages),
		RawResults:      append([]utils.CloudflareIPData(nil), resultData...),
		Results:         rows,
		Summary:         summary,
		TaskContext:     taskContext,
		Warnings:        DedupeStrings(warnings),
	}, nil
}
