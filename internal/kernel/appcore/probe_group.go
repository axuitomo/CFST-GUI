package appcore

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/diagnostics"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/probe"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

type probeGroupRequest struct {
	Config            probecore.ProbeConfig
	ConfigWarnings    []string
	DisableDebugLog   bool
	DisableExport     bool
	MCISCandidates    map[string]probecore.MCISCandidate
	SourceColoFilters task.SourceColoFilterMap
	SourceDomains     map[string]string
	SourcePorts       map[string]int
	SourceStatuses    []contracts.SourceStatus
	SourceText        string
	Source            probecore.SourceSummary
	TaskContext       probecore.TaskContext
	TaskID            string
}

func (s *Service) runProbeGroup(ctx context.Context, request probeGroupRequest) (contracts.ProbeRunResult, error) {
	started := s.now()
	cfg, normalizeWarnings := probecore.NormalizeProbeConfig(request.Config, s.probeNormalizeOptions())
	warnings := append(append([]string(nil), request.ConfigWarnings...), normalizeWarnings...)
	closeLog := func() {}
	debugWarnings := []string{}
	debugLogPath := s.probeDebugLogPath(cfg)
	if !request.DisableDebugLog {
		closeLog, debugWarnings, debugLogPath = s.configureProbeDebug(cfg, request.TaskID)
	}
	defer closeLog()

	s.debugProbeStart(cfg, request.TaskID, request.SourceStatuses)
	source := request.Source
	var err error
	if source.ValidCount == 0 {
		// 调用方没有携带预解析结果时才回退到文本解析（保留 CLI 与测试路径）。
		_, parsed, parseErr := resolveServiceProbeSource(cfg, request.SourceText, s.sourceResolver(cfg))
		source, err = parsed, parseErr
	}
	if err != nil || source.ValidCount == 0 {
		if err == nil {
			err = errors.New(i18n.Text("没有可用的 IP/CIDR/域名输入", "No valid IP/CIDR/domain inputs available"))
		}
		s.logProbeFailed(request.TaskID, "stage0_pool", started, nil, err, false, map[string]any{"debug_log_path": debugLogPath})
		return contracts.ProbeRunResult{}, err
	}
	if s.probeCancelled(ctx, request.TaskID) {
		return contracts.ProbeRunResult{}, probecore.ErrProbeCanceled
	}
	cfg.IPText = strings.Join(source.Valid, ",")
	traceDiagnostics := diagnostics.NewTraceDiagnostics(cfg.TraceColoMode, cfg.TraceURL)
	baseHooks := task.Hooks{
		DebugEvent: s.DebugLogger().Event, DebugEnabled: s.DebugLogger().Enabled,
		EdgeRejected:    func(rejection task.EdgeRejection) { s.publishEdgeRejected(request.TaskID, rejection) },
		TraceDiagnostic: traceDiagnostics.Record,
		ProbePause:      func(stage, ip string) { s.waitProbePaused(request.TaskID, stage, ip) },
		ProbeCancel:     func(stage, ip string) bool { return s.runtime.IsCancelRequested(request.TaskID) },
		ProbeContext:    func() context.Context { return ctx },
		TraceInterrupt: func(stage, ip string, interrupt func()) func() {
			return s.runtime.RegisterInterrupt(request.TaskID, stage, interrupt)
		},
		DownloadInterrupt: func(stage, ip string, interrupt func()) func() {
			return s.runtime.RegisterInterrupt(request.TaskID, stage, interrupt)
		},
	}
	engineCfg := cfg
	reuseMCIS := cfg.TCPPort == 443 && len(request.MCISCandidates) > 0
	if reuseMCIS {
		unmeasured := make([]string, 0, len(source.Valid))
		for _, ip := range source.Valid {
			if _, ok := request.MCISCandidates[ip]; !ok {
				unmeasured = append(unmeasured, ip)
			}
		}
		engineCfg.IPText = strings.Join(unmeasured, ",")
	}
	engine, err := probe.NewProbeEngine(engineCfg, probe.ProbeEngineOptions{
		CaptureAddress: effectiveServiceCaptureAddress(cfg), ColoPaths: colodict.DefaultPaths(s.StorageLayout().Root),
		OutputFile: currentServiceOutputFile(cfg), SourceColoFilter: request.SourceColoFilters, Hooks: baseHooks,
	})
	if err != nil {
		return contracts.ProbeRunResult{}, err
	}
	s.DebugLogger().Event("stage.complete", map[string]any{
		"counts": debugStage0Counts(source, source.InvalidCount), "duration_ms": s.now().Sub(started).Milliseconds(),
		"message": i18n.Text("IP 池生成完成。", "IP pool built."), "source": debugSourceSummary(source, request.SourceStatuses),
		"stage": "stage0_pool", "task_id": request.TaskID,
	})
	completedStages := []string{"stage0_pool"}
	stageResult, err := probecore.RunProbeStages(probecore.StageWorkflowRequest{
		Config: probecore.StageWorkflowConfig{
			DisableDownload: cfg.DisableDownload, DisableResultLimit: request.DisableExport,
			DownloadSpeedMetric: cfg.DownloadSpeedMetric, PrintNum: cfg.PrintNum,
			Stage2Limit: cfg.HeadTestCount, Stage3Limit: cfg.Stage3Limit, TCPPort: cfg.TCPPort,
		},
		ConfigWarnings: warnings, DebugWarnings: debugWarnings, SourceDomains: request.SourceDomains, SourcePorts: request.SourcePorts,
		Source: source, TaskContext: request.TaskContext,
	}, probecore.StageWorkflowAdapter{
		ConfigureProgress: func(info probecore.StageInfo) {
			s.configureStageProgress(engine, baseHooks, request.TaskID, info, cfg.DownloadSuccessLimit)
		},
		DownloadStageStats: func() (int, int, int, int, bool) {
			stats, ok := engine.LastDownloadStageSummary()
			if !ok {
				return 0, 0, 0, 0, false
			}
			return stats.Processed, stats.Passed, stats.Failed, stats.Skipped, true
		},
		EmitEvent:          s.DebugLogger().Event,
		EstimateTraceTotal: engine.EstimateTraceProbeCount,
		BeforeStage: func(info probecore.StageInfo) error {
			s.beforeProbeStage(engine, cfg, request.TaskID, info)
			return nil
		},
		AfterStage: func(info probecore.StageInfo) error {
			s.afterProbeStage(engine, cfg, request.TaskID, info)
			if s.runtime.IsCancelRequested(request.TaskID) {
				return probecore.ErrProbeCanceled
			}
			return nil
		},
		Now: s.now,
		RunTCP: func() (utils.PingDelaySet, error) {
			return s.runTCPWithMCIS(engine, request.MCISCandidates, source.Valid, reuseMCIS)
		},
		RunTrace:    func(input utils.PingDelaySet) utils.PingDelaySet { return s.runTrace(engine, input) },
		RunDownload: func(input utils.PingDelaySet) utils.DownloadSpeedSet { return s.runDownload(engine, input) },
	})
	completedStages = append(completedStages, stageResult.CompletedStages...)
	// worker panic 只写调试日志，关掉 debug 就完全无声；用 warning 把“结果为什么少了”说出来。
	if panics := engine.WorkerPanicCount(); panics > 0 {
		stageResult.Warnings = append(stageResult.Warnings, i18n.Textf("有 %d 个探测 worker 异常退出（程序内部错误），对应 IP 已按失败处理；结果可能少于候选数。重新运行并开启调试日志可看到具体 IP 与原因。", "%d probe worker(s) panicked (internal error); those IPs were marked failed so results may be fewer than candidates. Enable debug logging and re-run to inspect the affected IPs and causes.", panics))
	}
	// 启动自检没补上 COLO 词典时也说出来：否则结果里 COLO 全空，用户无从判断是网络还是程序问题。
	if warning := s.ColoDictionaryWarning(); warning != "" {
		stageResult.Warnings = append(stageResult.Warnings, warning+i18n.Text("；COLO 仍可从 trace 获取，结果里的 COLO 列可能为空。", "; COLO can still be read from trace, and the COLO column in results may be empty."))
	}
	if err != nil {
		failureStage := ""
		tracePayload := traceDiagnostics.Payload()
		if !errors.Is(err, probecore.ErrProbeCanceled) && !traceDiagnostics.Empty() && stageResult.CurrentStage == probecore.StageTrace {
			failureStage = probecore.StageTrace
			rawError := err.Error()
			summary := diagnostics.StageTraceFailureMessage(traceDiagnostics.Summary(), rawError)
			if tracePayload == nil {
				tracePayload = map[string]any{}
			}
			tracePayload["raw_error"], tracePayload["summary"] = rawError, summary
			err = errors.New(summary)
		}
		if errors.Is(err, probecore.ErrProbeCanceled) && stageResult.CurrentStage == probecore.StageDownload && len(stageResult.RawResults) > 0 {
			outputFile := ""
			resultWarnings := append([]string(nil), stageResult.Warnings...)
			if !request.DisableExport {
				exported, exportErr := s.exportProbeResultsNoPause(context.WithoutCancel(ctx), cfg, request.TaskID, debugLogPath, stageResult.RawResults)
				resultWarnings = append(resultWarnings, exported.Warnings...)
				if exportErr == nil {
					outputFile = exported.OutputFile
				} else {
					resultWarnings = append(resultWarnings, i18n.Textf("提前导出结果失败：%v", "Early result export failed: %v", exportErr))
				}
			}
			return contracts.ProbeRunResult{
				Config: cfg, DebugLogPath: debugLogPath, DurationMS: s.now().Sub(started).Milliseconds(),
				FailureStage: stageResult.CurrentStage, OutputFile: outputFile,
				RawResults: append([]utils.CloudflareIPData(nil), stageResult.RawResults...),
				Results:    stageResult.Results, SchemaVersion: CommandSchemaVersion, Source: source,
				StartedAt: started.Format(time.RFC3339), Summary: stageResult.Summary, TaskID: request.TaskID,
				TaskContext: stageResult.TaskContext, TraceDiagnostics: traceDiagnostics.Payload(),
				Warnings: probecore.DedupeStrings(resultWarnings),
			}, err
		}
		if !errors.Is(err, probecore.ErrProbeCanceled) {
			extra := tracePayload
			if extra == nil {
				extra = map[string]any{}
			}
			extra["debug_log_path"] = debugLogPath
			s.logProbeFailed(request.TaskID, stageResult.CurrentStage, started, completedStages, err, false, extra)
		}
		return contracts.ProbeRunResult{DebugLogPath: debugLogPath, FailureStage: failureStage, TraceDiagnostics: tracePayload, Warnings: probecore.DedupeStrings(stageResult.Warnings)}, err
	}
	if s.probeCancelled(ctx, request.TaskID) {
		return contracts.ProbeRunResult{DebugLogPath: debugLogPath, Warnings: probecore.DedupeStrings(stageResult.Warnings)}, probecore.ErrProbeCanceled
	}
	outputFile := ""
	resultWarnings := append([]string(nil), stageResult.Warnings...)
	if len(stageResult.RawResults) > 0 && !request.DisableExport {
		exported, exportErr := s.exportProbeResults(ctx, cfg, request.TaskID, debugLogPath, stageResult.RawResults)
		resultWarnings = append(resultWarnings, exported.Warnings...)
		if exportErr != nil {
			return contracts.ProbeRunResult{DebugLogPath: debugLogPath, Warnings: probecore.DedupeStrings(resultWarnings)}, exportErr
		}
		outputFile = exported.OutputFile
	}
	result := contracts.ProbeRunResult{
		Config: cfg, DebugLogPath: debugLogPath, DurationMS: s.now().Sub(started).Milliseconds(),
		OutputFile: outputFile, RawResults: append([]utils.CloudflareIPData(nil), stageResult.RawResults...),
		Results: stageResult.Results, SchemaVersion: CommandSchemaVersion, Source: source,
		StartedAt: started.Format(time.RFC3339), Summary: stageResult.Summary, TaskID: request.TaskID, TaskContext: stageResult.TaskContext,
		TraceDiagnostics: traceDiagnostics.Payload(), Warnings: probecore.DedupeStrings(resultWarnings),
	}
	if diagnostics.ShouldMarkTraceFailureStage(stageResult.CompletedStages, traceDiagnostics, stageResult.RawResults) {
		result.FailureStage = probecore.StageTrace
	}
	s.DebugLogger().Event("probe.complete", map[string]any{
		"counts":      map[string]any{"exported": len(result.Results), "failed": result.Summary.Failed, "passed": result.Summary.Passed, "total": result.Summary.Total},
		"duration_ms": result.DurationMS, "message": i18n.Text("探测任务完成。", "Probe task completed."), "output_file": result.OutputFile,
		"completed_stages": completedStages, "task_id": request.TaskID, "warnings": result.Warnings,
	})
	return result, nil
}

func effectiveServiceCaptureAddress(cfg probecore.ProbeConfig) string {
	if !cfg.Debug || !cfg.DebugCaptureEnabled || strings.TrimSpace(cfg.DebugCaptureAddress) == "" {
		return ""
	}
	return httpcfg.Resolve("", "", "", cfg.DebugCaptureAddress, true).CaptureAddress
}
