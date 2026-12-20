// Copyright (C) 2026 axuitomo (modifications)
// SPDX-License-Identifier: GPL-3.0-only
// Derived from XIU2/CloudflareSpeedTest task/tcping.go; see THIRD-PARTY-NOTICES.md.

package task

import (
	"context"
	"net"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/utils"
)

const (
	defaultTCPConnectTimeout  = time.Second * 1
	MinPingTimes              = 2
	MaxPingTimes              = 100
	defaultRoutines           = 200
	MaxRoutines               = 1000
	defaultPort               = 443
	defaultPingTimes          = 4
	defaultTCPJitterThreshold = 20 * time.Millisecond
	// TLS 握手要多个 RTT，不能沿用阶段 1 的 TCP 建连预算。
	defaultTLSHandshakeTimeout = time.Second * 3
)

// tlsHandshakeTimeout 给 TLS 单独留预算：阶段 1 的 TCP 超时会被用户调小用来筛快 IP，
// 直接沿用会让远端边缘的握手超时，且失败会计入可重试的请求错误。
func tlsHandshakeTimeout(connectTimeout time.Duration) time.Duration {
	if connectTimeout*2 > defaultTLSHandshakeTimeout {
		return connectTimeout * 2
	}
	return defaultTLSHandshakeTimeout
}

func defaultRoutinesForPlatform(goos string) int {
	if goos == "android" || goos == "ios" {
		return 64
	}
	return defaultRoutines
}

type Ping struct {
	engine   *Engine
	wg       *sync.WaitGroup
	ips      []*net.IPAddr
	csv      utils.PingDelaySet
	control  chan bool
	bar      *utils.Bar
	tcpProbe func(*net.IPAddr) (bool, time.Duration)
	passed   atomic.Int32
	total    int
	done     atomic.Int32
}

func (p *Ping) probeEngine() *Engine {
	if p.engine == nil {
		p.engine = NewEngine(DefaultConfig(), Hooks{})
	}
	return p.engine
}

func (e *Engine) NewPing() (*Ping, error) {
	ips, err := loadIPRangesConfig(e.config)
	if err != nil {
		return nil, err
	}
	return &Ping{
		engine:  e,
		wg:      &sync.WaitGroup{},
		ips:     ips,
		csv:     make(utils.PingDelaySet, 0),
		control: makeBoundedChan[bool](e.config.Routines, defaultRoutines, MaxRoutines),
		bar:     utils.NewBar(len(ips), i18n.Text("可用:", "Available:"), ""),
		total:   len(ips),
	}, nil
}

func (p *Ping) Run() utils.PingDelaySet {
	if len(p.ips) == 0 {
		return p.csv
	}
	config := p.probeEngine().config
	utils.Cyan.Printf(i18n.Text("开始延迟测速（模式：TCP, 端口：%d, 范围：%v ~ %v ms, 丢包：%.2f)\n", "Starting latency test (mode: TCP, port: %d, range: %v ~ %v ms, loss: %.2f)\n"), config.TCPPort, config.InputMinDelay.Milliseconds(), config.InputMaxDelay.Milliseconds(), config.InputMaxLossRate)
	results := make(utils.PingDelaySet, len(p.ips))
	passed := make([]bool, len(p.ips))
	for index, ip := range p.ips {
		p.probeEngine().checkPause("stage1_tcp", ip.String())
		if p.probeEngine().isCanceled("stage1_tcp", ip.String()) {
			break
		}
		p.wg.Add(1)
		p.control <- false
		go p.start(index, ip, results, passed)
	}
	p.wg.Wait()
	p.bar.Done()
	kept := 0
	for index, ok := range passed {
		if ok {
			results[kept] = results[index]
			kept++
		}
	}
	p.csv = results[:kept]
	sort.Sort(p.csv)
	return p.csv
}

func (p *Ping) start(index int, ip *net.IPAddr, results utils.PingDelaySet, passed []bool) {
	defer p.wg.Done()
	engine := p.probeEngine()
	// 信号量在 panic 路径也必须释放，否则后面所有 IP 都会卡在 p.control <- false 上。
	defer func() { <-p.control }()
	defer engine.recoverWorkerPanic("stage1_tcp", ip.String(), "tcp_worker_panic")
	setWorkerLabels("stage1_tcp", ip.String())
	engine.checkPause("stage1_tcp", ip.String())
	if engine.isCanceled("stage1_tcp", ip.String()) {
		return
	}
	p.tcpingHandler(index, ip, results, passed)
}

// probeAddress builds the dial target once per IP instead of per attempt.
func (p *Ping) probeAddress(ip *net.IPAddr) string {
	return net.JoinHostPort(ip.String(), strconv.Itoa(p.probeEngine().config.TCPPort))
}

func (p *Ping) tcping(address string) (bool, time.Duration) {
	startTime := time.Now()
	ctx, cancel := context.WithTimeout(p.probeEngine().context(), p.probeEngine().config.TCPConnectTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return false, 0
	}
	defer conn.Close()
	duration := time.Since(startTime)
	return true, duration
}

func (p *Ping) tcpProbeOnce(ip *net.IPAddr, address string) (bool, time.Duration) {
	var ok bool
	var delay time.Duration
	for attempt := 1; attempt <= p.probeEngine().retryAttemptLimit(); attempt++ {
		if p.tcpProbe != nil {
			ok, delay = p.tcpProbe(ip)
		} else {
			ok, delay = p.tcping(address)
		}
		if ok {
			return true, delay
		}
		if attempt < p.probeEngine().retryAttemptLimit() {
			p.probeEngine().sleepBeforeRetry("stage1_tcp", ip.String(), attempt)
		}
	}
	return false, 0
}

