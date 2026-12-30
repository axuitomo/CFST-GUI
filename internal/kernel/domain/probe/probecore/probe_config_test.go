package probecore

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

func TestNormalizeProbeConfigReturnsDefaultForEmptyConfig(t *testing.T) {
	normalized, warnings := NormalizeProbeConfig(ProbeConfig{}, ProbeConfigNormalizeOptions{})
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
	if normalized.URL != DefaultFileTestURL {
		t.Fatalf("URL = %q, want %q", normalized.URL, DefaultFileTestURL)
	}
	wantDefaults := []string{DefaultFileTestURL, DefaultBackupFileTestURL, DefaultSecondaryBackupFileTestURL}
	if !slices.Equal(DefaultFileTestURLs(), wantDefaults) {
		t.Fatalf("DefaultFileTestURLs() = %#v, want %#v", DefaultFileTestURLs(), wantDefaults)
	}
	if !slices.Equal(normalized.DownloadURLs, wantDefaults) {
		t.Fatalf("DownloadURLs = %#v, want %#v", normalized.DownloadURLs, wantDefaults)
	}
	if !normalized.DownloadURLRotationOn429 {
		t.Fatal("DownloadURLRotationOn429 = false, want true by default")
	}
	if normalized.TraceURL != "https://speed.cloudflare.com/cdn-cgi/trace" {
		t.Fatalf("TraceURL = %q, want derived default trace URL", normalized.TraceURL)
	}
	if normalized.Routines != DefaultProbeConfig().Routines {
		t.Fatalf("Routines = %d, want default", normalized.Routines)
	}
	if normalized.TraceStatusCode != task.DefaultTraceStatusCode {
		t.Fatalf("TraceStatusCode = %d, want %d", normalized.TraceStatusCode, task.DefaultTraceStatusCode)
	}
	if normalized.VerifyTLSCertificate {
		t.Fatal("VerifyTLSCertificate = true, want verification off by default")
	}
	if normalized.PortPolicy != PortPolicyFixedGlobal {
		t.Fatalf("PortPolicy = %q, want %q", normalized.PortPolicy, PortPolicyFixedGlobal)
	}
}

func TestNormalizeProbeConfigStrategyAliasesAndUnknownWarning(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{name: "fast alias", in: "latency", want: "fast"},
		{name: "full alias", in: "speed", want: "full"},
		{name: "exhaustive alias", in: "exhaustive", want: "full"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultProbeConfig()
			cfg.Strategy = tc.in
			normalized, warnings := NormalizeProbeConfig(cfg, ProbeConfigNormalizeOptions{})
			if normalized.Strategy != tc.want {
				t.Fatalf("Strategy = %q, want %q", normalized.Strategy, tc.want)
			}
			if len(warnings) != 0 {
				t.Fatalf("warnings = %#v, want none", warnings)
			}
		})
	}

	cfg := DefaultProbeConfig()
	cfg.Strategy = "mystery"
	normalized, warnings := NormalizeProbeConfig(cfg, ProbeConfigNormalizeOptions{})
	if normalized.Strategy != "full" {
		t.Fatalf("Strategy = %q, want full", normalized.Strategy)
	}
	if !probeConfigWarningsContain(warnings, "未知探测策略") {
		t.Fatalf("warnings = %#v, missing unknown strategy warning", warnings)
	}
}

func TestNormalizeProbeConfigClampsStage3Concurrency(t *testing.T) {
	cfg := DefaultProbeConfig()
	cfg.Stage3Concurrency = 99

	normalized, warnings := NormalizeProbeConfig(cfg, ProbeConfigNormalizeOptions{MaxStage3Routines: 9})
	if normalized.Stage3Concurrency != 9 {
		t.Fatalf("Stage3Concurrency = %d, want the max 9", normalized.Stage3Concurrency)
	}
	if !slices.Contains(warnings, "测速并发线程最大支持 9，已改为 9。") {
		t.Fatalf("warnings = %#v, want the stage3 clamp warning", warnings)
	}

	cfg.Stage3Concurrency = 0
	normalized, _ = NormalizeProbeConfig(cfg, ProbeConfigNormalizeOptions{MaxStage3Routines: 9})
	if normalized.Stage3Concurrency != DefaultProbeConfig().Stage3Concurrency {
		t.Fatalf("Stage3Concurrency = %d, want the default for an unset value", normalized.Stage3Concurrency)
	}
}

