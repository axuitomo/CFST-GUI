package probecore

import (
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/task"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

const (
	// DefaultFileTestURL 是 Cloudflare 官方测速端点，bytes 取端点允许的最大值 99999999：
	// 该端点对 bytes>=100000000 的请求直接返回 403，减一后单次请求足够覆盖整个下载测速窗口。
	DefaultFileTestURL                = "https://speed.cloudflare.com/__down?bytes=99999999"
	DefaultBackupFileTestURL          = "https://st.net24.de5.net/512m"
	DefaultSecondaryBackupFileTestURL = "https://st.net64.loc.cc/512m"
	SourceColoFilterPhasePrecheck     = "precheck"
	DefaultMaxProbeTCPRoutines        = 1000
	DefaultMaxProbeStage3Routines     = task.MaxDownloadRoutines
	defaultProbeStage3Concurrency     = 1
	defaultProbeEventThrottleMS       = 100
	defaultProbeDownloadIntervalMS    = 1000
	defaultProbeDownloadTimeSeconds   = 4
	defaultProbeDownloadWarmupSec     = 1
	// DefaultDoHURL 是留空时的 DoH 端点；来源解析默认走 DoH，失败仍回退系统 DNS。
	DefaultDoHURL = "https://dns.alidns.com/dns-query"
	// DefaultECHDomain 是从 DoH 的 HTTPS RR 取 ECHConfigList 的域名，也是 ECH 外层 SNI。
	DefaultECHDomain = "cloudflare-ech.com"
)

type ProbeConfig struct {
	Strategy                      string   `json:"strategy"`
	Routines                      int      `json:"routines"`
	MCISBudget                    int      `json:"mcisBudget"`
	MCISConcurrency               int      `json:"mcisConcurrency"`
	HeadRoutines                  int      `json:"headRoutines"`
	PingTimes                     int      `json:"pingTimes"`
	SkipFirstLatency              bool     `json:"skipFirstLatencySample"`
	TCPJitterThresholdMS          int      `json:"tcpJitterThresholdMs"`
	EventThrottleMS               int      `json:"eventThrottleMs"`
	DownloadSpeedSampleIntervalMS int      `json:"downloadSpeedSampleIntervalMs"`
	DownloadGetConcurrency        int      `json:"downloadGetConcurrency"`
	DownloadBufferKB              int      `json:"downloadBufferKB"`
	DownloadHTTPProtocol          string   `json:"downloadHTTPProtocol"`
	DownloadSpeedMetric           string   `json:"downloadSpeedMetric"`
	HeadTestCount                 int      `json:"headTestCount"`
	Stage3Limit                   int      `json:"stage3Limit"`
	Stage1TimeoutMS               int      `json:"stage1TimeoutMs"`
	Stage2TimeoutMS               int      `json:"stage2TimeoutMs"`
	Stage3Concurrency             int      `json:"stage3Concurrency"`
	DownloadTimeSeconds           int      `json:"downloadTimeSeconds"`
	DownloadWarmupSeconds         int      `json:"downloadWarmupSeconds"`
	PortPolicy                    string   `json:"portPolicy"`
	TCPPort                       int      `json:"tcpPort"`
	URL                           string   `json:"url"`
	DownloadURLs                  []string `json:"downloadUrls"`
	DownloadURLRotationOn429      bool     `json:"downloadUrlRotationOn429"`
	TraceURL                      string   `json:"traceUrl"`
	TraceColoMode                 string   `json:"traceColoMode"`
	SourceColoFilterPhase         string   `json:"sourceColoFilterPhase"`
	SourcePoolLimit               int      `json:"sourcePoolLimit"`
	DoHURL                        string   `json:"dohUrl"`
	ECH                           bool     `json:"ech"`
	ECHConfigList                 string   `json:"echConfig"`
	ECHDomain                     string   `json:"echDomain"`
	UserAgent                     string   `json:"userAgent"`
	HostHeader                    string   `json:"hostHeader"`
	SNI                           string   `json:"sni"`
	DownloadHostHeader            string   `json:"downloadHostHeader"`
	DownloadSNI                   string   `json:"downloadSNI"`
	VerifyTLSCertificate          bool     `json:"verifyTLSCertificate"`
	RequestHeaders                string   `json:"requestHeaders"`
	TraceStatusCode               int      `json:"traceStatusCode"`
	TraceCFColo                   string   `json:"traceCFColo"`
	TraceCFColoMode               string   `json:"traceCFColoMode"`
	MaxDelayMS                    int      `json:"maxDelayMS"`
	MinDelayMS                    int      `json:"minDelayMS"`
	MaxLossRate                   float64  `json:"maxLossRate"`
	MinSpeedMB                    float64  `json:"minSpeedMB"`
	DownloadSuccessLimit          int      `json:"downloadSuccessLimit"`
	PrintNum                      int      `json:"printNum"`
	IPFile                        string   `json:"ipFile"`
	IPText                        string   `json:"ipText"`
	OutputFile                    string   `json:"outputFile"`
	WriteOutput                   bool     `json:"writeOutput"`
	ExportAppend                  bool     `json:"exportAppend"`
	CSVEncoding                   string   `json:"csvEncoding"`
	CSVPortPolicy                 string   `json:"csvPortPolicy"`
	DisableDownload               bool     `json:"disableDownload"`
	TestAll                       bool     `json:"testAll"`
	RetryMaxAttempts              int      `json:"retryMaxAttempts"`
	RetryBackoffMS                int      `json:"retryBackoffMs"`
	CooldownFailures              int      `json:"cooldownFailures"`
	CooldownMS                    int      `json:"cooldownMs"`
	Debug                         bool     `json:"debug"`
	DebugCaptureEnabled           bool     `json:"debugCaptureEnabled"`
	DebugCaptureAddress           string   `json:"debugCaptureAddress"`
	DebugLogMode                  string   `json:"debugLogMode"`
	DebugLogFormat                string   `json:"debugLogFormat"`
	DebugLogVerbosity             string   `json:"debugLogVerbosity"`
}

type ProbeConfigNormalizeOptions struct {
	MaxTCPRoutines    int
	MaxStage3Routines int
}

func DefaultProbeConfig() ProbeConfig {
	return ProbeConfig{
		Strategy:                      "full",
		MCISBudget:                    0,
		MCISConcurrency:               0,
		Routines:                      200,
		HeadRoutines:                  task.MaxTraceRoutines,
		PingTimes:                     4,
		SkipFirstLatency:              true,
		TCPJitterThresholdMS:          20,
		EventThrottleMS:               defaultProbeEventThrottleMS,
		DownloadSpeedSampleIntervalMS: defaultProbeDownloadIntervalMS,
		DownloadGetConcurrency:        1,
		DownloadBufferKB:              256,
		DownloadHTTPProtocol:          string(httpclient.ProtocolAuto),
		DownloadSpeedMetric:           utils.DownloadSpeedMetricAverage,
		HeadTestCount:                 0,
		Stage3Limit:                   100,
		Stage1TimeoutMS:               1000,
		Stage2TimeoutMS:               1200,
		Stage3Concurrency:             defaultProbeStage3Concurrency,
		DownloadTimeSeconds:           defaultProbeDownloadTimeSeconds,
		DownloadWarmupSeconds:         defaultProbeDownloadWarmupSec,
		PortPolicy:                    PortPolicyFixedGlobal,
		TCPPort:                       443,
		URL:                           DefaultFileTestURL,
		DownloadURLs:                  DefaultFileTestURLs(),
		DownloadURLRotationOn429:      true,
		TraceURL:                      "",
		TraceColoMode:                 task.TraceColoModeStandard,
		SourceColoFilterPhase:         SourceColoFilterPhasePrecheck,
		SourcePoolLimit:               DefaultSourcePoolLimit,
		DoHURL:                        DefaultDoHURL,
		ECH:                           true,
		ECHDomain:                     DefaultECHDomain,
		UserAgent:                     httpcfg.DefaultUserAgent,
		HostHeader:                    "",
		SNI:                           "",
		DownloadHostHeader:            "",
		DownloadSNI:                   "",
		VerifyTLSCertificate:          false,
		RequestHeaders:                "",
		TraceStatusCode:               task.DefaultTraceStatusCode,
		TraceCFColo:                   "",
		TraceCFColoMode:               task.ColoFilterModeAllow,
		MaxDelayMS:                    9999,
		MinDelayMS:                    0,
		MaxLossRate:                   float64(utils.DefaultMaxLossRate),
		MinSpeedMB:                    0,
		DownloadSuccessLimit:          0,
		PrintNum:                      0,
		IPFile:                        "ip.txt",
		OutputFile:                    "result.csv",
		WriteOutput:                   true,
		ExportAppend:                  false,
		CSVEncoding:                   utils.CSVEncodingUTF8,
		CSVPortPolicy:                 utils.CSVPortPolicySeparateColumn,
		DisableDownload:               false,
		TestAll:                       false,
		RetryMaxAttempts:              0,
		RetryBackoffMS:                0,
		CooldownFailures:              3,
		CooldownMS:                    250,
		Debug:                         false,
		DebugCaptureEnabled:           false,
		DebugCaptureAddress:           "",
		DebugLogMode:                  utils.DebugLogModeStructured,
		DebugLogFormat:                "",
		DebugLogVerbosity:             utils.DebugLogVerbosityDetailed,
	}
}
