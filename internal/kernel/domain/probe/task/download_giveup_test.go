package task

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func newGiveUpTestMeasurement(t *testing.T, minSpeed float64) *downloadMeasurement {
	t.Helper()
	config := DefaultConfig()
	config.MinSpeed = minSpeed
	config.DownloadWarmupDuration = time.Second
	config.DownloadSampleInterval = time.Second
	engine := NewEngine(config, Hooks{})
	return engine.newDownloadMeasurement(&net.IPAddr{IP: net.ParseIP("1.1.1.1")}, 1)
}

// 早退点必须落在「预热 + 两个采样窗口」之后，否则 TCP 慢启动爬坡会被误判成低速。
func TestDownloadLowSpeedGiveUpWaitsForWarmupAndTwoWindows(t *testing.T) {
	measurement := newGiveUpTestMeasurement(t, 15)
	below := 1.0 * 1024 * 1024
	above := 20.0 * 1024 * 1024

	if measurement.lowSpeedGiveUp(2*time.Second, false, below) {
		t.Fatalf("预热后仅一个窗口就早退，会误伤慢启动中的 IP")
	}
	if !measurement.lowSpeedGiveUp(3*time.Second, false, below) {
		t.Fatalf("预热 + 两个窗口后仍低速，应当早退")
	}
	if measurement.lowSpeedGiveUp(3*time.Second, false, above) {
		t.Fatalf("峰值高于下限时不应早退")
	}
	if measurement.lowSpeedGiveUp(3*time.Second, true, below) {
		t.Fatalf("传输已完成时不应早退")
	}
}

func TestDownloadLowSpeedGiveUpIgnoresDisabledThreshold(t *testing.T) {
	measurement := newGiveUpTestMeasurement(t, 0)
	if measurement.lowSpeedGiveUp(5*time.Second, false, 0) {
		t.Fatalf("下限为 0 时永不早退")
	}
}

func TestDownloadLowSpeedGiveUpUsesFallbackOnlyWhenTargetPositive(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MinSpeed = 15
	cfg.FallbackMinSpeed = 5
	cfg.DownloadSuccessLimit = 3
	cfg.DownloadWarmupDuration = time.Second
	cfg.DownloadSampleInterval = time.Second
	m := NewEngine(cfg, Hooks{}).newDownloadMeasurement(&net.IPAddr{IP: net.ParseIP("1.1.1.1")}, 1)
	if m.lowSpeedGiveUp(3*time.Second, false, 8*1024*1024) {
		t.Fatalf("启用补足区间时，高于第二阈值的 IP 不应早退")
	}
	if !m.lowSpeedGiveUp(3*time.Second, false, 4*1024*1024) {
		t.Fatalf("低于第二阈值的 IP 应当早退")
	}
	cfg.DownloadSuccessLimit = 0
	mUnlimited := NewEngine(cfg, Hooks{}).newDownloadMeasurement(&net.IPAddr{IP: net.ParseIP("1.1.1.1")}, 1)
	if !mUnlimited.lowSpeedGiveUp(3*time.Second, false, 8*1024*1024) {
		t.Fatalf("目标 IP 数为 0（无限制）时第二阈值不起效，低于主门槛应当早退")
	}
}

// emitSample 是唯一注入点：确认它在下限判定成立时真的调用 giveUp（取消本次测量的 ctx）。
func TestDownloadEmitSampleTriggersGiveUp(t *testing.T) {
	measurement := newGiveUpTestMeasurement(t, 15)
	measurement.maxSampleSpeed = 1.0 * 1024 * 1024
	calls := 0
	measurement.giveUp = func() { calls++ }

	measurement.emitSample(3*time.Second, false)
	if calls != 1 {
		t.Fatalf("giveUp 调用次数 = %d, want 1", calls)
	}

	measurement.emitSample(4*time.Second, true)
	if calls != 1 {
		t.Fatalf("强制收尾采样不应再次触发 giveUp，调用次数 = %d, want 1", calls)
	}
}

func TestDownloadAddBytesProratesWarmupBoundaryRead(t *testing.T) {
	measurement := newGiveUpTestMeasurement(t, 0)
	measurement.addBytes(1000, 200*time.Millisecond, 1200*time.Millisecond)
	bytesRead, elapsed := measurement.measuredBytes(1200 * time.Millisecond)
	if bytesRead != 200 || elapsed != 200*time.Millisecond {
		t.Fatalf("measuredBytes = (%d, %v), want (200, 200ms)", bytesRead, elapsed)
	}
}

func TestDownloadIntegritySkipsHashesOnPartialContentAndDedupesHeaders(t *testing.T) {
	sum := sha256.Sum256([]byte("full-object"))
	header := http.Header{}
	header.Set("X-Checksum-SHA256", hex.EncodeToString(sum[:]))
	header.Set("X-Content-SHA256", hex.EncodeToString(sum[:]))

	full := newDownloadIntegrity(&http.Response{StatusCode: http.StatusOK, Header: header, ContentLength: 4}, 4)
	if len(full.hashes) != 2 {
		t.Fatalf("full.hashes len = %d, want 2 (no duplicate case-variant SHA-256)", len(full.hashes))
	}
	partial := newDownloadIntegrity(&http.Response{StatusCode: http.StatusPartialContent, Header: header, ContentLength: 4}, 4)
	if len(partial.hashes) != 0 {
		t.Fatalf("partial.hashes len = %d, want 0 on 206 Partial Content", len(partial.hashes))
	}
}

type taskRoundTripFunc func(*http.Request) (*http.Response, error)

func (f taskRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestRunDownloadRangeWorkersStopsOnZeroProgressReconnect(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Timeout = 2 * time.Second
	cfg.DownloadGetConcurrency = 1
	engine := NewEngine(cfg, Hooks{})
	ip := &net.IPAddr{IP: net.ParseIP("1.1.1.1")}
	measurement := engine.newDownloadMeasurement(ip, 1)

	var attempts atomic.Int32
	client := &http.Client{Transport: taskRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		n := attempts.Add(1)
		if n == 1 {
			return &http.Response{
				StatusCode: http.StatusPartialContent,
				Header:     http.Header{"Content-Range": []string{"bytes 0-1023/1024"}},
				Body:       io.NopCloser(bytes.NewReader(make([]byte, 16))),
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusPartialContent,
			Header:     http.Header{"Content-Range": []string{"bytes 16-1023/1024"}},
			Body:       io.NopCloser(bytes.NewReader(nil)),
		}, nil
	})}

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	engine.runDownloadRangeWorkers(ctx, client, engine.downloadRequestProfileForURL("https://example.com/file"), "https://example.com/file", ip, measurement, downloadRangeProbe{supported: true, totalSize: 1024}, func() {})
	if got := attempts.Load(); got != 2 {
		t.Fatalf("range worker attempts = %d, want 2 (stop on zero progress)", got)
	}
}
