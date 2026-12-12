package task

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

// reasonCounter 收集 debug 事件里的 reason，用来断言 worker panic 被兜住并记了日志。
type reasonCounter struct {
	mu      sync.Mutex
	reasons map[string]int
}

func newReasonCounter() *reasonCounter {
	return &reasonCounter{reasons: map[string]int{}}
}

func (c *reasonCounter) hook(event string, payload map[string]any) {
	if event != "probe.failed" {
		return
	}
	reason, _ := payload["reason"].(string)
	c.mu.Lock()
	c.reasons[reason]++
	c.mu.Unlock()
}

func (c *reasonCounter) count(reason string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reasons[reason]
}

// 阶段 1 的 worker panic 必须只淘汰那一个 IP：goroutine 里的 panic 不会被父 goroutine 的
// recover 捕获，漏掉就是整个进程闪退；同时信号量必须释放，否则剩下的 IP 会永久阻塞。
func TestPingWorkerPanicIsolatesIP(t *testing.T) {
	config := DefaultConfig()
	config.IPText = "10.10.0.1,10.10.0.2,10.10.0.3"
	config.PingTimes = 2
	reasons := newReasonCounter()
	engine := NewEngine(config, Hooks{DebugEvent: reasons.hook})

	ping, err := engine.NewPing()
	if err != nil {
		t.Fatalf("NewPing: %v", err)
	}
	ping.tcpProbe = func(ip *net.IPAddr) (bool, time.Duration) {
		if ip.String() == "10.10.0.2" {
			panic("tcp worker boom")
		}
		return true, time.Millisecond
	}

	done := make(chan utils.PingDelaySet, 1)
	go func() { done <- ping.Run() }()

	var set utils.PingDelaySet
	select {
	case set = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Ping.Run 未返回：worker panic 后信号量没有释放")
	}

	if len(set) != 2 {
		t.Fatalf("结果数量 = %d, want 2", len(set))
	}
	for _, item := range set {
		if item.IP.String() == "10.10.0.2" {
			t.Fatal("panic 的 IP 混进了结果")
		}
	}
	if got := reasons.count("tcp_worker_panic"); got != 1 {
		t.Fatalf("tcp_worker_panic 事件 = %d, want 1（实际 reason: %v）", got, reasons.reasons)
	}
	if got := engine.WorkerPanicCount(); got != 1 {
		t.Fatalf("WorkerPanicCount = %d, want 1", got)
	}
}

// 阶段 3 同理：下载 worker 的 panic 只淘汰该 IP，其余 IP 照常测完。
func TestDownloadWorkerPanicIsolatesIP(t *testing.T) {
	config := DefaultConfig()
	config.Disable = false
	config.MinSpeed = 0
	config.DownloadRoutines = 2
	reasons := newReasonCounter()
	engine := newEngineWithDownloadProbes(config, Hooks{DebugEvent: reasons.hook}, nil,
		func(ip *net.IPAddr) downloadResult {
			if ip.String() == "1.1.1.2" {
				panic("download worker boom")
			}
			return downloadResult{speed: 2 << 20, maxSpeed: 2 << 20, validMeasurement: true, reason: "download_measured"}
		})

	var result utils.DownloadSpeedSet
	done := make(chan struct{})
	go func() {
		defer close(done)
		result = engine.TestDownloadSpeed(makeProbeSetWithIPs("1.1.1.1", "1.1.1.2", "1.1.1.3"))
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("TestDownloadSpeed 未返回：worker panic 后信号量没有释放")
	}

	if len(result) != 2 {
		t.Fatalf("结果数量 = %d, want 2", len(result))
	}
	for _, item := range result {
		if item.IP.String() == "1.1.1.2" {
			t.Fatal("panic 的 IP 混进了结果")
		}
	}
	if got := reasons.count("download_worker_panic"); got != 1 {
		t.Fatalf("download_worker_panic 事件 = %d, want 1（实际 reason: %v）", got, reasons.reasons)
	}
	if got := engine.WorkerPanicCount(); got != 1 {
		t.Fatalf("WorkerPanicCount = %d, want 1", got)
	}
}

// 阶段 2 的 worker 用自己的内联 recover 推进进度，同样要计入 worker panic 计数。
func TestTraceWorkerPanicIsolatesIP(t *testing.T) {
	config := DefaultConfig()
	config.HeadRoutines = 1
	reasons := newReasonCounter()
	engine := NewEngine(config, Hooks{DebugEvent: reasons.hook})
	engine.traceProbe = func(_ *Engine, ip *netIPAddr) traceProbeResult {
		if ip.String() == "1.1.1.2" {
			panic("trace worker boom")
		}
		return traceProbeResult{delay: time.Millisecond, colo: "SJC", ok: true}
	}

	traceSet := engine.TestTraceAvailability(makeProbeSetWithIPs("1.1.1.1", "1.1.1.2", "1.1.1.3"))
	if len(traceSet) != 2 {
		t.Fatalf("结果数量 = %d, want 2", len(traceSet))
	}
	for _, item := range traceSet {
		if item.IP.String() == "1.1.1.2" {
			t.Fatal("panic 的 IP 混进了结果")
		}
	}
	if got := reasons.count("trace_worker_panic"); got != 1 {
		t.Fatalf("trace_worker_panic 事件 = %d, want 1（实际 reason: %v）", got, reasons.reasons)
	}
	if got := engine.WorkerPanicCount(); got != 1 {
		t.Fatalf("WorkerPanicCount = %d, want 1", got)
	}
}

