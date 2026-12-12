package probe

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
)

const maxTraceBodyBytes int64 = 64 << 10

type Config struct {
	Timeout            time.Duration
	SNI                string
	HostHeader         string
	Path               string
	UserAgent          string
	DialAddress        string
	InsecureSkipVerify bool
	Rounds             int // 总测试次数，默认6
	SkipFirst          int // 跳过前N次，默认1（跳过第1次握手）
}

type Result struct {
	IP        netip.Addr        `json:"ip"`
	OK        bool              `json:"ok"`
	Status    int               `json:"status"`
	Error     string            `json:"error,omitempty"`
	Rounds    int               `json:"rounds,omitempty"`
	ConnectMS int64             `json:"connect_ms"`
	TLSMS     int64             `json:"tls_ms"`
	TTFBMS    int64             `json:"ttfb_ms"`
	TotalMS   int64             `json:"total_ms"`
	Trace     map[string]string `json:"trace,omitempty"`
	When      time.Time         `json:"when"`
}

type Prober struct {
	cfg    Config
	client *http.Client
}

// NewProber creates a reusable, direct-connection (no proxy) prober.
func NewProber(cfg Config) *Prober {
	if cfg.Path == "" {
		cfg.Path = "/cdn-cgi/trace"
	}
	if !strings.HasPrefix(cfg.Path, "/") {
		cfg.Path = "/" + cfg.Path
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 3 * time.Second
	}
	if strings.TrimSpace(cfg.UserAgent) == "" {
		cfg.UserAgent = httpcfg.DefaultUserAgent
	}

	dialer := &net.Dialer{
		Timeout:   cfg.Timeout,
		KeepAlive: 30 * time.Second,
	}
	dialContext := dialer.DialContext
	if dialAddress := strings.TrimSpace(cfg.DialAddress); dialAddress != "" {
		dialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, dialAddress)
		}
	}

	profile := httpcfg.Resolve(cfg.UserAgent, cfg.HostHeader, cfg.SNI, "", cfg.InsecureSkipVerify)
	client := httpclient.NewClient(httpclient.Options{
		Protocol:              httpclient.ProtocolTCP,
		Profile:               profile,
		DialContext:           dialContext,
		DialAddress:           strings.TrimSpace(cfg.DialAddress),
		DisableProxy:          true,
		Timeout:               cfg.Timeout,
		ResponseHeaderTimeout: cfg.Timeout,
		TLSHandshakeTimeout:   cfg.Timeout,
	})

	return &Prober{cfg: cfg, client: client}
}

// Close releases connections retained by the reusable HTTP transports.
func (p *Prober) Close() {
	if p == nil || p.client == nil {
		return
	}
	p.client.CloseIdleConnections()
	if closer, ok := p.client.Transport.(interface{ Close() error }); ok {
		_ = closer.Close()
	}
}

// probeOnce performs a single HTTP probe request.
func (p *Prober) probeOnce(ctx context.Context, ip netip.Addr) Result {
	start := time.Now()
	res := Result{
		IP:     ip,
		Rounds: 1,
		When:   start,
	}

	targetHost := ip.String()
	// URL host must wrap IPv6 in brackets.
	if ip.Is6() {
		targetHost = "[" + targetHost + "]"
	}

	url := "https://" + targetHost + p.cfg.Path

	var (
		connectStart time.Time
		tlsStart     time.Time
		gotFirstByte time.Time
		connectDur   time.Duration
		tlsDur       time.Duration
	)

	trace := &httptrace.ClientTrace{
		ConnectStart: func(network, addr string) {
			connectStart = time.Now()
		},
		ConnectDone: func(network, addr string, err error) {
			if !connectStart.IsZero() {
				connectDur = time.Since(connectStart)
			}
		},
		TLSHandshakeStart: func() {
			tlsStart = time.Now()
		},
		TLSHandshakeDone: func(state tls.ConnectionState, err error) {
			if !tlsStart.IsZero() {
				tlsDur = time.Since(tlsStart)
			}
		},
		GotFirstResponseByte: func() {
			gotFirstByte = time.Now()
		},
	}

	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodGet, url, nil)
	if err != nil {
		res.Error = err.Error()
		res.TotalMS = time.Since(start).Milliseconds()
		return res
	}
	if p.cfg.HostHeader != "" {
		req.Host = p.cfg.HostHeader
	}
	req.Header.Set("User-Agent", p.cfg.UserAgent)
	req.Header.Set("Accept", "text/plain")

	httpRes, err := p.client.Do(req)
	if err != nil {
		// Normalize common context timeout.
		if errors.Is(err, context.DeadlineExceeded) {
			res.Error = "timeout"
		} else {
			res.Error = err.Error()
		}
		res.TotalMS = time.Since(start).Milliseconds()
		res.ConnectMS = connectDur.Milliseconds()
		res.TLSMS = tlsDur.Milliseconds()
		if !gotFirstByte.IsZero() {
			res.TTFBMS = gotFirstByte.Sub(start).Milliseconds()
		}
		return res
	}
	defer func() { _ = httpRes.Body.Close() }()

	body, _ := io.ReadAll(io.LimitReader(httpRes.Body, maxTraceBodyBytes))
	_, _ = io.Copy(io.Discard, httpRes.Body)
	res.Trace = parseTrace(string(body))
	res.Status = httpRes.StatusCode
	res.ConnectMS = connectDur.Milliseconds()
	res.TLSMS = tlsDur.Milliseconds()
	if !gotFirstByte.IsZero() {
		res.TTFBMS = gotFirstByte.Sub(start).Milliseconds()
	}
	res.TotalMS = time.Since(start).Milliseconds()

	if httpRes.StatusCode >= 200 && httpRes.StatusCode < 300 {
		res.OK = true
	} else {
		res.OK = false
		res.Error = fmt.Sprintf("http_status_%d", httpRes.StatusCode)
	}
	return res
}