// pingReceived pingTotalTime
func (p *Ping) checkConnection(ip *net.IPAddr) (sent, recv int, totalDelay time.Duration, colo string, jitterExceeded bool) {
	colo = "" // TCPing 不获取 colo
	address := p.probeAddress(ip)
	if p.probeEngine().config.SkipFirstLatencySample {
		p.probeEngine().checkPause("stage1_tcp", ip.String())
		if p.probeEngine().isCanceled("stage1_tcp", ip.String()) {
			return
		}
		_, _ = p.tcpProbeOnce(ip, address)
	}
	engine := p.probeEngine()
	engine.checkPause("stage1_tcp", ip.String())
	if engine.isCanceled("stage1_tcp", ip.String()) {
		return
	}
	// 采样并发发出：一次 TCP 建连只花 1×RTT（死 IP 只花 1×超时），串行 4 次会把一颗 IP
	// 的墙钟成本放大成 4 倍，而阶段 1 要过完整个候选池。代价是同时在飞连接数从 Routines
	// 变成 Routines×PingTimes；暂停/终止检查因此只在一批采样的边界上生效（最多等一个超时）。
	times := engine.config.PingTimes
	var oks []bool
	var delays []time.Duration
	switch {
	case times < MinPingTimes:
		times = MinPingTimes
		oks = make([]bool, MinPingTimes)
		delays = make([]time.Duration, MinPingTimes)
	case times > MaxPingTimes:
		times = MaxPingTimes
		oks = make([]bool, MaxPingTimes)
		delays = make([]time.Duration, MaxPingTimes)
	default:
		oks = make([]bool, times)
		delays = make([]time.Duration, times)
	}
	var wg sync.WaitGroup
	for i := 0; i < times; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			defer engine.recoverWorkerPanic("stage1_tcp", ip.String(), "tcp_worker_panic")
			oks[index], delays[index] = p.tcpProbeOnce(ip, address)
		}(i)
	}
	wg.Wait()
	for i := 0; i < times; i++ {
		sent++
		if oks[i] {
			recv++
			totalDelay += delays[i]
		}
	}
	if recv > 0 {
		average := totalDelay / time.Duration(recv)
		threshold := engine.config.TCPJitterThreshold
		for i := 0; i < times; i++ {
			if !oks[i] {
				continue
			}
			deviation := delays[i] - average
			if deviation < 0 {
				deviation = -deviation
			}
			if deviation > threshold {
				jitterExceeded = true
				break
			}
		}
	}
	return
}

// handle tcping
func (p *Ping) tcpingHandler(index int, ip *net.IPAddr, results utils.PingDelaySet, passed []bool) {
	probeStartedAt := time.Now()
	sent, recv, totalDlay, colo, jitterExceeded := p.checkConnection(ip)
	accepted := recv != 0 && !jitterExceeded
	if accepted {
		p.passed.Add(1)
	}
	engine := p.probeEngine()
	// 任务被取消导致的快速返回不是链路异常，不计入冷却计数。
	if !engine.isCanceled("stage1_tcp", ip.String()) && engine.context().Err() == nil {
		// 吃满建连超时的失败是候选本身不通（CFST 的常态），只有毫秒级就返回的失败才算链路异常。
		engine.noteStageProbeOutcome("stage1_tcp", ip.String(), classifyProbeOutcome(recv != 0, time.Since(probeStartedAt), engine.config.TCPConnectTimeout))
	}
	processed := int(p.done.Add(1))
	nowAble := int(p.passed.Load())
	p.bar.Grow(1, strconv.Itoa(nowAble))
	if p.probeEngine().hooks.LatencyProgress != nil {
		p.probeEngine().hooks.LatencyProgress(processed, nowAble, processed-nowAble, p.total)
	}
	if recv == 0 {
		// 不再用 debugEnabled 做门：这条事件同时是阶段汇总的「无响应」计数来源。
		p.probeEngine().debugEvent("stage.reject", map[string]any{
			"ip":      ip.String(),
			"message": i18n.Text("TCP 测延迟未获得成功样本，淘汰该 IP。", "TCP latency test got no successful samples; IP eliminated."),
			"reason":  "tcp_no_response",
			"stage":   "stage1_tcp",
			"tcp": map[string]any{
				"received": recv,
				"sent":     sent,
			},
		})
		return
	}
	if jitterExceeded {
		p.probeEngine().debugEvent("stage.reject", map[string]any{
			"ip":      ip.String(),
			"message": i18n.Text("TCP 测延迟单次抖动超过阈值，淘汰该 IP。", "TCP latency sample jitter exceeded the threshold; IP eliminated."),
			"reason":  "tcp_jitter_exceeded",
			"stage":   "stage1_tcp",
			"tcp": map[string]any{
				"jitter_threshold_ms": engine.config.TCPJitterThreshold.Milliseconds(),
				"received":            recv,
				"sent":                sent,
			},
		})
		return
	}
	data := &utils.PingData{
		IP:       ip,
		Sended:   sent,
		Received: recv,
		Delay:    totalDlay / time.Duration(recv),
		Colo:     colo,
	}
	results[index] = utils.CloudflareIPData{PingData: data}
	passed[index] = true
}
