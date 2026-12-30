package task

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

func TestDefaultConfigPreservesCLIOutputAndFilterDefaults(t *testing.T) {
	config := DefaultConfig()
	if config.InputMaxDelay != utils.DefaultMaxDelay || config.InputMinDelay != utils.DefaultMinDelay {
		t.Fatalf("delay defaults = %v..%v, want %v..%v", config.InputMinDelay, config.InputMaxDelay, utils.DefaultMinDelay, utils.DefaultMaxDelay)
	}
	if config.InputMaxLossRate != utils.DefaultMaxLossRate {
		t.Fatalf("loss default = %v, want %v", config.InputMaxLossRate, utils.DefaultMaxLossRate)
	}
	if config.PrintNum != utils.DefaultPrintNum || config.Output != utils.DefaultOutput || config.OutputCSVEncoding != utils.CSVEncodingUTF8 {
		t.Fatalf("output defaults = print %d path %q encoding %q", config.PrintNum, config.Output, config.OutputCSVEncoding)
	}
}

func TestEngineCopiesMutableConfig(t *testing.T) {
	config := DefaultConfig()
	config.IPText = "1.1.1.1"
	config.TraceCFColos = []string{"HKG"}
	config.SourceColoFilters = SourceColoFilterMap{
		"1.1.1.1": NewSourceColoFilter("HKG"),
	}
	engine := NewEngine(config, Hooks{})

	config.TraceCFColos[0] = "SJC"
	delete(config.SourceColoFilters, "1.1.1.1")
	snapshot := engine.Config()
	if snapshot.TraceCFColos[0] != "HKG" {
		t.Fatalf("TraceCFColos = %v, want copied HKG", snapshot.TraceCFColos)
	}
	if _, ok := snapshot.SourceColoFilters["1.1.1.1"]; !ok {
		t.Fatal("SourceColoFilters was not copied")
	}
}

func TestEnginesUseIndependentInputsAndHooksConcurrently(t *testing.T) {
	t.Parallel()
	configs := []Config{DefaultConfig(), DefaultConfig()}
	configs[0].IPText = "1.1.1.1"
	configs[0].TCPPort = 2053
	configs[1].IPText = "2606:4700:4700::1111"
	configs[1].TCPPort = 8443

	var wg sync.WaitGroup
	for index := range configs {
		wg.Go(func() {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			engine := NewEngine(configs[index], Hooks{ProbeContext: func() context.Context { return ctx }})
			ping, err := engine.NewPing()
			if err != nil {
				t.Errorf("NewPing(%d): %v", index, err)
				return
			}
			if len(ping.ips) != 1 {
				t.Errorf("engine %d ips = %d, want 1", index, len(ping.ips))
			}
			if ping.engine.config.TCPPort != configs[index].TCPPort {
				t.Errorf("engine %d port = %d, want %d", index, ping.engine.config.TCPPort, configs[index].TCPPort)
			}
		})
	}
	wg.Wait()
}

func TestEngineWaitUsesOwnContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	engine := NewEngine(DefaultConfig(), Hooks{ProbeContext: func() context.Context { return ctx }})
	cancel()
	started := time.Now()
	engine.waitProbeDelay("test", "1.1.1.1", time.Second)
	if time.Since(started) > 100*time.Millisecond {
		t.Fatal("wait did not stop when the engine context was canceled")
	}
}

