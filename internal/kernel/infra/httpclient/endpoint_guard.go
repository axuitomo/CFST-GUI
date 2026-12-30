package httpclient

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"syscall"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

var awsIPv6MetadataIP = net.ParseIP("fd00:ec2::254")

// ValidateEndpointURL validates a user-configured HTTP(S) endpoint URL before
// issuing outbound requests. It rejects control characters, embedded userinfo,
// non-HTTP(S) schemes (or plain HTTP when allowHTTP is false), empty hosts,
// and cloud metadata / link-local / unspecified IP literals.
func ValidateEndpointURL(rawURL string, allowHTTP bool) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, errors.New(i18n.Text("请求地址不能为空", "Request URL cannot be empty"))
	}
	if hasControlOrWhitespace(trimmed) {
		return nil, errors.New(i18n.Text("请求地址不能包含空白或控制字符", "Request URL cannot contain whitespace or control characters"))
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.Text("请求地址无效", "Invalid request URL"), err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && (!allowHTTP || scheme != "http") {
		if allowHTTP {
			return nil, errors.New(i18n.Text("请求地址必须以 http:// 或 https:// 开头", "Request URL must start with http:// or https://"))
		}
		return nil, errors.New(i18n.Text("请求地址必须以 https:// 开头", "Request URL must start with https://"))
	}
	if parsed.User != nil {
		return nil, errors.New(i18n.Text("请求地址不能包含内嵌凭据", "Request URL cannot contain embedded credentials"))
	}
	host := parsed.Hostname()
	if host == "" {
		return nil, errors.New(i18n.Text("请求地址缺少有效主机名", "Request URL is missing a valid hostname"))
	}
	if IsDisallowedEndpointHost(host) {
		return nil, errors.New(i18n.Textf("请求地址不允许访问受限主机或链路本地地址：%s", "Request URL cannot access restricted or link-local host: %s", host))
	}
	parsed.Scheme = scheme
	return parsed, nil
}

// IsDisallowedEndpointHost reports whether host is a known cloud-metadata
// hostname or a disallowed IP literal (link-local, unspecified, or multicast).
func IsDisallowedEndpointHost(host string) bool {
	trimmed := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if trimmed == "" {
		return true
	}
	switch trimmed {
	case "metadata.google.internal", "metadata.goog", "metadata.azure.internal", "instance-data":
		return true
	}
	if ip := parseEndpointIP(trimmed); ip != nil {
		return IsDisallowedEndpointIP(ip)
	}
	return false
}

// IsDisallowedEndpointIP blocks link-local (including 169.254.169.254 metadata),
// AWS IPv6 metadata, unspecified, and multicast targets while keeping loopback
// and LAN addresses usable for local services and tests.
func IsDisallowedEndpointIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	return awsIPv6MetadataIP != nil && ip.Equal(awsIPv6MetadataIP)
}

func parseEndpointIP(raw string) net.IP {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		unmapped := addr.WithZone("").Unmap()
		return net.IP(unmapped.AsSlice())
	}
	return net.ParseIP(trimmed)
}

func hasControlOrWhitespace(value string) bool {
	for _, r := range value {
		if r <= 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// BlockDisallowedEndpointControl is a net.Dialer.Control hook that rejects
// connections to restricted or link-local endpoint IP addresses.
func BlockDisallowedEndpointControl(_ string, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	if ip := parseEndpointIP(host); ip != nil && IsDisallowedEndpointIP(ip) {
		return errors.New(i18n.Textf("拒绝访问受限或链路本地地址：%s", "Access to restricted or link-local address rejected: %s", host))
	}
	return nil
}

func wrapBlockLinkLocalDialContext(next func(ctx context.Context, network, address string) (net.Conn, error)) func(ctx context.Context, network, address string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		if err == nil && IsDisallowedEndpointHost(host) {
			return nil, errors.New(i18n.Textf("拒绝访问受限或链路本地地址：%s", "Access to restricted or link-local address rejected: %s", host))
		}
		return next(ctx, network, address)
	}
}