func TestNormalizeProbeConfigConstraintsAndWarnings(t *testing.T) {
	cfg := DefaultProbeConfig()
	cfg.Routines = 5000
	cfg.HeadRoutines = task.MaxTraceRoutines + 1
	cfg.PingTimes = 1
	cfg.Stage3Limit = 0
	cfg.Stage1TimeoutMS = 0
	cfg.Stage2TimeoutMS = 0
	cfg.Stage3Concurrency = 7
	cfg.EventThrottleMS = 0
	cfg.DownloadSpeedSampleIntervalMS = 0
	cfg.DownloadGetConcurrency = 99
	cfg.DownloadBufferKB = 1
	cfg.DownloadHTTPProtocol = "bad"
	cfg.DownloadTimeSeconds = 0
	cfg.DownloadWarmupSeconds = -1
	cfg.TCPPort = 70000
	cfg.URL = " "
	cfg.TraceURL = " "
	cfg.UserAgent = " "
	cfg.TraceStatusCode = 99
	cfg.MaxDelayMS = 0
	cfg.MinDelayMS = -1
	cfg.MaxLossRate = 2
	cfg.MinSpeedMB = -1
	cfg.FallbackMinSpeedMB = 99
	cfg.PrintNum = -1
	cfg.IPFile = " "
	cfg.OutputFile = " "
	cfg.CSVEncoding = "bad"
	cfg.DebugLogMode = "bad"
	cfg.DebugLogVerbosity = "bad"

	normalized, warnings := NormalizeProbeConfig(cfg, ProbeConfigNormalizeOptions{
		MaxTCPRoutines:    300,
		MaxStage3Routines: 9,
	})
	if normalized.Routines != 300 {
		t.Fatalf("Routines = %d, want custom max 300", normalized.Routines)
	}
	if normalized.HeadRoutines != task.MaxTraceRoutines {
		t.Fatalf("HeadRoutines = %d, want %d", normalized.HeadRoutines, task.MaxTraceRoutines)
	}
	if normalized.PingTimes != task.MinPingTimes {
		t.Fatalf("PingTimes = %d, want %d", normalized.PingTimes, task.MinPingTimes)
	}
	if normalized.Stage3Concurrency != 7 {
		t.Fatalf("Stage3Concurrency = %d, want the configured 7", normalized.Stage3Concurrency)
	}
	if normalized.DownloadGetConcurrency != task.MaxDownloadGetConcurrency {
		t.Fatalf("DownloadGetConcurrency = %d, want %d", normalized.DownloadGetConcurrency, task.MaxDownloadGetConcurrency)
	}
	if normalized.DownloadBufferKB != task.MinDownloadBufferKB {
		t.Fatalf("DownloadBufferKB = %d, want %d", normalized.DownloadBufferKB, task.MinDownloadBufferKB)
	}
	if normalized.DownloadHTTPProtocol != string(httpclient.ProtocolAuto) {
		t.Fatalf("DownloadHTTPProtocol = %q, want auto", normalized.DownloadHTTPProtocol)
	}
	if normalized.DownloadTimeSeconds != 4 {
		t.Fatalf("DownloadTimeSeconds = %d, want 4", normalized.DownloadTimeSeconds)
	}
	if normalized.DownloadWarmupSeconds != 1 {
		t.Fatalf("DownloadWarmupSeconds = %d, want 1", normalized.DownloadWarmupSeconds)
	}
	if normalized.TCPPort != 443 {
		t.Fatalf("TCPPort = %d, want 443", normalized.TCPPort)
	}
	if normalized.TraceURL != "https://speed.cloudflare.com/cdn-cgi/trace" {
		t.Fatalf("TraceURL = %q, want derived default trace URL", normalized.TraceURL)
	}
	if normalized.TraceStatusCode != task.DefaultTraceStatusCode {
		t.Fatalf("TraceStatusCode = %d, want %d", normalized.TraceStatusCode, task.DefaultTraceStatusCode)
	}
	if normalized.MaxLossRate != float64(utils.MaxAllowedLossRate) {
		t.Fatalf("MaxLossRate = %.2f, want %.2f", normalized.MaxLossRate, utils.MaxAllowedLossRate)
	}
	if normalized.FallbackMinSpeedMB != normalized.MinSpeedMB {
		t.Fatalf("FallbackMinSpeedMB = %.2f, want clamped to MinSpeedMB %.2f", normalized.FallbackMinSpeedMB, normalized.MinSpeedMB)
	}
	if normalized.CSVEncoding != utils.CSVEncodingUTF8 {
		t.Fatalf("CSVEncoding = %q, want %q", normalized.CSVEncoding, utils.CSVEncodingUTF8)
	}
	if normalized.DebugLogMode != utils.DebugLogModeStructured {
		t.Fatalf("DebugLogMode = %q, want structured", normalized.DebugLogMode)
	}
	if normalized.DebugLogVerbosity != utils.DebugLogVerbosityDetailed {
		t.Fatalf("DebugLogVerbosity = %q, want detailed", normalized.DebugLogVerbosity)
	}
	for _, want := range []string{
		"TCP并发线程最大支持 300",
		"追踪并发线程最大支持",
		"TCP 发包次数必须至少为 2",
		"下载速度采样间隔必须大于 0",
		"GET 分片并发最大支持",
		"下载缓冲最小支持",
		"未知下载 HTTP 协议",
		"单 IP 下载测速时间必须大于 0",
		"下载预热时间不能为负数",
		"测速端口必须在 1-65535",
		"文件测速URL不能为空",
		"追踪有效状态码固定为",
		"TCP 丢包率上限最大支持 100%",
		"第二速度阈值不能高于第一速度下限",
		"未知 CSV 编码",
		"未知调试日志模式",
		"未知调试日志粒度",
	} {
		if !probeConfigWarningsContain(warnings, want) {
			t.Fatalf("warnings = %#v, missing %q", warnings, want)
		}
	}
}

