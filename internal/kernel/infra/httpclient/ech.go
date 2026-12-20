package httpclient

import (
	"crypto/tls"
	"errors"
	"net/http"
	"sync"
)

// echRoundTripper attaches a host's ECHConfigList to its TLS handshakes. One
// transport per host is needed because an ECH config only applies to the name
// it was published for.
type echRoundTripper struct {
	opts     Options
	base     http.RoundTripper
	mu       sync.Mutex
	byHost   map[string]*http.Transport
	disabled map[string]bool
}

func newECHRoundTripper(opts Options, base http.RoundTripper) http.RoundTripper {
	return &echRoundTripper{
		opts:     opts,
		base:     base,
		byHost:   make(map[string]*http.Transport),
		disabled: make(map[string]bool),
	}
}

func (t *echRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	host := req.URL.Hostname()
	if req.URL.Scheme != "https" || host == "" {
		return t.base.RoundTrip(req)
	}
	t.mu.Lock()
	disabled := t.disabled[host]
	transport := t.byHost[host]
	t.mu.Unlock()
	if disabled {
		return t.base.RoundTrip(req)
	}
	if transport == nil {
		configList, err := t.opts.ECHConfig(req.Context(), host)
		if err != nil || len(configList) == 0 {
			return t.base.RoundTrip(req)
		}
		transport = t.transportForHost(host, configList)
	}
	res, err := transport.RoundTrip(req)
	if err != nil && echRetryable(err) {
		// The server rejected or ignored this config, or it rotated. Retry in
		// the clear once and stop offering ECH for this host.
		t.mu.Lock()
		t.disabled[host] = true
		if old := t.byHost[host]; old != nil {
			old.CloseIdleConnections()
			delete(t.byHost, host)
		}
		t.mu.Unlock()
		return t.base.RoundTrip(cloneRequestForRetry(req))
	}
	return res, err
}

// echRetryable reports whether an ECH attempt failed in a way a plain handshake
// might not. Servers that ignore or refuse the extension answer with a
// rejection, an alert, or the public-name certificate depending on their TLS
// stack, so all three count. Network failures are excluded: ECH is not the
// cause and an unreachable host must not be dialed twice.
func echRetryable(err error) bool {
	return asTLSFailure[*tls.ECHRejectionError](err) ||
		asTLSFailure[*tls.CertificateVerificationError](err) ||
		asTLSFailure[tls.AlertError](err) ||
		asTLSFailure[*tls.AlertError](err) ||
		asTLSFailure[tls.RecordHeaderError](err) ||
		asTLSFailure[*tls.RecordHeaderError](err)
}

func asTLSFailure[T error](err error) bool {
	var target T
	return errors.As(err, &target)
}

func (t *echRoundTripper) transportForHost(host string, configList []byte) *http.Transport {
	t.mu.Lock()
	defer t.mu.Unlock()
	if transport := t.byHost[host]; transport != nil {
		return transport
	}
	opts := t.opts
	opts.ECHConfig = nil
	tlsConfig := tlsConfigForProfile(opts.Profile, nil).Clone()
	// ECH configs rotate, so their sessions must not be shared with the plain
	// transport or with another host.
	tlsConfig.ClientSessionCache = tls.NewLRUClientSessionCache(64)
	tlsConfig.EncryptedClientHelloConfigList = append([]byte(nil), configList...)
	// A rejected ECH attempt only reveals SNI, which the plain retry would
	// reveal anyway. Accept the rejection so the retry is deterministic even
	// for hosts whose public-name certificate is not in the root store.
	tlsConfig.EncryptedClientHelloRejectionVerify = func(tls.ConnectionState) error { return nil }
	opts.tlsConfigOverride = tlsConfig
	transport := newTCPTransport(opts, true)
	t.byHost[host] = transport
	return transport
}

func (t *echRoundTripper) CloseIdleConnections() {
	t.mu.Lock()
	transports := make([]*http.Transport, 0, len(t.byHost))
	for _, transport := range t.byHost {
		transports = append(transports, transport)
	}
	t.mu.Unlock()
	for _, transport := range transports {
		transport.CloseIdleConnections()
	}
	if closer, ok := t.base.(closeIdleRoundTripper); ok {
		closer.CloseIdleConnections()
	}
}

func (t *echRoundTripper) Close() error {
	t.CloseIdleConnections()
	t.mu.Lock()
	t.byHost = make(map[string]*http.Transport)
	t.mu.Unlock()
	if closer, ok := t.base.(closeRoundTripper); ok {
		return closer.Close()
	}
	return nil
}
