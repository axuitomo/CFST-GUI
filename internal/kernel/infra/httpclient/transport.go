package httpclient

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
)

// tlsConfigCache holds one config per profile/ALPN pair. Each config owns its
// session cache because the resume cache is keyed by server name only, so a
// shared cache would let a session built with InsecureSkipVerify be resumed by a
// profile that verifies certificates.
var tlsConfigCache struct {
	mu      sync.Mutex
	configs map[string]*tls.Config
}

func newTCPTransport(opts Options, forceHTTP2 bool) *http.Transport {
	// The TLS config is shared, so the ALPN set is selected here instead of
	// being mutated afterwards.
	nextProtos := []string{"http/1.1"}
	if forceHTTP2 {
		nextProtos = nil
	}
	tlsConfig := opts.tlsConfigOverride
	if tlsConfig == nil {
		// Clone keeps the shared ClientSessionCache warm while giving each
		// http.Transport its own NextProtos slice for net/http's HTTP/2 setup.
		tlsConfig = tlsConfigForProfile(opts.Profile, nextProtos).Clone()
	}
	transport := &http.Transport{
		DialContext:           dialContextForOptions(opts),
		ForceAttemptHTTP2:     forceHTTP2,
		MaxIdleConns:          1024,
		MaxIdleConnsPerHost:   256,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   durationOrDefault(opts.TLSHandshakeTimeout, 10*time.Second),
		ResponseHeaderTimeout: opts.ResponseHeaderTimeout,
		ExpectContinueTimeout: 1 * time.Second,
		ReadBufferSize:        opts.ReadBufferSize,
		TLSClientConfig:       tlsConfig,
	}
	switch {
	case opts.Proxy != nil:
		transport.Proxy = opts.Proxy
	case !opts.DisableProxy:
		transport.Proxy = SystemProxy
	}
	return transport
}

func newH2Transport(opts Options) *schemeGuardTransport {
	tlsConfig := tlsConfigForProfile(opts.Profile, []string{"h2"})
	dialContext := dialContextForOptions(opts)
	tlsHandshakeTimeout := durationOrDefault(opts.TLSHandshakeTimeout, 10*time.Second)
	return &schemeGuardTransport{
		requiredScheme: "https",
		protocol:       ProtocolH2,
		next: &http.Transport{
			// http.Transport would otherwise broaden ALPN to h2,http/1.1 and silently
			// downgrade an explicit h2 request, so the handshake rejects non-h2 peers.
			DialTLSContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				conn, err := dialContext(ctx, network, address)
				if err != nil {
					return nil, err
				}
				handshakeCtx, cancel := context.WithTimeout(ctx, tlsHandshakeTimeout)
				defer cancel()
				tlsConn := tls.Client(conn, tlsConfig)
				if err := tlsConn.HandshakeContext(handshakeCtx); err != nil {
					_ = conn.Close()
					return nil, err
				}
				if tlsConn.ConnectionState().NegotiatedProtocol != "h2" {
					_ = conn.Close()
					return nil, errors.New("h2 requires an HTTP/2 server")
				}
				return tlsConn, nil
			},
			// Proxy is intentionally unset: the previous http2.Transport ignored
			// proxies too, so DisableProxy stays a no-op on this path.
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          1024,
			MaxIdleConnsPerHost:   256,
			IdleConnTimeout:       30 * time.Second,
			ResponseHeaderTimeout: opts.ResponseHeaderTimeout,
			ExpectContinueTimeout: 1 * time.Second,
			ReadBufferSize:        opts.ReadBufferSize,
		},
	}
}

func newH3OnlyTransport(opts Options) *schemeGuardTransport {
	dialAddress := strings.TrimSpace(opts.DialAddress)
	return &schemeGuardTransport{
		requiredScheme: "https",
		protocol:       ProtocolH3,
		next: &http3.Transport{
			TLSClientConfig: tlsConfigForProfile(opts.Profile, []string{"h3"}),
			QUICConfig: &quic.Config{
				HandshakeIdleTimeout: durationOrDefault(opts.TLSHandshakeTimeout, 10*time.Second),
				MaxIdleTimeout:       30 * time.Second,
			},
			Dial: func(ctx context.Context, address string, tlsCfg *tls.Config, cfg *quic.Config) (*quic.Conn, error) {
				if dialAddress == "" && !opts.BlockLinkLocal && opts.Resolver == nil {
					return quic.DialAddrEarly(ctx, address, tlsCfg, cfg)
				}
				target := dialAddress
				if target == "" {
					target = address
				}
				udpAddr, err := resolveH3UDPAddr(ctx, target, opts)
				if err != nil {
					return nil, err
				}
				tlsConf := tlsCfg.Clone()
				if tlsConf.ServerName == "" {
					if origHost, _, splitErr := net.SplitHostPort(address); splitErr == nil {
						tlsConf.ServerName = origHost
					}
				}
				conn, err := net.ListenUDP("udp", nil)
				if err != nil {
					return nil, err
				}
				quicConn, err := quic.DialEarly(ctx, conn, udpAddr, tlsConf, cfg)
				if err != nil {
					_ = conn.Close()
					return nil, err
				}
				return quicConn, nil
			},
		},
	}
}

func resolveH3UDPAddr(ctx context.Context, target string, opts Options) (*net.UDPAddr, error) {
	host, portStr, err := net.SplitHostPort(target)
	if err != nil {
		return nil, err
	}
	if opts.BlockLinkLocal && IsDisallowedEndpointHost(host) {
		return nil, errors.New(i18n.Textf("拒绝访问受限或链路本地地址：%s", "Access to restricted or link-local address rejected: %s", host))
	}
	port, err := net.LookupPort("udp", portStr)
	if err != nil {
		return nil, err
	}
	if parsed, parseErr := netip.ParseAddr(host); parseErr == nil {
		unmapped := parsed.WithZone("").Unmap()
		ip := net.IP(unmapped.AsSlice())
		if opts.BlockLinkLocal && IsDisallowedEndpointIP(ip) {
			return nil, errors.New(i18n.Textf("拒绝访问受限或链路本地地址：%s", "Access to restricted or link-local address rejected: %s", host))
		}
		return &net.UDPAddr{IP: ip, Port: port, Zone: parsed.Zone()}, nil
	}
	lookup := opts.Resolver
	if lookup == nil {
		lookup = net.DefaultResolver.LookupIPAddr
	}
	addrs, err := lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(addrs) == 0 {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	for _, addr := range addrs {
		if opts.BlockLinkLocal && IsDisallowedEndpointIP(addr.IP) {
			return nil, errors.New(i18n.Textf("拒绝访问受限或链路本地地址：%s", "Access to restricted or link-local address rejected: %s", addr.IP.String()))
		}
	}
	return &net.UDPAddr{IP: addrs[0].IP, Port: port, Zone: addrs[0].Zone}, nil
}

type schemeGuardTransport struct {
	requiredScheme string
	protocol       Protocol
	next           http.RoundTripper
}

func (t *schemeGuardTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.requiredScheme != "" && (req == nil || req.URL == nil || !strings.EqualFold(req.URL.Scheme, t.requiredScheme)) {
		return nil, errors.New(string(t.protocol) + " requires " + t.requiredScheme)
	}
	return t.next.RoundTrip(req)
}

func (t *schemeGuardTransport) CloseIdleConnections() {
	if closer, ok := t.next.(closeIdleRoundTripper); ok {
		closer.CloseIdleConnections()
	}
}

func (t *schemeGuardTransport) Close() error {
	if closer, ok := t.next.(closeRoundTripper); ok {
		return closer.Close()
	}
	return nil
}