func TestNormalizeProbeConfigURLsHeadersAndModes(t *testing.T) {
	cfg := DefaultProbeConfig()
	cfg.Strategy = "full"
	cfg.DisableDownload = false
	cfg.URL = `https:\/\/download.example.net\/cdn-cgi\/trace`
	cfg.TraceURL = "://bad"
	cfg.DownloadHostHeader = "  download.example.net  "
	cfg.DownloadSNI = "  download-tls.example.net  "
	cfg.SourceColoFilterPhase = "second-stage"
	cfg.TraceColoMode = "trace-url"
	cfg.RequestHeaders = strings.Join([]string{
		"X-Test: one",
		"bad-header",
	}, "\n")
	cfg.TraceCFColoMode = "deny"
	cfg.DebugLogMode = utils.DebugLogModeFreeform
	cfg.DebugLogFormat = ""
	cfg.DebugLogVerbosity = utils.DebugLogVerbositySimple

	normalized, warnings := NormalizeProbeConfig(cfg, ProbeConfigNormalizeOptions{})
	if normalized.URL != "https://download.example.net/cdn-cgi/trace" {
		t.Fatalf("URL = %q, want unescaped trace URL", normalized.URL)
	}
	if normalized.TraceURL != "https://download.example.net/cdn-cgi/trace" {
		t.Fatalf("TraceURL = %q, want derived trace URL", normalized.TraceURL)
	}
	if normalized.SourceColoFilterPhase != SourceColoFilterPhaseStage2 {
		t.Fatalf("SourceColoFilterPhase = %q, want stage2", normalized.SourceColoFilterPhase)
	}
	if normalized.TraceColoMode != task.TraceColoModeTraceURL {
		t.Fatalf("TraceColoMode = %q, want trace_url", normalized.TraceColoMode)
	}
	if normalized.DownloadHostHeader != "download.example.net" || normalized.DownloadSNI != "download-tls.example.net" {
		t.Fatalf("download request identity = %q/%q", normalized.DownloadHostHeader, normalized.DownloadSNI)
	}
	if normalized.TraceCFColoMode != task.ColoFilterModeDeny {
		t.Fatalf("TraceCFColoMode = %q, want deny", normalized.TraceCFColoMode)
	}
	if normalized.DebugLogFormat != utils.DefaultDebugLogFormat {
		t.Fatalf("DebugLogFormat = %q, want default freeform format", normalized.DebugLogFormat)
	}
	for _, want := range []string{
		"追踪 URL 无效",
		"文件测速URL当前指向 /cdn-cgi/trace",
		"格式无效，已忽略",
	} {
		if !probeConfigWarningsContain(warnings, want) {
			t.Fatalf("warnings = %#v, missing %q", warnings, want)
		}
	}
}

