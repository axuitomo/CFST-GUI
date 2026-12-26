package probe

import (
	"math"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/probecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

type ProbeEngineOptions struct {
	CaptureAddress   string
	ColoPaths        colodict.Paths
	OutputFile       string
	SourceColoFilter task.SourceColoFilterMap
	Hooks            task.Hooks
}

func NewProbeEngine(cfg probecore.ProbeConfig, options ProbeEngineOptions) (*task.Engine, error) {
	resolvedTraceColos, err := ResolveConfiguredColos(options.ColoPaths, cfg.TraceCFColo, i18n.Text("第二阶段全局 COLO 筛选", "Stage 2 global COLO filter"))
	if err != nil {
		return nil, err
	}
	return task.NewEngine(task.Config{
		Routines:                 cfg.Routines,
		HeadRoutines:             cfg.HeadRoutines,
		HeadTestCount:            traceEngineLimit(cfg.HeadTestCount),
		HeadTimeout:              time.Duration(cfg.Stage2TimeoutMS) * time.Millisecond,
		PingTimes:                cfg.PingTimes,
		SkipFirstLatencySample:   cfg.SkipFirstLatency,
		TCPJitterThreshold:       time.Duration(cfg.TCPJitterThresholdMS) * time.Millisecond,
		TCPConnectTimeout:        time.Duration(cfg.Stage1TimeoutMS) * time.Millisecond,
		DownloadRoutines:         cfg.Stage3Concurrency,
		DownloadGetConcurrency:   cfg.DownloadGetConcurrency,
		DownloadBufferKB:         cfg.DownloadBufferKB,
		DownloadHTTPProtocol:     cfg.DownloadHTTPProtocol,
		DownloadSampleInterval:   time.Duration(cfg.DownloadSpeedSampleIntervalMS) * time.Millisecond,
		Timeout:                  time.Duration(cfg.DownloadTimeSeconds) * time.Second,
		DownloadWarmupDuration:   time.Duration(cfg.DownloadWarmupSeconds) * time.Second,
		TCPPort:                  cfg.TCPPort,
		URL:                      cfg.URL,
		URLs:                     cfg.DownloadURLs,
		DownloadURLRotationOn429: cfg.DownloadURLRotationOn429,
		TraceURL:                 cfg.TraceURL,
		TraceColoMode:            cfg.TraceColoMode,
		ColoDictionaryPath:       options.ColoPaths.Colo,
		SourceColoFilters:        options.SourceColoFilter,
		UserAgent:                cfg.UserAgent,
		HostHeader:               cfg.HostHeader,
		SNI:                      cfg.SNI,
		DownloadHostHeader:       cfg.DownloadHostHeader,
		DownloadSNI:              cfg.DownloadSNI,
		CustomHostSNI:            probecore.HasCustomRequestAuthority(cfg),
		RequestHeaders:           cfg.RequestHeaders,
		CaptureAddress:           options.CaptureAddress,
		InsecureSkipVerify:       !cfg.VerifyTLSCertificate,
		TraceStatusCode:          cfg.TraceStatusCode,
		TraceCFColo:              cfg.TraceCFColo,
		TraceCFColoMode:          cfg.TraceCFColoMode,
		TraceCFColos:             resolvedTraceColos,
		MinSpeed:                 cfg.MinSpeedMB,
		FallbackMinSpeed:         cfg.FallbackMinSpeedMB,
		DownloadSuccessLimit:     cfg.DownloadSuccessLimit,
		MinSpeedMetric:           cfg.DownloadSpeedMetric,
		Disable:                  cfg.DisableDownload,
		TestAll:                  cfg.TestAll,
		RetryMaxAttempts:         cfg.RetryMaxAttempts,
		RetryBackoff:             time.Duration(cfg.RetryBackoffMS) * time.Millisecond,
		CooldownFailures:         cfg.CooldownFailures,
		CooldownDuration:         time.Duration(cfg.CooldownMS) * time.Millisecond,
		IPFile:                   cfg.IPFile,
		IPText:                   cfg.IPText,
		InputMaxDelay:            time.Duration(cfg.MaxDelayMS) * time.Millisecond,
		InputMinDelay:            time.Duration(cfg.MinDelayMS) * time.Millisecond,
		InputMaxLossRate:         float32(cfg.MaxLossRate),
		PrintNum:                 cfg.PrintNum,
		Output:                   options.OutputFile,
		OutputAppend:             cfg.ExportAppend,
		OutputCSVEncoding:        cfg.CSVEncoding,
		Debug:                    cfg.Debug,
	}, options.Hooks), nil
}

// The shared workflow owns stage transitions; keep the task engine from applying its legacy default cap.
func traceEngineLimit(configuredLimit int) int {
	if configuredLimit <= 0 {
		return math.MaxInt
	}
	return configuredLimit
}
