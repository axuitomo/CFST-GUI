package task

import (
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
)

func stringField(payload map[string]any, key string) string {
	value, _ := payload[key].(string)
	return value
}

// noteStageReject 按阶段累计淘汰原因。stage 为空时不计数，避免脏数据混进汇总。
func (e *Engine) noteStageReject(stage, reason string) {
	if e == nil || stage == "" || reason == "" {
		return
	}
	e.rejectMu.Lock()
	defer e.rejectMu.Unlock()
	if e.rejectCounts == nil {
		e.rejectCounts = make(map[string]map[string]int)
	}
	counts := e.rejectCounts[stage]
	if counts == nil {
		counts = make(map[string]int)
		e.rejectCounts[stage] = counts
	}
	counts[reason]++
}

// TakeStageRejectCounts 取走某阶段的淘汰原因计数（取走后清零），阶段汇总只读一次。
func (e *Engine) TakeStageRejectCounts(stage string) map[string]int {
	if e == nil || stage == "" {
		return nil
	}
	e.rejectMu.Lock()
	defer e.rejectMu.Unlock()
	counts := e.rejectCounts[stage]
	if counts == nil {
		return nil
	}
	delete(e.rejectCounts, stage)
	return counts
}

// noteEdgeRejected 把 403 / 1034 拒绝交给上层。和 debugEvent 不同，这条不受 debug 开关约束，
// 界面日志流靠它才能直接看到被边缘拒绝的 IP。
func (e *Engine) noteEdgeRejected(rejection EdgeRejection) {
	if e == nil {
		return
	}
	// 403 / 1034 不走 debugEvent，阶段汇总的淘汰原因要在这里单独计数。
	e.noteStageReject(rejection.Stage, rejection.Reason)
	if e.hooks.EdgeRejected != nil {
		e.hooks.EdgeRejected(rejection)
	}
}

func normalizeConfig(config Config) Config {
	defaults := DefaultConfig()
	if config.Routines <= 0 {
		config.Routines = defaults.Routines
	} else if config.Routines > MaxRoutines {
		config.Routines = MaxRoutines
	}
	if config.TCPPort <= 0 || config.TCPPort >= 65535 {
		config.TCPPort = defaults.TCPPort
	}
	if config.PingTimes <= 0 {
		config.PingTimes = defaults.PingTimes
	} else if config.PingTimes < MinPingTimes {
		config.PingTimes = MinPingTimes
	} else if config.PingTimes > MaxPingTimes {
		config.PingTimes = MaxPingTimes
	}
	if config.TCPJitterThreshold <= 0 {
		config.TCPJitterThreshold = defaults.TCPJitterThreshold
	}
	if config.TCPConnectTimeout <= 0 {
		config.TCPConnectTimeout = defaults.TCPConnectTimeout
	}
	if config.IPFile == "" {
		config.IPFile = defaults.IPFile
	}
	config.HeadRoutines = NormalizeTraceRoutines(config.HeadRoutines)
	if config.HeadTestCount <= 0 {
		config.HeadTestCount = defaults.HeadTestCount
	}
	if config.HeadTimeout <= 0 {
		config.HeadTimeout = defaults.HeadTimeout
	}
	if config.TraceURL == "" {
		config.TraceURL = defaults.TraceURL
	}
	if config.TraceColoMode == "" {
		config.TraceColoMode = defaults.TraceColoMode
	}
	if config.URL == "" {
		config.URL = defaults.URL
	}
	if config.Timeout <= 0 {
		config.Timeout = defaults.Timeout
	}
	if config.MinSpeedMetric == "" {
		config.MinSpeedMetric = defaults.MinSpeedMetric
	}
	if config.DownloadRoutines <= 0 {
		config.DownloadRoutines = defaults.DownloadRoutines
	} else if config.DownloadRoutines > MaxDownloadRoutines {
		// Clamp to the ceiling instead of the default so a too-large value keeps
		// its intent (run faster) rather than silently going serial.
		config.DownloadRoutines = MaxDownloadRoutines
	}
	if config.DownloadGetConcurrency <= 0 {
		config.DownloadGetConcurrency = defaults.DownloadGetConcurrency
	} else if config.DownloadGetConcurrency > MaxDownloadGetConcurrency {
		config.DownloadGetConcurrency = MaxDownloadGetConcurrency
	}
	if config.DownloadBufferKB < MinDownloadBufferKB || config.DownloadBufferKB > MaxDownloadBufferKB {
		config.DownloadBufferKB = defaults.DownloadBufferKB
	}
	config.DownloadHTTPProtocol = string(httpclient.NormalizeProtocol(config.DownloadHTTPProtocol, httpclient.ProtocolAuto))
	if config.DownloadSampleInterval <= 0 {
		config.DownloadSampleInterval = defaults.DownloadSampleInterval
	}
	if config.DownloadWarmupDuration < 0 {
		config.DownloadWarmupDuration = 0
	}
	if config.UserAgent == "" {
		config.UserAgent = defaults.UserAgent
	}
	return config
}

func makeBoundedChan[T any](size, fallback, ceiling int) chan T {
	if size <= 0 {
		return make(chan T, fallback)
	}
	if size > ceiling {
		return make(chan T, ceiling)
	}
	return make(chan T, size)
}
