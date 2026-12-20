package probecore

import (
	"encoding/base64"
	"net/url"
	"runtime"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

func NormalizeProbeConfig(cfg ProbeConfig, options ProbeConfigNormalizeOptions) (ProbeConfig, []string) {
	options = normalizeProbeConfigOptions(options)
	def := DefaultProbeConfig()
	warnings := make([]string, 0)
	warn := func(zh, en string, args ...any) {
		if len(args) == 0 {
			warnings = append(warnings, i18n.Text(zh, en))
			return
		}
		warnings = append(warnings, i18n.Textf(zh, en, args...))
	}
	if cfg.Strategy == "" && cfg.Routines == 0 && cfg.PingTimes == 0 && cfg.URL == "" {
		def.TraceURL, _ = DeriveTraceURL(def.URL)
		return def, nil
	}
	switch strategy := strings.ToLower(strings.TrimSpace(cfg.Strategy)); strategy {
	case "":
		cfg.Strategy = def.Strategy
	case "fast", "latency":
		cfg.Strategy = "fast"
	case "full", "speed", "exhaustive":
		cfg.Strategy = "full"
	default:
		warn("未知探测策略 %q，已改为 %s。", "Unknown probe strategy %q; changed to %s.", cfg.Strategy, def.Strategy)
		cfg.Strategy = def.Strategy
	}
	if cfg.MCISBudget < 0 {
		warn("MICS 抽样预算不能为负数，已改为自动。", "MCIS sampling budget cannot be negative; changed to automatic.")
		cfg.MCISBudget = 0
	}
	if cfg.MCISConcurrency < 0 {
		warn("MICS 抽样并发不能为负数，已改为自动。", "MCIS sampling concurrency cannot be negative; changed to automatic.")
		cfg.MCISConcurrency = 0
	}
	if cfg.Routines <= 0 {
		warn("TCP并发线程必须大于 0，已改为 %d。", "TCP concurrency threads must be greater than 0; changed to %d.", def.Routines)
		cfg.Routines = def.Routines
	} else if cfg.Routines > options.MaxTCPRoutines {
		warn("TCP并发线程最大支持 %d，已改为 %d。", "TCP concurrency threads support at most %d; changed to %d.", options.MaxTCPRoutines, options.MaxTCPRoutines)
		cfg.Routines = options.MaxTCPRoutines
	}
	normalizedHeadRoutines := task.NormalizeTraceRoutines(cfg.HeadRoutines)
	if normalizedHeadRoutines != cfg.HeadRoutines {
		if cfg.HeadRoutines > task.MaxTraceRoutines {
			warn("追踪并发线程最大支持 %d，已改为 %d。", "Trace concurrency threads support at most %d; changed to %d.", task.MaxTraceRoutines, normalizedHeadRoutines)
		} else {
			warn("追踪并发线程必须大于 0，已改为 %d。", "Trace concurrency threads must be greater than 0; changed to %d.", normalizedHeadRoutines)
		}
	}
	cfg.HeadRoutines = normalizedHeadRoutines
	if cfg.PingTimes <= 0 {
		warn("TCP 发包次数必须大于 0，已改为 %d。", "TCP ping count must be greater than 0; changed to %d.", def.PingTimes)
		cfg.PingTimes = def.PingTimes
	} else if cfg.PingTimes < task.MinPingTimes {
		warn("TCP 发包次数必须至少为 %d，已改为 %d。", "TCP ping count must be at least %d; changed to %d.", task.MinPingTimes, task.MinPingTimes)
		cfg.PingTimes = task.MinPingTimes
	}
	if !cfg.SkipFirstLatency {
		cfg.SkipFirstLatency = def.SkipFirstLatency
	}
	if cfg.TCPJitterThresholdMS <= 0 {
		warn("TCP 单次抖动阈值必须大于 0，已改为 %dms。", "TCP single-sample jitter threshold must be greater than 0; changed to %dms.", def.TCPJitterThresholdMS)
		cfg.TCPJitterThresholdMS = def.TCPJitterThresholdMS
	}
	if cfg.DownloadSuccessLimit < 0 {
		warn("下载测速成功 IP 数不能为负数，已改为关闭。", "Download test success IP limit cannot be negative; disabled.")
		cfg.DownloadSuccessLimit = 0
	}
	if cfg.HeadTestCount < 0 {
		cfg.HeadTestCount = 0
	}
	// 0 跟随默认上限；负数表示不限制（CLI 用 -1 表达）。
	if cfg.Stage3Limit < 0 {
		cfg.Stage3Limit = 0
	} else if cfg.Stage3Limit == 0 {
		cfg.Stage3Limit = def.Stage3Limit
	}
	if cfg.Stage1TimeoutMS <= 0 {
		warn("阶段1 TCP 超时必须大于 0，已改为 %dms。", "Stage 1 TCP timeout must be greater than 0; changed to %dms.", def.Stage1TimeoutMS)
		cfg.Stage1TimeoutMS = def.Stage1TimeoutMS
	}
	if cfg.Stage2TimeoutMS <= 0 {
		warn("追踪超时必须大于 0，已改为 %dms。", "Trace timeout must be greater than 0; changed to %dms.", def.Stage2TimeoutMS)
		cfg.Stage2TimeoutMS = def.Stage2TimeoutMS
	}
	if cfg.Stage3Concurrency <= 0 {
		cfg.Stage3Concurrency = def.Stage3Concurrency
	} else if cfg.Stage3Concurrency > options.MaxStage3Routines {
		warn("测速并发线程最大支持 %d，已改为 %d。", "Speed test concurrency threads support at most %d; changed to %d.", options.MaxStage3Routines, options.MaxStage3Routines)
		cfg.Stage3Concurrency = options.MaxStage3Routines
	}
	if cfg.EventThrottleMS <= 0 {
		warn("事件节流必须大于 0，已改为 %dms。", "Event throttle must be greater than 0; changed to %dms.", def.EventThrottleMS)
		cfg.EventThrottleMS = def.EventThrottleMS
	}
	if cfg.DownloadSpeedSampleIntervalMS <= 0 {
		warn("下载速度采样间隔必须大于 0，已改为 %dms。", "Download speed sample interval must be greater than 0; changed to %dms.", def.DownloadSpeedSampleIntervalMS)
		cfg.DownloadSpeedSampleIntervalMS = def.DownloadSpeedSampleIntervalMS
	}
	if cfg.DownloadGetConcurrency <= 0 {
		warn("单 IP GET 分片并发必须大于 0，已改为 %d。", "Per-IP GET chunk concurrency must be greater than 0; changed to %d.", def.DownloadGetConcurrency)
		cfg.DownloadGetConcurrency = def.DownloadGetConcurrency
	} else if cfg.DownloadGetConcurrency > task.MaxDownloadGetConcurrency {
		warn("单 IP GET 分片并发最大支持 %d，已改为 %d。", "Per-IP GET chunk concurrency supports at most %d; changed to %d.", task.MaxDownloadGetConcurrency, task.MaxDownloadGetConcurrency)
		cfg.DownloadGetConcurrency = task.MaxDownloadGetConcurrency
	}
	if cfg.DownloadBufferKB <= 0 {
		warn("下载缓冲必须大于 0，已改为 %d KiB。", "Download buffer must be greater than 0; changed to %d KiB.", def.DownloadBufferKB)
		cfg.DownloadBufferKB = def.DownloadBufferKB
	} else if cfg.DownloadBufferKB < task.MinDownloadBufferKB {
		warn("下载缓冲最小支持 %d KiB，已改为 %d KiB。", "Download buffer minimum is %d KiB; changed to %d KiB.", task.MinDownloadBufferKB, task.MinDownloadBufferKB)
		cfg.DownloadBufferKB = task.MinDownloadBufferKB
	} else if cfg.DownloadBufferKB > task.MaxDownloadBufferKB {
		warn("下载缓冲最大支持 %d KiB，已改为 %d KiB。", "Download buffer maximum is %d KiB; changed to %d KiB.", task.MaxDownloadBufferKB, task.MaxDownloadBufferKB)
		cfg.DownloadBufferKB = task.MaxDownloadBufferKB
	}
	normalizedDownloadProtocol, protocolWarnings := ResolveDownloadHTTPProtocolForPlatform(cfg.DownloadHTTPProtocol, runtime.GOOS, runtime.GOARCH)
	warnings = append(warnings, protocolWarnings...)
	cfg.DownloadHTTPProtocol = normalizedDownloadProtocol
	cfg.DownloadSpeedMetric = utils.NormalizeDownloadSpeedMetric(cfg.DownloadSpeedMetric)
	if cfg.DownloadTimeSeconds <= 0 {
		warn("单 IP 下载测速时间必须大于 0，已改为 %d 秒。", "Per-IP download test duration must be greater than 0; changed to %ds.", def.DownloadTimeSeconds)
		cfg.DownloadTimeSeconds = def.DownloadTimeSeconds
	}
	if cfg.DownloadWarmupSeconds < 0 {
		warn("下载预热时间不能为负数，已改为 %d 秒。", "Download warmup duration cannot be negative; changed to %ds.", def.DownloadWarmupSeconds)
		cfg.DownloadWarmupSeconds = def.DownloadWarmupSeconds
	}
	if cfg.TCPPort <= 0 || cfg.TCPPort > 65535 {
		warn("测速端口必须在 1-65535 之间，已改为 %d。", "Test port must be between 1 and 65535; changed to %d.", def.TCPPort)
		cfg.TCPPort = def.TCPPort
	}
	rawPortPolicy := strings.TrimSpace(cfg.PortPolicy)
	switch strings.ToLower(rawPortPolicy) {
	case "":
		cfg.PortPolicy = def.PortPolicy
	case PortPolicySourceOverrideGlobal:
		cfg.PortPolicy = PortPolicySourceOverrideGlobal
	case PortPolicyFixedGlobal:
		cfg.PortPolicy = PortPolicyFixedGlobal
	default:
		normalizedPortPolicy := NormalizePortPolicy(rawPortPolicy)
		if normalizedPortPolicy == PortPolicyFixedGlobal || normalizedPortPolicy == PortPolicySourceOverrideGlobal {
			cfg.PortPolicy = normalizedPortPolicy
			if normalizedPortPolicy != rawPortPolicy {
				warn("端口策略 %q 已规范化为 %s。", "Port policy %q normalized to %s.", rawPortPolicy, normalizedPortPolicy)
			}
		} else {
			warn("未知端口策略 %q，已改为 %s。", "Unknown port policy %q; changed to %s.", cfg.PortPolicy, def.PortPolicy)
			cfg.PortPolicy = def.PortPolicy
		}
	}
	if strings.TrimSpace(cfg.URL) == "" {
		warn("文件测速URL不能为空，已改为 %s。", "File speed test URL cannot be empty; changed to %s.", def.URL)
		cfg.URL = def.URL
	}
	cfg.URL = NormalizeProbeURLInput(cfg.URL)
	if isLegacyDefaultFileTestURL(cfg.URL) {
		cfg.URL = def.URL
	}
	normalizedDownloadURLs, invalidDownloadURLs := normalizeFileTestURLList(cfg.URL, cfg.DownloadURLs)
	for _, badURL := range invalidDownloadURLs {
		warn("备用文件测速URL %q 无效，已忽略。", "Fallback file speed test URL %q is invalid; ignored.", badURL)
	}
	cfg.DownloadURLs = normalizedDownloadURLs
	cfg.TraceURL = NormalizeProbeURLInput(cfg.TraceURL)
	switch phase := strings.ToLower(strings.TrimSpace(cfg.SourceColoFilterPhase)); phase {
	case "", SourceColoFilterPhasePrecheck, "cloudflare-colos", "cloudflare_colos", "colo", "dictionary":
		cfg.SourceColoFilterPhase = SourceColoFilterPhasePrecheck
	case SourceColoFilterPhaseStage2, "stage-2", "second_stage", "second-stage":
		cfg.SourceColoFilterPhase = SourceColoFilterPhaseStage2
	default:
		warn("未知输入源 COLO 筛选阶段 %q，已改为 %s。", "Unknown source COLO filter phase %q; changed to %s.", cfg.SourceColoFilterPhase, SourceColoFilterPhasePrecheck)
		cfg.SourceColoFilterPhase = SourceColoFilterPhasePrecheck
	}
	if cfg.SourcePoolLimit <= 0 {
		cfg.SourcePoolLimit = def.SourcePoolLimit
	} else if cfg.SourcePoolLimit > MaxSourcePoolLimit {
		warn("输入源候选池上限最大支持 %d，已改为 %d。", "Source candidate pool limit supports at most %d; changed to %d.", MaxSourcePoolLimit, MaxSourcePoolLimit)
		cfg.SourcePoolLimit = MaxSourcePoolLimit
	}
	// DoH 地址留空即默认阿里公共 DoH；非 https 或缺少主机名同样回退默认值，
	// 既避免明文 DNS 降级，也不让一个拼写错误让所有输入源解析失败。
	if endpoint := strings.TrimSpace(cfg.DoHURL); endpoint == "" {
		cfg.DoHURL = def.DoHURL
	} else if parsed, err := url.Parse(endpoint); err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		warn("DoH 地址 %q 无效，必须是 https:// 开头的完整 URL；已改用 %s。", "Invalid DoH URL %q: must be a full URL starting with https://; changed to %s.", cfg.DoHURL, def.DoHURL)
		cfg.DoHURL = def.DoHURL
	} else {
		cfg.DoHURL = parsed.String()
	}
	// 手填的 ECH 配置必须是 base64 的 ECHConfigList；解析失败时清空，回退到
	// DoH 的 HTTPS RR 自动获取，避免一个拼写错误让来源请求静默失去 ECH。
	if list := strings.TrimSpace(cfg.ECHConfigList); list == "" {
		cfg.ECHConfigList = ""
	} else if decoded, err := base64.StdEncoding.DecodeString(list); err != nil || len(decoded) == 0 {
		warn("ECH 配置不是有效的 base64 ECHConfigList；已改为从 DoH 的 HTTPS RR 自动获取。", "ECH config is not a valid base64 ECHConfigList; falling back to automatic lookup via DoH HTTPS RR.")
		cfg.ECHConfigList = ""
	} else {
		cfg.ECHConfigList = list
	}
	// ECH 域名决定自动获取走哪个 HTTPS RR；只接受裸域名，非法值回退默认值。
	if domain := NormalizeECHDomain(cfg.ECHDomain); domain == "" {
		if strings.TrimSpace(cfg.ECHDomain) != "" {
			warn("ECH 域名 %q 无效，必须是裸域名（不带协议和路径）；已改用 %s。", "Invalid ECH domain %q: must be a bare domain (no scheme or path); changed to %s.", cfg.ECHDomain, def.ECHDomain)
		}
		cfg.ECHDomain = def.ECHDomain
	} else {
		cfg.ECHDomain = domain
	}
	switch mode := strings.ToLower(strings.TrimSpace(cfg.TraceColoMode)); mode {
	case "", task.TraceColoModeStandard:
		cfg.TraceColoMode = task.TraceColoModeStandard
	case task.TraceColoModeTraceURL, "trace-url", "traceurl":
		cfg.TraceColoMode = task.TraceColoModeTraceURL
	default:
		warn("未知第二阶段 COLO 获取模式 %q，已改为 %s。", "Unknown stage 2 COLO lookup mode %q; changed to %s.", cfg.TraceColoMode, task.TraceColoModeStandard)
		cfg.TraceColoMode = task.TraceColoModeStandard
	}
	if cfg.TraceURL == "" {
		if derived, ok := DeriveTraceURL(cfg.URL); ok {
			cfg.TraceURL = derived
		} else if derived, ok := DeriveTraceURL(def.URL); ok {
			warn("追踪 URL 无法从文件测速URL派生，已改为 %s。", "Unable to derive trace URL from file speed test URL; changed to %s.", derived)
			cfg.TraceURL = derived
		}
	} else if !IsValidProbeURL(cfg.TraceURL) {
		if derived, ok := DeriveTraceURL(cfg.URL); ok {
			warn("追踪 URL 无效，已改为 %s。", "Invalid trace URL; changed to %s.", derived)
			cfg.TraceURL = derived
		}
	}
	if (!cfg.DisableDownload || cfg.Strategy == "full") && IsTraceProbeURL(cfg.URL) {
		warn("文件测速URL当前指向 /cdn-cgi/trace；完整模式建议填写真实文件 URL，追踪 URL 会单独用于追踪阶段。", "File speed test URL currently points to /cdn-cgi/trace; full mode recommends a real file URL, as trace URL is handled separately in the trace stage.")
	}
	if warning := CleartextDownloadURLWarning(runtime.GOOS, cfg.URL); warning != "" {
		warnings = append(warnings, warning)
	}
	if cfg.DownloadURLRotationOn429 {
		for _, candidateURL := range cfg.DownloadURLs {
			if warning := CleartextDownloadURLWarning(runtime.GOOS, candidateURL); warning != "" {
				warnings = append(warnings, warning)
			}
		}
	}
	if strings.TrimSpace(cfg.UserAgent) == "" {
		warn("User-Agent 不能为空，已改为默认值。", "User-Agent cannot be empty; reset to default.")
		cfg.UserAgent = def.UserAgent
	}
	if normalizedHeaders, headerWarnings := httpcfg.NormalizeRequestHeaders(cfg.RequestHeaders); len(headerWarnings) > 0 || normalizedHeaders != cfg.RequestHeaders {
		warnings = append(warnings, headerWarnings...)
		cfg.RequestHeaders = normalizedHeaders
	}
	// 追踪有效状态码固定 200：只有正常响应才代表一次有效追踪，0（不限）或 204
	// 会把拦截页、限流页也当成成功，因此不再随配置变化。
	if cfg.TraceStatusCode != task.DefaultTraceStatusCode {
		warn("追踪有效状态码固定为 %d，已忽略 %d。", "Trace valid status code is fixed at %d; ignored %d.", task.DefaultTraceStatusCode, cfg.TraceStatusCode)
		cfg.TraceStatusCode = task.DefaultTraceStatusCode
	}
	cfg.TraceCFColoMode = task.NormalizeColoFilterMode(cfg.TraceCFColoMode)
	if cfg.MaxDelayMS <= 0 {
		warn("TCP 延迟上限必须大于 0，已改为 %dms。", "Max TCP latency must be greater than 0; changed to %dms.", def.MaxDelayMS)
		cfg.MaxDelayMS = def.MaxDelayMS
	}
	if cfg.MinDelayMS < 0 {
		warn("TCP 延迟下限不能为负数，已改为 %d。", "Min TCP latency cannot be negative; changed to %d.", def.MinDelayMS)
		cfg.MinDelayMS = def.MinDelayMS
	}
	if cfg.MaxLossRate < 0 {
		warn("TCP 丢包率上限不能为负数，已改为 %.2f。", "Max TCP packet loss rate cannot be negative; changed to %.2f.", def.MaxLossRate)
		cfg.MaxLossRate = def.MaxLossRate
	} else if cfg.MaxLossRate > float64(utils.MaxAllowedLossRate) {
		warn("TCP 丢包率上限最大支持 %.0f%%，已改为 %.2f。", "Max TCP packet loss rate supports at most %.0f%%; changed to %.2f.", float64(utils.MaxAllowedLossRate)*100, float64(utils.MaxAllowedLossRate))
		cfg.MaxLossRate = float64(utils.MaxAllowedLossRate)
	}
	if cfg.MinSpeedMB < 0 {
		warn("最低下载速度不能为负数，已改为 %.2f MB/s。", "Minimum download speed cannot be negative; changed to %.2f MB/s.", def.MinSpeedMB)
		cfg.MinSpeedMB = def.MinSpeedMB
	}
	if cfg.PrintNum < 0 {
		cfg.PrintNum = 0
	}
	if cfg.RetryMaxAttempts < 0 {
		warn("重试最大次数不能为负数，已改为 %d。", "Max retry attempts cannot be negative; changed to %d.", def.RetryMaxAttempts)
		cfg.RetryMaxAttempts = def.RetryMaxAttempts
	}
	if cfg.RetryBackoffMS < 0 {
		warn("重试退避不能为负数，已改为 %dms。", "Retry backoff cannot be negative; changed to %dms.", def.RetryBackoffMS)
		cfg.RetryBackoffMS = def.RetryBackoffMS
	}
	if cfg.CooldownFailures < 0 {
		warn("连续失败冷却阈值不能为负数，已改为 %d。", "Consecutive failure cooldown threshold cannot be negative; changed to %d.", def.CooldownFailures)
		cfg.CooldownFailures = def.CooldownFailures
	}
	if cfg.CooldownMS < 0 {
		warn("冷却时长不能为负数，已改为 %dms。", "Cooldown duration cannot be negative; changed to %dms.", def.CooldownMS)
		cfg.CooldownMS = def.CooldownMS
	}
	if strings.TrimSpace(cfg.IPFile) == "" {
		warn("IP 文件路径不能为空，已改为 %s。", "IP file path cannot be empty; changed to %s.", def.IPFile)
		cfg.IPFile = def.IPFile
	}
	if cfg.WriteOutput && strings.TrimSpace(cfg.OutputFile) == "" {
		warn("导出文件路径不能为空，已改为 %s。", "Export file path cannot be empty; changed to %s.", def.OutputFile)
		cfg.OutputFile = def.OutputFile
	}
	cfg.UserAgent = strings.TrimSpace(cfg.UserAgent)
	cfg.HostHeader = strings.TrimSpace(cfg.HostHeader)
	cfg.SNI = strings.TrimSpace(cfg.SNI)
	cfg.DownloadHostHeader = strings.TrimSpace(cfg.DownloadHostHeader)
	cfg.DownloadSNI = strings.TrimSpace(cfg.DownloadSNI)
	cfg.RequestHeaders = strings.TrimSpace(cfg.RequestHeaders)
	cfg.TraceCFColo = strings.TrimSpace(cfg.TraceCFColo)
	cfg.IPFile = strings.TrimSpace(cfg.IPFile)
	cfg.OutputFile = strings.TrimSpace(cfg.OutputFile)
	rawCSVEncoding := strings.TrimSpace(cfg.CSVEncoding)
	cfg.CSVEncoding = utils.NormalizeCSVEncoding(rawCSVEncoding)
	if rawCSVEncoding != "" && !utils.IsKnownCSVEncoding(rawCSVEncoding) {
		warn("未知 CSV 编码 %q，已改为 %s。", "Unknown CSV encoding %q; changed to %s.", rawCSVEncoding, utils.CSVEncodingUTF8)
	}
	rawCSVPortPolicy := strings.TrimSpace(cfg.CSVPortPolicy)
	cfg.CSVPortPolicy = utils.NormalizeCSVPortPolicy(rawCSVPortPolicy)
	if rawCSVPortPolicy != "" && !utils.IsKnownCSVPortPolicy(rawCSVPortPolicy) {
		warn("未知导出端口策略 %q，已改为 %s。", "Unknown export port policy %q; changed to %s.", rawCSVPortPolicy, utils.CSVPortPolicySeparateColumn)
	}
	cfg.DebugCaptureAddress = strings.TrimSpace(cfg.DebugCaptureAddress)
	if cfg.DebugCaptureAddress == "" {
		cfg.DebugCaptureEnabled = false
	}
	cfg.DebugLogMode = strings.ToLower(strings.TrimSpace(cfg.DebugLogMode))
	switch cfg.DebugLogMode {
	case "", utils.DebugLogModeStructured:
		cfg.DebugLogMode = utils.DebugLogModeStructured
	case utils.DebugLogModeFreeform:
		cfg.DebugLogMode = utils.DebugLogModeFreeform
	default:
		warn("未知调试日志模式 %q，已改为 %s。", "Unknown debug log mode %q; changed to %s.", cfg.DebugLogMode, utils.DebugLogModeStructured)
		cfg.DebugLogMode = utils.DebugLogModeStructured
	}
	cfg.DebugLogFormat = strings.TrimSpace(cfg.DebugLogFormat)
	if cfg.DebugLogMode == utils.DebugLogModeFreeform && cfg.DebugLogFormat == "" {
		cfg.DebugLogFormat = utils.DefaultDebugLogFormat
	}
	cfg.DebugLogVerbosity = strings.ToLower(strings.TrimSpace(cfg.DebugLogVerbosity))
	switch cfg.DebugLogVerbosity {
	case "", utils.DebugLogVerbosityDetailed:
		cfg.DebugLogVerbosity = utils.DebugLogVerbosityDetailed
	case utils.DebugLogVerbositySimple:
		cfg.DebugLogVerbosity = utils.DebugLogVerbositySimple
	default:
		warn("未知调试日志粒度 %q，已改为 %s。", "Unknown debug log verbosity %q; changed to %s.", cfg.DebugLogVerbosity, utils.DebugLogVerbosityDetailed)
		cfg.DebugLogVerbosity = utils.DebugLogVerbosityDetailed
	}
	return cfg, DedupeStrings(warnings)
}

func normalizeProbeConfigOptions(options ProbeConfigNormalizeOptions) ProbeConfigNormalizeOptions {
	if options.MaxTCPRoutines <= 0 {
		options.MaxTCPRoutines = DefaultMaxProbeTCPRoutines
	}
	if options.MaxStage3Routines <= 0 {
		options.MaxStage3Routines = DefaultMaxProbeStage3Routines
	}
	return options
}
