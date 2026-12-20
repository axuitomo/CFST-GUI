package task

import (
	"context"
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

// Config is the complete mutable input for one probe engine. Engines copy the
// config on construction so callers may safely reuse and modify their input.
type Config struct {
	Routines                 int
	TCPPort                  int
	PingTimes                int
	SkipFirstLatencySample   bool
	TCPJitterThreshold       time.Duration
	TCPConnectTimeout        time.Duration
	TestAll                  bool
	IPFile                   string
	IPText                   string
	TraceStatusCode          int
	TraceCFColo              string
	TraceCFColoMode          string
	TraceCFColos             []string
	HeadRoutines             int
	HeadTestCount            int
	HeadMaxDelay             time.Duration
	HeadTimeout              time.Duration
	TraceURL                 string
	TraceColoMode            string
	ColoDictionaryPath       string
	SourceColoFilters        SourceColoFilterMap
	URL                      string
	URLs                     []string
	DownloadURLRotationOn429 bool
	Timeout                  time.Duration
	Disable                  bool
	MinSpeed                 float64
	DownloadSuccessLimit     int
	MinSpeedMetric           string
	DownloadRoutines         int
	DownloadGetConcurrency   int
	DownloadBufferKB         int
	DownloadHTTPProtocol     string
	DownloadSampleInterval   time.Duration
	DownloadWarmupDuration   time.Duration
	RetryMaxAttempts         int
	RetryBackoff             time.Duration
	CooldownFailures         int
	CooldownDuration         time.Duration
	UserAgent                string
	HostHeader               string
	SNI                      string
	CustomHostSNI            bool
	DownloadHostHeader       string
	DownloadSNI              string
	RequestHeaders           string
	CaptureAddress           string
	InsecureSkipVerify       bool
	Debug                    bool
	InputMaxDelay            time.Duration
	InputMinDelay            time.Duration
	InputMaxLossRate         float32
	PrintNum                 int
	Output                   string
	OutputAppend             bool
	OutputCSVEncoding        string
}

func DefaultConfig() Config {
	return Config{
		Routines:               defaultRoutinesForPlatform(runtime.GOOS),
		TCPPort:                defaultPort,
		PingTimes:              defaultPingTimes,
		SkipFirstLatencySample: true,
		TCPJitterThreshold:     defaultTCPJitterThreshold,
		TCPConnectTimeout:      defaultTCPConnectTimeout,
		IPFile:                 defaultInputFile,
		TraceStatusCode:        DefaultTraceStatusCode,
		HeadRoutines:           defaultHeadRoutines,
		HeadTestCount:          defaultHeadTestCount,
		HeadTimeout:            defaultHeadTimeout,
		TraceURL:               defaultTraceURL,
		TraceColoMode:          TraceColoModeStandard,
		URL:                    defaultURL,
		Timeout:                defaultTimeout,
		MinSpeed:               defaultMinSpeed,
		MinSpeedMetric:         utils.DownloadSpeedMetricAverage,
		DownloadRoutines:       defaultDownloadRoutines,
		DownloadGetConcurrency: defaultDownloadGetConcurrency,
		DownloadBufferKB:       defaultDownloadBufferKB,
		DownloadHTTPProtocol:   string(httpclient.ProtocolAuto),
		DownloadSampleInterval: defaultDownloadSpeedSampleInterval,
		DownloadWarmupDuration: defaultDownloadWarmupDuration,
		InsecureSkipVerify:     true,
		UserAgent:              httpcfg.DefaultUserAgent,
		InputMaxDelay:          utils.DefaultMaxDelay,
		InputMinDelay:          utils.DefaultMinDelay,
		InputMaxLossRate:       utils.DefaultMaxLossRate,
		PrintNum:               utils.DefaultPrintNum,
		Output:                 utils.DefaultOutput,
		OutputCSVEncoding:      utils.CSVEncodingUTF8,
	}
}

type Hooks struct {
	LatencyProgress     func(processed, passed, failed, total int)
	HeadProgress        func(processed, passed, failed, total int)
	TraceProgress       func(processed, passed, failed, total int)
	TraceDiagnostic     func(TraceDiagnostic)
	TraceInterrupt      func(stage, ip string, interrupt func()) func()
	DownloadProgress    func(processed, qualified, total int)
	DownloadSpeedSample func(sample DownloadSpeedSample)
	DownloadURLRotated  func(rotation DownloadURLRotation)
	DownloadInterrupt   func(stage, ip string, interrupt func()) func()
	ProbePause          func(stage, ip string)
	ProbeCancel         func(stage, ip string) bool
	ProbeContext        func() context.Context
	DebugEvent          func(event string, payload map[string]any)
	DebugEnabled        func() bool
	EdgeRejected        func(rejection EdgeRejection)
}

// EdgeRejection 描述一次 403 / 1034 边缘拒绝，界面事件流与调试日志共用同一份事实。
type EdgeRejection struct {
	Stage   string
	IP      string
	Note    string // 403 或 1034
	Reason  string // forbidden 或 edge_ip_restricted
	Ignored bool   // true 表示按配置屏蔽：跳过该 IP，不重试也不计入连续失败冷却
}

// DownloadStageSummary 记录阶段 3 实际执行结束时的统计口径，
// 区分“实测通过 / 实测失败 / 配额或取消导致的未测跳过”，避免把未测 IP 算进失败数。
type DownloadStageSummary struct {
	Total     int
	Processed int
	Passed    int
	Failed    int
	Skipped   int
}

type Engine struct {
	config Config
	hooks  Hooks

	cooldownMu    sync.Mutex
	cooldownFails map[string]int
	coloCache     engineColoDictionaryCache

	// workerPanics 记录异常退出的 worker 数。panic 只写调试日志，关掉 debug 时界面上
	// 完全看不到，所以另留一个不受 debug 开关约束的计数供上层拼 warning。
	workerPanics atomic.Int32

	// rejectMu 保护 rejectCounts：每个阶段按 reason 统计淘汰条数，阶段结束时
	// 由上层取走拼成一条「阶段汇总」，这样关掉调试日志也能看到漏斗为什么变窄。
	rejectMu     sync.Mutex
	rejectCounts map[string]map[string]int

	downloadStatsMu      sync.Mutex
	downloadStageSummary *DownloadStageSummary

	downloadURLMu    sync.RWMutex
	downloadURLs     []string
	downloadURLIndex int

	traceProbe            func(*Engine, *netIPAddr) traceProbeResult
	downloadHandler       func(*Engine, *netIPAddr) (float64, string)
	downloadHandlerResult func(*Engine, *netIPAddr) downloadResult
}

type engineColoDictionaryCache struct {
	sync.Mutex
	path    string
	lookup  *colodict.ColoLookup
	modTime time.Time
	size    int64
	// checkedAt is when the file was last stat'ed, which throttles the recheck.
	checkedAt time.Time
}

// netIPAddr is an alias used to keep test injection fields private without
// leaking implementation-only function types into the public API.
type netIPAddr = net.IPAddr

func NewEngine(config Config, hooks Hooks) *Engine {
	config.TraceCFColos = append([]string(nil), config.TraceCFColos...)
	config.URLs = append([]string(nil), config.URLs...)
	config.SourceColoFilters = CloneSourceColoFilterMap(config.SourceColoFilters)
	normalized := normalizeConfig(config)
	downloadURLs, downloadURLIndex := buildEngineDownloadURLList(normalized.URL, normalized.URLs)
	return &Engine{
		config:           normalized,
		hooks:            hooks,
		cooldownFails:    make(map[string]int),
		downloadURLs:     downloadURLs,
		downloadURLIndex: downloadURLIndex,
	}
}

func (e *Engine) Config() Config {
	config := e.config
	config.TraceCFColos = append([]string(nil), e.config.TraceCFColos...)
	config.URLs = append([]string(nil), e.config.URLs...)
	config.SourceColoFilters = CloneSourceColoFilterMap(e.config.SourceColoFilters)
	return config
}

func (e *Engine) SetHooks(hooks Hooks) {
	e.hooks = hooks
}

func (e *Engine) FilterPingResults(input utils.PingDelaySet) utils.PingDelaySet {
	filter := utils.FilterConfig{
		MaxDelay: e.config.InputMaxDelay, MinDelay: e.config.InputMinDelay,
		MaxLossRate: e.config.InputMaxLossRate, DebugEvent: e.debugEvent,
	}
	return utils.FilterPingLossRate(utils.FilterPingDelay(input, filter), filter)
}

func (e *Engine) CSVWriter() utils.CSVWriter {
	return utils.CSVWriter{Path: e.config.Output, Append: e.config.OutputAppend, Encoding: e.config.OutputCSVEncoding}
}

func (e *Engine) EmitTraceDiagnostic(diagnostic TraceDiagnostic) {
	e.emitTraceDiagnostic(diagnostic)
}

func (e *Engine) CheckPause(stage, ip string) {
	e.checkPause(stage, ip)
}

func (e *Engine) ResetCooldownCounters() {
	e.cooldownMu.Lock()
	clear(e.cooldownFails)
	e.cooldownMu.Unlock()
}

func (e *Engine) checkPause(stage, ip string) {
	if e != nil && e.hooks.ProbePause != nil {
		e.hooks.ProbePause(stage, ip)
	}
}

func (e *Engine) isCanceled(stage, ip string) bool {
	if e == nil {
		return false
	}
	if e.hooks.ProbeCancel != nil && e.hooks.ProbeCancel(stage, ip) {
		return true
	}
	return e.context().Err() != nil
}

func (e *Engine) context() context.Context {
	if e != nil && e.hooks.ProbeContext != nil {
		if ctx := e.hooks.ProbeContext(); ctx != nil {
			return ctx
		}
	}
	return context.Background()
}

// debugEnabled lets hot paths skip building a payload nobody will read.
func (e *Engine) debugEnabled() bool {
	if e == nil || e.hooks.DebugEvent == nil {
		return false
	}
	return e.hooks.DebugEnabled == nil || e.hooks.DebugEnabled()
}

func (e *Engine) debugEvent(event string, payload map[string]any) {
	e.emitDebugEvent(event, payload, true)
}

func (e *Engine) debugRejectLogOnly(payload map[string]any) {
	e.emitDebugEvent("stage.reject", payload, false)
}

func (e *Engine) emitDebugEvent(event string, payload map[string]any, countReject bool) {
	if e == nil {
		return
	}
	// 淘汰事件同时进阶段计数：调试日志可以关，但阶段汇总必须一直有数据。
	if countReject && event == "stage.reject" {
		e.noteStageReject(stringField(payload, "stage"), stringField(payload, "reason"))
	}
	if e.hooks.DebugEvent != nil {
		e.hooks.DebugEvent(event, payload)
	}
}

func (e *Engine) clearDownloadStageSummary() {
	if e == nil {
		return
	}
	e.downloadStatsMu.Lock()
	e.downloadStageSummary = nil
	e.downloadStatsMu.Unlock()
}

func (e *Engine) setDownloadStageSummary(summary DownloadStageSummary) {
	if e == nil {
		return
	}
	e.downloadStatsMu.Lock()
	copySummary := summary
	e.downloadStageSummary = &copySummary
	e.downloadStatsMu.Unlock()
}

// LastDownloadStageSummary 返回最近一次 TestDownloadSpeed 的阶段执行统计。
func (e *Engine) LastDownloadStageSummary() (DownloadStageSummary, bool) {
	if e == nil {
		return DownloadStageSummary{}, false
	}
	e.downloadStatsMu.Lock()
	defer e.downloadStatsMu.Unlock()
	if e.downloadStageSummary == nil {
		return DownloadStageSummary{}, false
	}
	return *e.downloadStageSummary, true
}
