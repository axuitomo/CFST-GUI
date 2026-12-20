package httpclient

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"golang.org/x/net/http/httpproxy"
)

type Protocol string

const (
	ProtocolAuto Protocol = "auto"
	ProtocolTCP  Protocol = "tcp"
	ProtocolH1   Protocol = "h1"
	ProtocolH2   Protocol = "h2"
	ProtocolH3   Protocol = "h3"
)

type Options struct {
	Protocol              Protocol
	Profile               httpcfg.Profile
	Timeout               time.Duration
	ResponseHeaderTimeout time.Duration
	TLSHandshakeTimeout   time.Duration
	ReadBufferSize        int
	DialContext           func(ctx context.Context, network, address string) (net.Conn, error)
	// Resolver resolves hostnames when the transport dials by name. Nil uses
	// the system resolver.
	Resolver func(ctx context.Context, host string) ([]net.IPAddr, error)
	// ECHConfig returns a serialized ECHConfigList for host. When set, https
	// requests try Encrypted Client Hello and fall back to a plain handshake
	// if the server rejects it or publishes no config. ECH requires TLS and
	// therefore only applies to TCP transports.
	ECHConfig    func(ctx context.Context, host string) ([]byte, error)
	DialAddress  string
	CapturedConn *net.Conn
	// DisableProxy turns off the system proxy. Only the IP pool stage (source
	// reading) may follow it, so every other caller leaves this set.
	DisableProxy bool
	// Proxy sets the proxy policy for TCP transports. When set it wins over
	// DisableProxy, so a caller can scope proxying to the env var it names.
	Proxy          func(*http.Request) (*url.URL, error)
	CheckRedirect  func(req *http.Request, via []*http.Request) error
	BlockLinkLocal bool

	// tlsConfigOverride replaces the shared profile config for one transport.
	// ECH uses it to attach a host-specific ECHConfigList.
	tlsConfigOverride *tls.Config
}

type closeIdleRoundTripper interface {
	CloseIdleConnections()
}

type closeRoundTripper interface {
	Close() error
}

func NormalizeProtocol(value string, fallback Protocol) Protocol {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		return fallback
	case "auto":
		return ProtocolAuto
	case "tcp":
		return ProtocolTCP
	case "h1", "h1.1", "http1", "http1.1", "http/1.1":
		return ProtocolH1
	case "h2", "http2", "http/2":
		return ProtocolH2
	case "h3", "http3", "http/3":
		return ProtocolH3
	default:
		return fallback
	}
}

func DefaultProtocolFromEnv() Protocol {
	return NormalizeProtocol(os.Getenv("CFST_HTTP_PROTOCOL"), ProtocolAuto)
}

func NewClient(opts Options) *http.Client {
	client := &http.Client{
		Transport: NewRoundTripper(opts),
		Timeout:   opts.Timeout,
	}
	if opts.CheckRedirect != nil {
		client.CheckRedirect = opts.CheckRedirect
	}
	return client
}

// Close releases a client built by NewClient. Unlike CloseIdleConnections it
// also closes transports that own sockets, such as the QUIC transport used when
// the HTTP protocol is auto or h3.
func Close(client *http.Client) {
	if client == nil {
		return
	}
	if closer, ok := client.Transport.(closeRoundTripper); ok {
		_ = closer.Close()
	}
	client.CloseIdleConnections()
}

func NewRoundTripper(opts Options) http.RoundTripper {
	protocol := opts.Protocol
	if protocol == "" {
		protocol = DefaultProtocolFromEnv()
	}
	var transport http.RoundTripper
	switch protocol {
	case ProtocolH1:
		transport = newTCPTransport(opts, false)
	case ProtocolH2:
		transport = newH2Transport(opts)
	case ProtocolH3:
		transport = newH3OnlyTransport(opts)
	case ProtocolTCP:
		transport = newTCPTransport(opts, true)
	default:
		if h3Unhealthy(time.Now()) {
			// H3 is known unreachable: skip the QUIC transport entirely instead of
			// paying a doomed handshake per probe.
			transport = newTCPTransport(opts, true)
		} else {
			transport = &fallbackRoundTripper{
				h3:    newH3OnlyTransport(opts),
				tcp:   newTCPTransport(opts, true),
				cache: h3FailureCache{until: make(map[string]time.Time)},
			}
		}
	}
	// ECH only wraps explicit TCP protocols. Auto and h3 keep their own
	// transports instead of being silently downgraded.
	if opts.ECHConfig != nil && protocol != ProtocolAuto && protocol != ProtocolH3 {
		transport = newECHRoundTripper(opts, transport)
	}
	return transport
}

func ApplyNoCache(req *http.Request) {
	req.Header.Set("Cache-Control", "no-store")
	req.Header.Set("Pragma", "no-cache")
}

// EnvProxy follows HTTPS_PROXY (plus HTTP_PROXY/NO_PROXY) only and ignores the
// Windows Internet Settings proxy, so a caller can opt into proxying without
// inheriting a machine-wide proxy. DoH uses it: a system proxy is often the
// hop that breaks the lookup.
func EnvProxy(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	return httpproxy.FromEnvironment().ProxyFunc()(req.URL)
}

// EnvFirstProxy prefers an explicitly configured HTTPS_PROXY over the system
// proxy, so a scoped env var wins on a machine that also runs a global proxy.
// With no HTTPS_PROXY set it behaves exactly like SystemProxy.
func EnvFirstProxy(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	cfg := httpproxy.FromEnvironment()
	if strings.TrimSpace(cfg.HTTPSProxy) != "" {
		return cfg.ProxyFunc()(req.URL)
	}
	return SystemProxy(req)
}

func DirectDialContext(ip *net.IPAddr, port int, profile httpcfg.Profile) func(ctx context.Context, network, address string) (net.Conn, error) {
	dialAddress := profile.DialAddress(ip, port)
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		if strings.TrimSpace(dialAddress) != "" {
			address = dialAddress
		}
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}
}