func TestPlatformDownloadAutoFallback(t *testing.T) {
	tests := []struct {
		goarch string
		goos   string
		want   httpclient.Protocol
	}{
		{goos: "linux", goarch: "arm", want: httpclient.ProtocolTCP},
		{goos: "linux", goarch: "arm64", want: httpclient.ProtocolTCP},
		{goos: "linux", goarch: "amd64", want: ""},
		{goos: "android", goarch: "arm64", want: httpclient.ProtocolTCP},
		{goos: "android", goarch: "arm", want: httpclient.ProtocolTCP},
		{goos: "windows", goarch: "amd64", want: ""},
	}

	for _, tt := range tests {
		if got := platformDownloadAutoFallback(tt.goos, tt.goarch); got != tt.want {
			t.Fatalf("platformDownloadAutoFallback(%q, %q) = %q, want %q", tt.goos, tt.goarch, got, tt.want)
		}
	}
}

func TestResolveDownloadHTTPProtocolForPlatform(t *testing.T) {
	protocol, warnings := ResolveDownloadHTTPProtocolForPlatform("auto", "android", "arm64")
	if protocol != string(httpclient.ProtocolTCP) {
		t.Fatalf("android auto protocol = %q, want tcp", protocol)
	}
	if !probeConfigWarningsContain(warnings, "当前平台 android/arm64 默认将下载 HTTP 协议 auto 调整为 tcp") {
		t.Fatalf("warnings = %#v, missing android auto fallback", warnings)
	}

	protocol, warnings = ResolveDownloadHTTPProtocolForPlatform("h3", "android", "arm64")
	if protocol != string(httpclient.ProtocolH3) {
		t.Fatalf("explicit h3 protocol = %q, want h3", protocol)
	}
	if len(warnings) != 0 {
		t.Fatalf("explicit h3 warnings = %#v, want none", warnings)
	}

	protocol, warnings = ResolveDownloadHTTPProtocolForPlatform("mystery", "windows", "amd64")
	if protocol != string(httpclient.ProtocolAuto) {
		t.Fatalf("unknown protocol = %q, want auto", protocol)
	}
	if !probeConfigWarningsContain(warnings, "未知下载 HTTP 协议") {
		t.Fatalf("warnings = %#v, missing unknown protocol warning", warnings)
	}
}

