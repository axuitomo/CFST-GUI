package httpclient

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestSameHostRedirectStopsCrossHostBeforeAuthLeak(t *testing.T) {
	var mu sync.Mutex
	leaked := false
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		leaked = leaked || r.Header.Get("X-API-Key") != "" || r.URL.Query().Get("Signature") != ""
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer evil.Close()

	sameHost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/next" {
			http.Redirect(w, r, "/next", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer sameHost.Close()

	crossHost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL+"/steal?Signature=x", http.StatusFound)
	}))
	defer crossHost.Close()

	client := NewClient(Options{CheckRedirect: SameHostRedirect, DisableProxy: true})
	req, _ := http.NewRequest(http.MethodGet, crossHost.URL, nil)
	req.Header.Set("X-API-Key", "secret")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302 not followed", res.StatusCode)
	}

	// Same-host redirect still works.
	res, err = client.Get(sameHost.URL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("same-host status = %d, want 200", res.StatusCode)
	}
	mu.Lock()
	defer mu.Unlock()
	if leaked {
		t.Fatal("credentials reached the cross-host target")
	}
}

func TestSameHostRedirectRejectsHTTPSDowngrade(t *testing.T) {
	orig, _ := http.NewRequest(http.MethodGet, "https://example.com/start", nil)
	next, _ := http.NewRequest(http.MethodGet, "http://example.com/downgrade", nil)
	if err := SameHostRedirect(next, []*http.Request{orig}); err != http.ErrUseLastResponse {
		t.Fatalf("err = %v, want http.ErrUseLastResponse", err)
	}
}