// ProbeHTTPTrace probes https://<ip>/<path> with SNI/HostHeader.
// This is a convenience wrapper that calls probeOnce for backward compatibility.
func (p *Prober) ProbeHTTPTrace(ctx context.Context, ip netip.Addr) Result {
	return p.probeOnce(ctx, ip)
}

// ProbeHTTPTraceMulti performs multiple probes and returns the average of rounds after skipping the first N.
// This avoids the TCP/TLS handshake overhead in the first request and provides more stable latency measurements.
func (p *Prober) ProbeHTTPTraceMulti(ctx context.Context, ip netip.Addr) Result {
	defer p.client.CloseIdleConnections()
	rounds := p.cfg.Rounds
	if rounds <= 0 {
		rounds = 6
	}
	skipFirst := p.cfg.SkipFirst
	if skipFirst < 0 {
		skipFirst = 1
	}

	var results []Result
	for i := 0; i < rounds; i++ {
		r := p.probeOnce(ctx, ip)
		results = append(results, r)
		// If any round fails, return the failure immediately
		if !r.OK {
			return r
		}
	}

	// Skip the first N rounds (which include handshake overhead) and calculate average
	if len(results) <= skipFirst {
		// If we skipped all rounds, return the last one
		last := results[len(results)-1]
		last.Rounds = len(results)
		return last
	}

	validResults := results[skipFirst:]
	avg := calculateAverage(validResults, ip)
	avg.Rounds = len(results)
	return avg
}

// calculateAverage computes the average of multiple probe results.
func calculateAverage(results []Result, ip netip.Addr) Result {
	if len(results) == 0 {
		return Result{IP: ip, OK: false, Error: "no valid results"}
	}

	avg := Result{
		IP:   ip,
		OK:   true,
		When: results[0].When,
	}

	var totalConnectMS, totalTLSMS, totalTTFBMS, totalTotalMS int64
	var validConnect, validTLS, validTTFB int

	for _, r := range results {
		totalTotalMS += r.TotalMS
		if r.ConnectMS > 0 {
			totalConnectMS += r.ConnectMS
			validConnect++
		}
		if r.TLSMS > 0 {
			totalTLSMS += r.TLSMS
			validTLS++
		}
		if r.TTFBMS > 0 {
			totalTTFBMS += r.TTFBMS
			validTTFB++
		}
		// Use the status and trace from the last successful result
		avg.Status = r.Status
		avg.Trace = r.Trace
	}

	count := int64(len(results))
	avg.TotalMS = totalTotalMS / count

	if validConnect > 0 {
		avg.ConnectMS = totalConnectMS / int64(validConnect)
	}
	if validTLS > 0 {
		avg.TLSMS = totalTLSMS / int64(validTLS)
	}
	if validTTFB > 0 {
		avg.TTFBMS = totalTTFBMS / int64(validTTFB)
	}

	return avg
}

func parseTrace(s string) map[string]string {
	m := make(map[string]string)
	lines := strings.Split(s, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" {
			m[k] = v
		}
	}
	return m
}
