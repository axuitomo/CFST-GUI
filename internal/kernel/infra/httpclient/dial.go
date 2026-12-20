package httpclient

import (
	"context"
	"crypto/tls"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
)

func dialContextForOptions(opts Options) func(ctx context.Context, network, address string) (net.Conn, error) {
	dialContext := opts.DialContext
	if dialContext == nil {
		dialer := &net.Dialer{
			Timeout:   durationOrDefault(opts.TLSHandshakeTimeout, 10*time.Second),
			KeepAlive: 30 * time.Second,
		}
		if opts.BlockLinkLocal {
			dialer.Control = blockDisallowedEndpointControl
		}
		dialContext = dialer.DialContext
	}
	if opts.BlockLinkLocal {
		dialContext = wrapBlockLinkLocalDialContext(dialContext)
	}
	if opts.Resolver != nil {
		dialContext = resolverDialContext(dialContext, opts.Resolver)
	}
	if opts.CapturedConn == nil {
		return dialContext
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := dialContext(ctx, network, address)
		if err == nil && conn != nil {
			*opts.CapturedConn = conn
		}
		return conn, err
	}
}

// resolverDialContext resolves the host with lookup, then dials the resolved
// addresses in order. IPv4 is tried before IPv6 so a blackholed IPv6 path does
// not consume the whole dial budget before the working address is reached.
func resolverDialContext(next func(ctx context.Context, network, address string) (net.Conn, error), lookup func(ctx context.Context, host string) ([]net.IPAddr, error)) func(ctx context.Context, network, address string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil || parseEndpointIP(host) != nil {
			return next(ctx, network, address)
		}
		addrs, err := lookup(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(addrs) == 0 {
			return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
		}
		var lastErr error
		for _, addr := range addrs {
			conn, err := next(ctx, network, net.JoinHostPort(addr.IP.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		return nil, lastErr
	}
}

// tlsConfigForProfile returns a shared config per profile/ALPN pair. Sharing it
// keeps a warm session cache for the whole process instead of a fresh, empty cache
// per probe client. The session cache is per config, so a lenient profile cannot
// hand a resumed session to a verifying one.
func tlsConfigForProfile(profile httpcfg.Profile, nextProtos []string) *tls.Config {
	key := strconv.FormatBool(profile.InsecureSkipVerify) + "|" + profile.SNI + "|" + strings.Join(nextProtos, ",")
	tlsConfigCache.mu.Lock()
	defer tlsConfigCache.mu.Unlock()
	if cfg, ok := tlsConfigCache.configs[key]; ok {
		return cfg
	}
	cfg := &tls.Config{
		InsecureSkipVerify: profile.InsecureSkipVerify,
		ClientSessionCache: tls.NewLRUClientSessionCache(512),
	}
	if profile.HasCustomSNI() {
		cfg.ServerName = profile.SNI
	}
	if len(nextProtos) > 0 {
		cfg.NextProtos = nextProtos
	}
	if tlsConfigCache.configs == nil {
		tlsConfigCache.configs = make(map[string]*tls.Config)
	}
	tlsConfigCache.configs[key] = cfg
	return cfg
}

func durationOrDefault(value, fallback time.Duration) time.Duration {
	if value > 0 {
		return value
	}
	return fallback
}