func TestCleartextDownloadURLWarning(t *testing.T) {
	if got := CleartextDownloadURLWarning("android", "http://speed.example.test/500m"); !strings.Contains(got, "https://") {
		t.Fatalf("android cleartext warning = %q, want https:// advisory", got)
	}
	if got := CleartextDownloadURLWarning("android", "https://speed.example.test/500m"); got != "" {
		t.Fatalf("https warning = %q, want empty", got)
	}
	if got := CleartextDownloadURLWarning("windows", "http://speed.example.test/500m"); got != "" {
		t.Fatalf("desktop warning = %q, want empty", got)
	}
}

func TestProbeURLHelpers(t *testing.T) {
	normalized := NormalizeProbeURLInput(`https:\/\/download.example.net\/__down?bytes=1`)
	if normalized != "https://download.example.net/__down?bytes=1" {
		t.Fatalf("NormalizeProbeURLInput = %q", normalized)
	}
	traceURL, ok := DeriveTraceURL(normalized)
	if !ok || traceURL != "https://download.example.net/cdn-cgi/trace" {
		t.Fatalf("DeriveTraceURL = %q, %v", traceURL, ok)
	}
	if !IsValidProbeURL(traceURL) {
		t.Fatalf("IsValidProbeURL(%q) = false", traceURL)
	}
	if !IsTraceProbeURL(traceURL) {
		t.Fatalf("IsTraceProbeURL(%q) = false", traceURL)
	}
	if _, ok := DeriveTraceURL("://bad"); ok {
		t.Fatal("DeriveTraceURL accepted invalid URL")
	}
}

func probeConfigWarningsContain(warnings []string, needle string) bool {
	for _, warning := range warnings {
		if strings.Contains(warning, needle) {
			return true
		}
	}
	return false
}

func TestNormalizeProbeConfigValidatesECHConfigList(t *testing.T) {
	invalid := DefaultProbeConfig()
	invalid.ECHConfigList = "definitely not base64"
	normalized, warnings := NormalizeProbeConfig(invalid, ProbeConfigNormalizeOptions{})
	if normalized.ECHConfigList != "" {
		t.Fatalf("ECHConfigList = %q, want cleared for invalid base64", normalized.ECHConfigList)
	}
	if !probeConfigWarningsContain(warnings, "ECH 配置") {
		t.Fatalf("warnings = %#v, want an ECH warning", warnings)
	}

	valid := DefaultProbeConfig()
	valid.ECHConfigList = base64.StdEncoding.EncodeToString([]byte{0xfe, 0x0d, 0x00, 0x04})
	normalized, warnings = NormalizeProbeConfig(valid, ProbeConfigNormalizeOptions{})
	if normalized.ECHConfigList != valid.ECHConfigList {
		t.Fatalf("ECHConfigList = %q, want %q", normalized.ECHConfigList, valid.ECHConfigList)
	}
	if !normalized.ECH {
		t.Fatal("ECH = false, want the default enabled")
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", warnings)
	}
}

func TestNormalizeProbeConfigFollowsNewDefaultForLegacyTestURLs(t *testing.T) {
	for _, legacy := range []string{
		"https://speedtest.xyz9923.dpdns.org/500m",
		"https://speed.cloudflare.com/__down?bytes=25000000",
	} {
		normalized, _ := NormalizeProbeConfig(ProbeConfig{URL: legacy}, ProbeConfigNormalizeOptions{})
		if normalized.URL != DefaultFileTestURL {
			t.Fatalf("URL = %q, want %q for legacy %q", normalized.URL, DefaultFileTestURL, legacy)
		}
		if normalized.TraceURL != "https://speed.cloudflare.com/cdn-cgi/trace" {
			t.Fatalf("TraceURL = %q, want the official trace URL for legacy %q", normalized.TraceURL, legacy)
		}
	}

	custom := "https://download.example.com/500m"
	normalized, _ := NormalizeProbeConfig(ProbeConfig{URL: custom}, ProbeConfigNormalizeOptions{})
	if normalized.URL != custom {
		t.Fatalf("URL = %q, want the custom URL kept", normalized.URL)
	}
}

