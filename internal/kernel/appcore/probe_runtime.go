package appcore

import (
	"context"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

func (s *Service) probeNormalizeOptions() probecore.ProbeConfigNormalizeOptions {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.options.ProbeConfigOptions.ProbeNormalizeOptions
}

func (s *Service) runTCP(engine *task.Engine) (utils.PingDelaySet, error) {
	s.mu.RLock()
	run := s.options.ProbeHooks.RunTCP
	s.mu.RUnlock()
	if run != nil {
		return run(engine)
	}
	ping, err := engine.NewPing()
	if err != nil {
		return nil, err
	}
	return engine.FilterPingResults(ping.Run()), nil
}

func (s *Service) runTCPWithMCIS(engine *task.Engine, candidates map[string]probecore.MCISCandidate, sourceIPs []string, reuse bool) (utils.PingDelaySet, error) {
	if !reuse {
		return s.runTCP(engine)
	}

	result := make(utils.PingDelaySet, 0, len(sourceIPs))
	if strings.TrimSpace(engine.Config().IPText) != "" {
		measured, err := s.runTCP(engine)
		if err != nil {
			return nil, err
		}
		result = append(result, measured...)
	}
	for _, ipText := range sourceIPs {
		candidate, ok := candidates[ipText]
		if !ok {
			continue
		}
		sent := candidate.ProbeRounds
		if sent <= 0 {
			sent = 1
		}
		received := sent
		result = append(result, utils.CloudflareIPData{
			PingData:   &utils.PingData{IP: &net.IPAddr{IP: net.ParseIP(candidate.IP)}, Sended: sent, Received: received, Delay: time.Duration(candidate.TotalMS) * time.Millisecond, Colo: candidate.Colo},
			MCISPrefix: candidate.Prefix, MCISConnectMS: candidate.ConnectMS, MCISTLSMS: candidate.TLSMS,
			MCISTTFBMS: candidate.TTFBMS, MCISTotalMS: candidate.TotalMS, MCISPrefixSamples: candidate.PrefixSamples,
			MCISPrefixOK: candidate.PrefixOK, MCISPrefixFail: candidate.PrefixFail,
		})
	}
	slices.SortStableFunc(result, func(left, right utils.CloudflareIPData) int {
		if left.Delay < right.Delay {
			return -1
		}
		if left.Delay > right.Delay {
			return 1
		}
		return 0
	})
	return engine.FilterPingResults(result), nil
}

func (s *Service) runTrace(engine *task.Engine, input utils.PingDelaySet) utils.PingDelaySet {
	s.mu.RLock()
	run := s.options.ProbeHooks.RunTrace
	s.mu.RUnlock()
	if run != nil {
		return run(engine, input)
	}
	return engine.TestTraceAvailability(input)
}

func (s *Service) runDownload(engine *task.Engine, input utils.PingDelaySet) utils.DownloadSpeedSet {
	s.mu.RLock()
	run := s.options.ProbeHooks.RunDownload
	s.mu.RUnlock()
	if run != nil {
		return run(engine, input)
	}
	return engine.TestDownloadSpeed(input)
}

func (s *Service) configureStageProgress(engine *task.Engine, base task.Hooks, taskID string, info probecore.StageInfo, qualifiedTarget int) {
	hooks := base
	switch info.Stage {
	case probecore.StageTCP:
		hooks.LatencyProgress = func(processed, passed, failed, _ int) {
			s.emitProbeProgress(taskID, info.Stage, processed, passed, failed, info.Total, 0)
		}
	case probecore.StageTrace:
		hooks.TraceProgress = func(processed, passed, failed, total int) {
			s.emitProbeProgress(taskID, info.Stage, processed, passed, failed, total, 0)
		}
	case probecore.StageDownload:
		hooks.DownloadProgress = func(processed, qualified, _ int) {
			failed := max(0, processed-qualified)
			s.emitProbeProgressWithURL(taskID, info.Stage, processed, qualified, failed, info.Total, qualifiedTarget, engine.CurrentDownloadURL())
		}
		hooks.DownloadSpeedSample = func(sample task.DownloadSpeedSample) { s.emitProbeSpeed(taskID, sample) }
		hooks.DownloadURLRotated = func(rotation task.DownloadURLRotation) { s.emitDownloadURLRotated(taskID, rotation) }
	}
	engine.SetHooks(hooks)
}

func (s *Service) beforeProbeStage(engine *task.Engine, cfg probecore.ProbeConfig, taskID string, info probecore.StageInfo) {
	engine.CheckPause(info.Stage, "")
	if info.Stage != probecore.StageDownload || info.Total > 0 {
		qualifiedTarget := 0
		activeURL := ""
		if info.Stage == probecore.StageDownload {
			qualifiedTarget = cfg.DownloadSuccessLimit
			activeURL = engine.CurrentDownloadURL()
		}
		s.emitProbeProgressWithURL(taskID, info.Stage, 0, 0, 0, info.Total, qualifiedTarget, activeURL)
	}
	s.DebugLogger().Event("stage.start", map[string]any{"counts": map[string]any{"input": info.Input, "total": info.Total}, "message": i18n.Text("开始探测阶段。", "Probe stage started."), "stage": info.Stage, "task_id": taskID, "config": debugProbeConfigSummary(cfg)})
}

func (s *Service) afterProbeStage(engine *task.Engine, cfg probecore.ProbeConfig, taskID string, info probecore.StageInfo) {
	stageCounts := debugStageCounts(info.Total, info.Passed, info.Failed)
	summaryCounts := map[string]any{"failed": info.Failed, "input": info.Input, "passed": info.Passed, "total": info.Total}
	if info.Stage == probecore.StageDownload || info.Processed > 0 || info.Skipped > 0 {
		stageCounts["processed"] = info.Processed
		stageCounts["skipped"] = info.Skipped
		summaryCounts["processed"] = info.Processed
		summaryCounts["skipped"] = info.Skipped
	}
	s.DebugLogger().Event("stage.complete", map[string]any{"counts": stageCounts, "duration_ms": info.DurationMS, "message": i18n.Text("探测阶段完成。", "Probe stage completed."), "stage": info.Stage, "task_id": taskID})
	_ = s.PublishProbeEvent(context.Background(), ProbeEvent{Event: "probe.stage_summary", TaskID: taskID, Payload: map[string]any{
		"counts":      summaryCounts,
		"duration_ms": info.DurationMS,
		"reasons":     stageRejectReasonEntries(engine.TakeStageRejectCounts(info.Stage)),
		"stage":       info.Stage,
	}})
}