func TestDownloadRangeWorkerAndSamplerPanicRecovery(t *testing.T) {
	ip := &net.IPAddr{IP: net.ParseIP("127.0.0.1")}
	targetURL := "https://speed.cloudflare.com/__down?bytes=99999999"
	config := downloadTestConfig(targetURL, 443)
	config.DownloadGetConcurrency = 2
	config.DownloadWarmupDuration = 0
	config.DownloadSampleInterval = 10 * time.Millisecond
	config.Timeout = 200 * time.Millisecond

	// Verify startSampler catches a panic inside the child sampler goroutine without crashing.
	sampled := make(chan struct{}, 1)
	reasons := newReasonCounter()
	engine := NewEngine(config, Hooks{
		DebugEvent: reasons.hook,
		DownloadSpeedSample: func(sample DownloadSpeedSample) {
			select {
			case sampled <- struct{}{}:
			default:
			}
			panic("sampler hook boom")
		},
	})
	samplerMeasurement := engine.newDownloadMeasurementForURL(ip, 1, targetURL)
	samplerMeasurement.markTransferStarted(nil)
	select {
	case <-sampled:
	case <-time.After(3 * time.Second):
		t.Fatal("sampler did not fire before timeout")
	}
	samplerMeasurement.stopSampler()
	if got := reasons.count("download_sampler_panic"); got != 1 {
		t.Fatalf("download_sampler_panic = %d, want 1 (reasons=%v)", got, reasons.reasons)
	}
	if got := engine.WorkerPanicCount(); got != 1 {
		t.Fatalf("WorkerPanicCount = %d, want 1", got)
	}

	// Verify runDownloadRangeWorkers catches a panic inside a child range worker goroutine without crashing.
	reasons2 := newReasonCounter()
	engine2 := NewEngine(config, Hooks{DebugEvent: reasons2.hook})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	measurement := engine2.newDownloadMeasurementForURL(ip, 1, targetURL)
	measurement.giveUp = cancel
	// Passing nil client triggers panic inside downloadRangeWorker when calling client.Do(req).
	engine2.runDownloadRangeWorkers(ctx, nil, engine2.downloadRequestProfileForURL(targetURL), targetURL, ip, measurement, downloadRangeProbe{supported: true, totalSize: 4096}, func() {})
	if got := reasons2.count("download_worker_panic"); got == 0 {
		t.Fatalf("download_worker_panic = 0, want >= 1 (reasons=%v)", reasons2.reasons)
	}
	if got := measurement.integrityFailureReason(); got != "download_worker_panic" {
		t.Fatalf("integrityFailureReason = %q, want download_worker_panic", got)
	}
}

func TestCanceledProbesDoNotTriggerCooldown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	cooldowns := 0
	config := DefaultConfig()
	config.CooldownFailures = 1
	config.CooldownDuration = 500 * time.Millisecond
	config.TCPConnectTimeout = time.Second
	config.HeadTimeout = time.Second
	config.IPText = "127.0.0.1"
	config.PingTimes = 2

	engine := NewEngine(config, Hooks{
		ProbeContext: func() context.Context { return ctx },
		ProbeCancel:  func(stage, ip string) bool { return true },
		DebugEvent: func(event string, _ map[string]any) {
			if event == "stage.cooldown" {
				cooldowns++
			}
		},
	})

	// Stage 1: canceled TCP probe must not trigger cooldown.
	ping, err := engine.NewPing()
	if err != nil {
		t.Fatalf("NewPing: %v", err)
	}
	results := make(utils.PingDelaySet, 1)
	passed := make([]bool, 1)
	ping.tcpingHandler(0, &net.IPAddr{IP: net.ParseIP("127.0.0.1")}, results, passed)
	if cooldowns != 0 {
		t.Fatalf("stage1 canceled probe triggered %d cooldowns, want 0", cooldowns)
	}

	// Stage 2: interrupted/canceled Trace probe (via ProbeContext without ProbeCancel) must exit without spinning or triggering cooldown.
	ctx2, cancel2 := context.WithCancel(context.Background())
	traceCalls := 0
	engine2 := NewEngine(config, Hooks{
		ProbeContext: func() context.Context { return ctx2 },
		DebugEvent: func(event string, _ map[string]any) {
			if event == "stage.cooldown" {
				cooldowns++
			}
		},
	})
	engine2.traceProbe = func(_ *Engine, _ *netIPAddr) traceProbeResult {
		traceCalls++
		cancel2()
		return traceProbeResult{reason: traceFailureInterrupted}
	}
	engine2.TestTraceAvailability(makeProbeSetWithIPs("127.0.0.1"))
	if traceCalls != 1 {
		t.Fatalf("stage2 canceled probe ran %d times, want 1", traceCalls)
	}
	if cooldowns != 0 {
		t.Fatalf("stage2 canceled probe triggered %d cooldowns, want 0", cooldowns)
	}
}