func TestDefaultProbeConfigDownloadConcurrencyAndStage2Timeout(t *testing.T) {
	def := DefaultProbeConfig()
	if def.DownloadGetConcurrency != 1 {
		t.Fatalf("DefaultProbeConfig().DownloadGetConcurrency = %d, want 1", def.DownloadGetConcurrency)
	}
	if def.Stage2TimeoutMS != 1200 {
		t.Fatalf("DefaultProbeConfig().Stage2TimeoutMS = %d, want 1200", def.Stage2TimeoutMS)
	}

	invalid := DefaultProbeConfig()
	invalid.DownloadGetConcurrency = 0
	invalid.Stage2TimeoutMS = 0
	normalized, _ := NormalizeProbeConfig(invalid, ProbeConfigNormalizeOptions{})
	if normalized.DownloadGetConcurrency != 1 {
		t.Fatalf("invalid DownloadGetConcurrency fallback = %d, want 1", normalized.DownloadGetConcurrency)
	}
	if normalized.Stage2TimeoutMS != 1200 {
		t.Fatalf("invalid Stage2TimeoutMS fallback = %d, want 1200", normalized.Stage2TimeoutMS)
	}

	custom := DefaultProbeConfig()
	custom.DownloadGetConcurrency = 2
	normalizedCustom, _ := NormalizeProbeConfig(custom, ProbeConfigNormalizeOptions{})
	if normalizedCustom.DownloadGetConcurrency != 2 {
		t.Fatalf("custom DownloadGetConcurrency = %d, want 2", normalizedCustom.DownloadGetConcurrency)
	}
}

func TestNormalizeProbeConfigDownloadURLsAndRotation(t *testing.T) {
	cfg := DefaultProbeConfig()
	cfg.URL = "https://st.net24.de5.net/512m"
	cfg.DownloadURLs = []string{
		"https://speed.cloudflare.com/__down?bytes=99999999",
		"https://st.net24.de5.net/512m",
		"https://speed.cloudflare.com/__down?bytes=99999999",
		"://invalid",
		"https://extra.example.com/100m",
	}
	cfg.DownloadURLRotationOn429 = false

	normalized, warnings := NormalizeProbeConfig(cfg, ProbeConfigNormalizeOptions{})
	wantURLs := []string{
		"https://st.net24.de5.net/512m",
		"https://speed.cloudflare.com/__down?bytes=99999999",
		"https://extra.example.com/100m",
	}
	if !slices.Equal(normalized.DownloadURLs, wantURLs) {
		t.Fatalf("DownloadURLs = %#v, want %#v", normalized.DownloadURLs, wantURLs)
	}
	if normalized.URL != "https://st.net24.de5.net/512m" {
		t.Fatalf("URL = %q, want active URL kept", normalized.URL)
	}
	if normalized.DownloadURLRotationOn429 {
		t.Fatal("DownloadURLRotationOn429 = true, want false when disabled")
	}
	if !probeConfigWarningsContain(warnings, "备用文件测速URL") {
		t.Fatalf("warnings = %#v, want invalid backup URL warning", warnings)
	}
}

func TestNormalizeProbeConfigClampsWarmupBelowDownloadTime(t *testing.T) {
	cfg := DefaultProbeConfig()
	cfg.DownloadTimeSeconds = 3
	cfg.DownloadWarmupSeconds = 5
	normalized, warnings := NormalizeProbeConfig(cfg, ProbeConfigNormalizeOptions{})
	if normalized.DownloadWarmupSeconds != 2 {
		t.Fatalf("DownloadWarmupSeconds = %d, want 2", normalized.DownloadWarmupSeconds)
	}
	if !probeConfigWarningsContain(warnings, "下载预热时间必须小于下载测速时间") {
		t.Fatalf("warnings = %#v, want warmup clamp warning", warnings)
	}
}