func TestEnginesUseIndependentColoDictionaryCaches(t *testing.T) {
	t.Parallel()
	paths := []string{
		filepath.Join(t.TempDir(), "colo-a.csv"),
		filepath.Join(t.TempDir(), "colo-b.csv"),
	}
	contents := []string{
		"ip_prefix,colo,country,region,city\n198.51.100.0/24,HKG,HK,,Hong Kong\n",
		"ip_prefix,colo,country,region,city\n198.51.100.0/24,NRT,JP,,Tokyo\n",
	}
	for index := range paths {
		if err := os.WriteFile(paths[index], []byte(contents[index]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	engines := make([]*Engine, len(paths))
	for index := range paths {
		config := DefaultConfig()
		config.ColoDictionaryPath = paths[index]
		engines[index] = NewEngine(config, Hooks{})
	}

	want := []string{"HKG", "NRT"}
	var wg sync.WaitGroup
	for index := range engines {
		wg.Go(func() {
			for range 20 {
				if got := engines[index].lookupColoFromDictionary(&net.IPAddr{IP: net.ParseIP("198.51.100.10")}); got != want[index] {
					t.Errorf("engine %d colo = %q, want %q", index, got, want[index])
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestColoDictionaryCacheRechecksOnAWindowNotPerLookup(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "colo.csv")
	// The replacement is larger, which is what a stat-based check can see: a
	// same-size rewrite inside the same timestamp tick is invisible to size and
	// modtime, so it must not be what this test stands on.
	writeColo := func(document string) {
		if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeColo("ip_prefix,colo,country,region,city\n198.51.100.0/24,HKG,HK,,Hong Kong\n")

	config := DefaultConfig()
	config.ColoDictionaryPath = path
	engine := NewEngine(config, Hooks{})
	ip := &net.IPAddr{IP: net.ParseIP("198.51.100.10")}

	if got := engine.lookupColoFromDictionary(ip); got != "HKG" {
		t.Fatalf("colo = %q, want HKG", got)
	}

	writeColo("ip_prefix,colo,country,region,city\n198.51.100.0/24,NRT,JP,,Tokyo\n198.51.101.0/24,NRT,JP,,Tokyo\n")
	// Inside the window the stat is skipped on purpose: the lookup runs once per
	// traced IP, and one stat per IP is exactly the cost this avoids.
	if got := engine.lookupColoFromDictionary(ip); got != "HKG" {
		t.Fatalf("colo = %q, want the cached HKG inside the recheck window", got)
	}

	engine.coloCache.Lock()
	engine.coloCache.checkedAt = time.Now().Add(-coloDictionaryRecheckInterval - time.Second)
	engine.coloCache.Unlock()
	if got := engine.lookupColoFromDictionary(ip); got != "NRT" {
		t.Fatalf("colo = %q, want the replaced NRT after the recheck window", got)
	}
}

// 阶段 1 的 TCP 预算常被调小来筛快 IP，TLS 握手不能跟着缩。
func TestTLSHandshakeTimeoutKeepsTLSBudget(t *testing.T) {
	cases := []struct {
		connect time.Duration
		want    time.Duration
	}{
		{connect: 0, want: defaultTLSHandshakeTimeout},
		{connect: time.Second, want: defaultTLSHandshakeTimeout},
		{connect: 2 * time.Second, want: 4 * time.Second},
		{connect: 5 * time.Second, want: 10 * time.Second},
	}
	for _, testCase := range cases {
		if got := tlsHandshakeTimeout(testCase.connect); got != testCase.want {
			t.Fatalf("tlsHandshakeTimeout(%v) = %v, want %v", testCase.connect, got, testCase.want)
		}
	}
}

// 阶段汇总靠 rejectCounts：淘汰事件即使不落调试日志也要进计数。
func TestStageRejectCountsFeedStageSummary(t *testing.T) {
	engine := NewEngine(DefaultConfig(), Hooks{})
	engine.debugEvent("stage.reject", map[string]any{"reason": "tcp_no_response", "stage": "stage1_tcp"})
	engine.debugEvent("stage.reject", map[string]any{"reason": "tcp_no_response", "stage": "stage1_tcp"})
	engine.debugEvent("stage.reject", map[string]any{"reason": "tcp_loss_above_limit", "stage": "stage1_tcp"})
	engine.debugEvent("stage.reject", map[string]any{"reason": "status_mismatch", "stage": "stage2_trace"})
	// 非淘汰事件、缺字段的事件不能污染汇总。
	engine.debugEvent("stage.detail", map[string]any{"reason": "stage_progress", "stage": "stage1_tcp"})
	engine.debugEvent("stage.reject", map[string]any{"reason": "tcp_no_response"})

	counts := engine.TakeStageRejectCounts("stage1_tcp")
	if counts["tcp_no_response"] != 2 || counts["tcp_loss_above_limit"] != 1 || len(counts) != 2 {
		t.Fatalf("stage1 counts = %#v, want two reasons", counts)
	}
	if got := engine.TakeStageRejectCounts("stage1_tcp"); got != nil {
		t.Fatalf("second take = %#v, want cleared counts", got)
	}
	if counts := engine.TakeStageRejectCounts("stage2_trace"); counts["status_mismatch"] != 1 {
		t.Fatalf("stage2 counts = %#v, want 1 status_mismatch", counts)
	}
}

// 403 / 1034 走 noteEdgeRejected：阶段汇总必须把它们算进淘汰原因。
func TestEdgeRejectedCountsTowardStageSummary(t *testing.T) {
	engine := NewEngine(DefaultConfig(), Hooks{})
	engine.noteEdgeRejected(EdgeRejection{IP: "1.1.1.1", Note: "1034", Reason: "edge_ip_restricted", Stage: "stage3_get"})
	engine.noteEdgeRejected(EdgeRejection{IP: "1.1.1.2", Note: "403", Reason: "forbidden", Stage: "stage3_get"})
	counts := engine.TakeStageRejectCounts("stage3_get")
	if counts["edge_ip_restricted"] != 1 || counts["forbidden"] != 1 {
		t.Fatalf("stage3 counts = %#v, want both edge reasons", counts)
	}
}

// 阶段 3 命中 DownloadSuccessLimit 提前结束时：实测失败数与淘汰原因总数必须严格一致，未测 IP 记入 Skipped。
func TestDownloadSuccessLimitSummaryMatchesExecutedRejects(t *testing.T) {
	config := DefaultConfig()
	config.Disable = false
	config.DownloadRoutines = 1
	config.DownloadSuccessLimit = 2
	config.MinSpeed = 5
	engine := newEngineWithDownloadProbes(config, Hooks{}, nil, func(ip *net.IPAddr) downloadResult {
		switch ip.String() {
		case "1.1.1.1":
			return invalidDownloadResult("get_error", false)
		case "1.1.1.2", "1.1.1.3":
			return validDownloadResult(10*1024*1024, 10*1024*1024, "HKG", 1024, 1024, time.Second)
		default:
			t.Fatalf("unexpected download probe for skipped IP %s", ip.String())
			return downloadResult{}
		}
	})

	result := engine.TestDownloadSpeed(makeProbeSetWithIPs("1.1.1.1", "1.1.1.2", "1.1.1.3", "1.1.1.4", "1.1.1.5"))
	if len(result) != 2 {
		t.Fatalf("result len = %d, want 2", len(result))
	}
	stats, ok := engine.LastDownloadStageSummary()
	if !ok {
		t.Fatal("LastDownloadStageSummary() ok = false, want true")
	}
	if stats.Total != 5 || stats.Processed != 3 || stats.Passed != 2 || stats.Failed != 1 || stats.Skipped != 2 {
		t.Fatalf("stats = %#v, want total=5 processed=3 passed=2 failed=1 skipped=2", stats)
	}
	reasons := engine.TakeStageRejectCounts("stage3_get")
	if reasons["get_error"] != 1 || len(reasons) != 1 {
		t.Fatalf("reject reasons = %#v, want single get_error=1", reasons)
	}
}

// debugRejectLogOnly 用于调试日志输出，不应再次累加 rejectCounts（包括 403/1034）。
func TestDebugRejectLogOnlyDoesNotDoubleCountEdgeRejection(t *testing.T) {
	var debugEvents int
	engine := NewEngine(DefaultConfig(), Hooks{
		DebugEvent: func(event string, _ map[string]any) {
			if event == "stage.reject" {
				debugEvents++
			}
		},
	})
	rejection := EdgeRejection{IP: "1.1.1.1", Note: "1034", Reason: downloadReasonEdgeRestricted, Stage: "stage3_get", Ignored: true}
	engine.debugRejectLogOnly(edgeRejectFields("https://speed.cloudflare.com/__down", rejection))
	engine.noteEdgeRejected(rejection)

	if debugEvents != 1 {
		t.Fatalf("debugEvents = %d, want 1", debugEvents)
	}
	counts := engine.TakeStageRejectCounts("stage3_get")
	if counts[downloadReasonEdgeRestricted] != 1 || len(counts) != 1 {
		t.Fatalf("counts = %#v, want edge_ip_restricted=1 without double count", counts)
	}
}

func TestDownloadFallbackBackfillAndUnlimitedDisable(t *testing.T) {
	speed := func(mb float64) downloadResult {
		return validDownloadResult(mb*1024*1024, mb*1024*1024, "HKG", 1024, 1024, time.Second)
	}
	cfg := DefaultConfig()
	cfg.Disable = false
	cfg.DownloadRoutines = 1
	cfg.MinSpeed = 15
	cfg.FallbackMinSpeed = 5
	cfg.DownloadSuccessLimit = 3
	engine := newEngineWithDownloadProbes(cfg, Hooks{}, nil, func(ip *net.IPAddr) downloadResult {
		switch ip.String() {
		case "1.1.1.1":
			return speed(20)
		case "1.1.1.2":
			return speed(6)
		case "1.1.1.3":
			return speed(12)
		case "1.1.1.4":
			return speed(8)
		default:
			return speed(2)
		}
	})
	got := engine.TestDownloadSpeed(makeProbeSetWithIPs("1.1.1.1", "1.1.1.2", "1.1.1.3", "1.1.1.4", "1.1.1.5"))
	if len(got) != 3 || got[0].IP.String() != "1.1.1.1" || got[1].IP.String() != "1.1.1.3" || got[2].IP.String() != "1.1.1.4" {
		t.Fatalf("backfilled results = %v, want 1.1.1.1, 1.1.1.3, 1.1.1.4", got)
	}
	stats, _ := engine.LastDownloadStageSummary()
	if stats.Passed != 3 || stats.Failed != 2 || stats.Processed != 5 || stats.Skipped != 0 {
		t.Fatalf("stats = %#v, want passed=3 failed=2 processed=5 skipped=0", stats)
	}
	reasons := engine.TakeStageRejectCounts("stage3_get")
	if reasons["download_speed_below_min"] != 2 || len(reasons) != 1 {
		t.Fatalf("reject reasons = %#v, want download_speed_below_min=2", reasons)
	}

	// 目标 IP 数为 0（无限制）时，第二速度阈值不起效。
	cfg.DownloadSuccessLimit = 0
	unlimitedEngine := newEngineWithDownloadProbes(cfg, Hooks{}, nil, func(ip *net.IPAddr) downloadResult {
		if ip.String() == "1.1.1.1" {
			return speed(20)
		}
		return speed(10)
	})
	gotUnlimited := unlimitedEngine.TestDownloadSpeed(makeProbeSetWithIPs("1.1.1.1", "1.1.1.2"))
	if len(gotUnlimited) != 1 || gotUnlimited[0].IP.String() != "1.1.1.1" {
		t.Fatalf("unlimited fallback should be disabled, got %v", gotUnlimited)
	}

	// 补足候选不触发提前停止，只有达到主门槛配额才提前停止。
	cfg.DownloadSuccessLimit = 2
	earlyStopEngine := newEngineWithDownloadProbes(cfg, Hooks{}, nil, func(ip *net.IPAddr) downloadResult {
		switch ip.String() {
		case "1.1.1.1":
			return speed(10)
		case "1.1.1.2", "1.1.1.3":
			return speed(20)
		default:
			t.Fatalf("unexpected probe for skipped IP %s", ip.String())
			return downloadResult{}
		}
	})
	gotEarly := earlyStopEngine.TestDownloadSpeed(makeProbeSetWithIPs("1.1.1.1", "1.1.1.2", "1.1.1.3", "1.1.1.4"))
	if len(gotEarly) != 2 {
		t.Fatalf("early stop results len = %d, want 2", len(gotEarly))
	}
	earlyReasons := earlyStopEngine.TakeStageRejectCounts("stage3_get")
	if earlyReasons["download_speed_below_min"] != 1 {
		t.Fatalf("early reject reasons = %#v, want download_speed_below_min=1", earlyReasons)
	}
}

func TestNormalizeConfigPreservesPort65535(t *testing.T) {
	cfg := DefaultConfig()
	cfg.TCPPort = 65535
	if got := normalizeConfig(cfg).TCPPort; got != 65535 {
		t.Fatalf("TCPPort = %d, want 65535", got)
	}
}
