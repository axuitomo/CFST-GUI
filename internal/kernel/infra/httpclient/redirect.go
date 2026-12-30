package httpclient

import (
	"net/http"
	"strings"
)

const maxRedirects = 10

// SameHostRedirect follows redirects only while they stay on the original host
// (and caps hops), so API credentials in headers or query strings are never
// forwarded to a different server.
func SameHostRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return http.ErrUseLastResponse
	}
	if len(via) == 0 {
		return nil
	}
	if !strings.EqualFold(req.URL.Host, via[0].URL.Host) {
		return http.ErrUseLastResponse
	}
	if strings.EqualFold(via[0].URL.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
		return http.ErrUseLastResponse
	}
	return nil
}
