package appcore

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/probe"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

var errCanaryProbeSkippedActive = errors.New("canary probe skipped: active probe runtime")

func (s *Service) newCanaryProbeEngine(ctx context.Context, cfg probecore.ProbeConfig, ips []string) (*task.Engine, map[string]bool, error) {
	cfg.IPFile = ""
	cfg.IPText = strings.Join(ips, ",")

	edgeRejected := make(map[string]bool)
	var edgeMu sync.Mutex
	recordEdge := func(rawIP string) {
		if ip := canonicalIPString(rawIP); ip != "" {
			edgeMu.Lock()
			edgeRejected[ip] = true
			edgeMu.Unlock()
		}
	}

	engine, err := probe.NewProbeEngine(cfg, probe.ProbeEngineOptions{
		CaptureAddress: effectiveServiceCaptureAddress(cfg),
		ColoPaths:      colodict.DefaultPaths(s.StorageLayout().Root),
		Hooks: task.Hooks{
			DebugEvent:   s.DebugLogger().Event,
			DebugEnabled: s.DebugLogger().Enabled,
			ProbeContext: func() context.Context { return ctx },
			EdgeRejected: func(rej task.EdgeRejection) {
				recordEdge(rej.IP)
			},
			TraceDiagnostic: func(diag task.TraceDiagnostic) {
				if diag.StatusCode == http.StatusForbidden {
					recordEdge(diag.IP)
				}
			},
		},
	})
	if err != nil {
		return nil, nil, err
	}
	return engine, edgeRejected, nil
}

func (s *Service) acquireCanaryProbeLock(ctx context.Context, taskID string) (func(), error) {
	id := strings.TrimSpace(taskID)
	if id == "" {
		id = "canary-inspection"
	}
	tryAcquire := func() (func(), bool, error) {
		s.probeInitMu.Lock()
		defer s.probeInitMu.Unlock()
		if s.hasActiveProbeRuntimeUnlocked() {
			return nil, false, errCanaryProbeSkippedActive
		}
		if s.probeMu.TryLock() {
			s.canaryProbeTaskID = id
			return func() {
				s.probeInitMu.Lock()
				s.canaryProbeTaskID = ""
				s.probeInitMu.Unlock()
				s.probeMu.Unlock()
			}, true, nil
		}
		return nil, false, nil
	}
	if unlock, ok, err := tryAcquire(); err != nil || ok {
		return unlock, err
	}
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
			if unlock, ok, err := tryAcquire(); err != nil || ok {
				return unlock, err
			}
		}
	}
}

func (s *Service) canaryLevel2Timeout(snapshot map[string]any, ipCount int) time.Duration {
	probeCfg, _ := s.probeConfigFromSnapshot(snapshot)
	cfg, _ := probecore.NormalizeProbeConfig(probeCfg, s.probeNormalizeOptions())
	perIP := time.Duration(max(1, cfg.DownloadTimeSeconds+cfg.DownloadWarmupSeconds+2)) * time.Second
	conc := max(1, cfg.Stage3Concurrency)
	batches := (max(1, ipCount) + conc - 1) / conc
	est := time.Duration(batches)*perIP + 2*time.Minute
	return max(3*time.Minute, min(est, 15*time.Minute))
}

func (s *Service) executeCanaryLevel1Trace(ctx context.Context, taskID string, snapshot map[string]any, ips []string) (map[string]bool, error) {
	unlock, lockErr := s.acquireCanaryProbeLock(ctx, taskID)
	if lockErr != nil {
		return nil, lockErr
	}
	defer unlock()

	s.mu.RLock()
	hook := s.options.CanaryHooks.RunLevel1Trace
	s.mu.RUnlock()
	if hook != nil {
		return hook(ctx, snapshot, ips)
	}

	probeCfg, _ := s.probeConfigFromSnapshot(snapshot)
	cfg, _ := probecore.NormalizeProbeConfig(probeCfg, s.probeNormalizeOptions())
	cfg.HeadTestCount = 0
	cfg.TraceCFColo = ""

	engine, edgeRejected, err := s.newCanaryProbeEngine(ctx, cfg, ips)
	if err != nil {
		return nil, err
	}

	pingSet := canaryPingSetFromIPs(ips)
	_ = s.runTrace(engine, pingSet)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return edgeRejected, nil
}

func (s *Service) executeCanaryLevel2Probe(ctx context.Context, taskID string, snapshot map[string]any, ips []string, minSpeedMBs float64) (map[string]bool, map[string]bool, error) {
	unlock, lockErr := s.acquireCanaryProbeLock(ctx, taskID)
	if lockErr != nil {
		return nil, nil, lockErr
	}
	defer unlock()

	s.mu.RLock()
	hook := s.options.CanaryHooks.RunLevel2Probe
	s.mu.RUnlock()
	if hook != nil {
		return hook(ctx, snapshot, ips, minSpeedMBs)
	}

	probeCfg, _ := s.probeConfigFromSnapshot(snapshot)
	cfg, _ := probecore.NormalizeProbeConfig(probeCfg, s.probeNormalizeOptions())
	cfg.DisableDownload = false
	cfg.HeadTestCount = 0
	cfg.Stage3Limit = 0
	cfg.PrintNum = 0
	cfg.DownloadSuccessLimit = 0
	if minSpeedMBs > cfg.MinSpeedMB {
		cfg.MinSpeedMB = minSpeedMBs
	}

	engine, edgeRejected, err := s.newCanaryProbeEngine(ctx, cfg, ips)
	if err != nil {
		return nil, nil, err
	}

	tcpData, tcpErr := s.runTCP(engine)
	if tcpErr != nil {
		return nil, nil, tcpErr
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	traceData := s.runTrace(engine, tcpData)
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	downloadData := s.runDownload(engine, traceData)
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}

	passed := make(map[string]bool, len(downloadData))
	for _, item := range downloadData {
		if item.IP == nil {
			continue
		}
		speedMB := utils.DownloadSpeedMBPerSecond(utils.DownloadSpeedForMetric(item, cfg.DownloadSpeedMetric))
		if speedMB < cfg.MinSpeedMB {
			continue
		}
		if ip := canonicalIPString(item.IP.String()); ip != "" {
			passed[ip] = true
		}
	}
	return passed, edgeRejected, nil
}

func canaryPingSetFromIPs(ips []string) utils.PingDelaySet {
	set := make(utils.PingDelaySet, 0, len(ips))
	for _, raw := range ips {
		parsed := net.ParseIP(strings.TrimSpace(raw))
		if parsed == nil {
			continue
		}
		set = append(set, utils.CloudflareIPData{
			PingData: &utils.PingData{
				IP: &net.IPAddr{IP: parsed},
			},
		})
	}
	return set
}
