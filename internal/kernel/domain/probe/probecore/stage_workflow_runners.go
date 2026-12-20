package probecore

import (
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

func RunTCPStage(info StageInfo, adapter StageWorkflowAdapter) (utils.PingDelaySet, error) {
	now := time.Now
	if adapter.Now != nil {
		now = adapter.Now
	}
	return runTCPStage(info, adapter, now)
}

func RunTraceStage(info StageInfo, input utils.PingDelaySet, adapter StageWorkflowAdapter) (utils.PingDelaySet, error) {
	now := time.Now
	if adapter.Now != nil {
		now = adapter.Now
	}
	return runTraceStage(info, input, adapter, now)
}

func RunDownloadStage(info StageInfo, input utils.PingDelaySet, adapter StageWorkflowAdapter) (utils.DownloadSpeedSet, error) {
	now := time.Now
	if adapter.Now != nil {
		now = adapter.Now
	}
	speedData, _, err := runDownloadStage(info, input, adapter, now)
	return speedData, err
}

func runTCPStage(info StageInfo, adapter StageWorkflowAdapter, now func() time.Time) (utils.PingDelaySet, error) {
	if err := beforeStage(info, adapter); err != nil {
		return nil, err
	}
	stageStart := now()
	tcpData, err := adapter.RunTCP()
	if err != nil {
		info.DurationMS = now().Sub(stageStart).Milliseconds()
		return nil, err
	}
	info.DurationMS = now().Sub(stageStart).Milliseconds()
	info.Processed = info.Total
	info.Passed = len(tcpData)
	info.Failed = StageFailedCount(info.Total, info.Passed)
	adapter.emitStageMetrics(info.Stage, "ms", pingDelayValues(tcpData, false), samplePingRows(tcpData, stageSampleLimit))
	return tcpData, afterStage(info, adapter)
}

func runTraceStage(info StageInfo, tcpData utils.PingDelaySet, adapter StageWorkflowAdapter, now func() time.Time) (utils.PingDelaySet, error) {
	if err := beforeStage(info, adapter); err != nil {
		return nil, err
	}
	stageStart := now()
	traceData := adapter.RunTrace(tcpData)
	info.DurationMS = now().Sub(stageStart).Milliseconds()
	info.Processed = info.Total
	info.Passed = len(traceData)
	info.Failed = StageFailedCount(info.Total, info.Passed)
	adapter.emitStageMetrics(info.Stage, "ms", pingDelayValues(traceData, true), samplePingRows(traceData, stageSampleLimit))
	return traceData, afterStage(info, adapter)
}

func runDownloadStage(info StageInfo, downloadInput utils.PingDelaySet, adapter StageWorkflowAdapter, now func() time.Time) (utils.DownloadSpeedSet, StageInfo, error) {
	if adapter.RunDownload == nil {
		info.Processed = info.Total
		info.Passed = len(downloadInput)
		info.Failed = StageFailedCount(info.Total, info.Passed)
		return utils.DownloadSpeedSet(downloadInput), info, nil
	}
	if err := beforeStage(info, adapter); err != nil {
		return nil, info, err
	}
	stageStart := now()
	speedData := adapter.RunDownload(downloadInput)
	info.DurationMS = now().Sub(stageStart).Milliseconds()
	info.Passed = len(speedData)
	if adapter.DownloadStageStats != nil {
		if processed, _, _, _, ok := adapter.DownloadStageStats(); ok {
			if processed < info.Passed {
				processed = info.Passed
			}
			info.Processed = processed
			info.Failed = max(0, processed-info.Passed)
			info.Skipped = max(0, info.Total-processed)
		} else {
			info.Processed = info.Total
			info.Failed = StageFailedCount(info.Total, info.Passed)
			info.Skipped = 0
		}
	} else {
		info.Processed = info.Total
		info.Failed = StageFailedCount(info.Total, info.Passed)
		info.Skipped = 0
	}
	adapter.emitStageMetrics(info.Stage, "mb_per_s", downloadSpeedValues(speedData), sampleSpeedRows(speedData, stageSampleLimit))
	return speedData, info, afterStage(info, adapter)
}

func beforeStage(info StageInfo, adapter StageWorkflowAdapter) error {
	if adapter.ConfigureProgress != nil {
		adapter.ConfigureProgress(info)
	}
	if adapter.BeforeStage != nil {
		return adapter.BeforeStage(info)
	}
	return nil
}

func afterStage(info StageInfo, adapter StageWorkflowAdapter) error {
	if adapter.AfterStage != nil {
		return adapter.AfterStage(info)
	}
	return nil
}

func cancelledDownloadStageResult(req StageWorkflowRequest, warnings []string, completedStages []string, speedData utils.DownloadSpeedSet, stage3Result StageInfo, adapter StageWorkflowAdapter) StageWorkflowResult {
	resultData := []utils.CloudflareIPData(speedData)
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
	summary := SummarizeProbeRows(rows, stage3Result.Total)
	summary.Failed = stage3Result.Failed
	summary.Processed = stage3Result.Processed
	summary.Skipped = stage3Result.Skipped
	return StageWorkflowResult{
		CompletedStages: append([]string(nil), completedStages...),
		CurrentStage:    StageDownload,
		RawResults:      append([]utils.CloudflareIPData(nil), resultData...),
		Results:         rows,
		Summary:         summary,
		TaskContext:     taskContext,
		Warnings:        DedupeStrings(warnings),
	}
}

func failedStageWorkflowResult(req StageWorkflowRequest, warnings []string, completedStages []string, currentStage string) StageWorkflowResult {
	return StageWorkflowResult{
		CompletedStages: append([]string(nil), completedStages...),
		CurrentStage:    currentStage,
		TaskContext:     req.TaskContext,
		Warnings:        DedupeStrings(warnings),
	}
}

func emptyStageWorkflowResult(req StageWorkflowRequest, warnings []string, completedStages []string, currentStage string) StageWorkflowResult {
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
	return StageWorkflowResult{
		CompletedStages: append([]string(nil), completedStages...),
		CurrentStage:    currentStage,
		Summary:         SummarizeProbeRows(nil, req.Source.CandidateCount),
		TaskContext:     taskContext,
		Warnings:        DedupeStrings(warnings),
	}
}
