package appcore

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServiceInvokeGitHubTestAndExportSupportCustomAPIBaseURL(t *testing.T) {
	var seenPutPath string
	var seenRepoCheck bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/repos/octo/demo":
			seenRepoCheck = true
			_, _ = w.Write([]byte(`{"full_name":"octo/demo"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/repos/octo/demo/branches/main":
			_, _ = w.Write([]byte(`{"name":"main"}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v3/repos/octo/demo/contents/"):
			http.NotFound(w, r)
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/v3/repos/octo/demo/contents/"):
			seenPutPath = r.URL.Path
			_, _ = w.Write([]byte(`{"content":{"html_url":"https://github.enterprise.local/octo/demo/blob/main/results/r.csv"}}`))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	service := NewService(ServiceOptions{Storage: StorageLayout{Root: t.TempDir()}})
	cfgSnapshot := map[string]any{
		"github": map[string]any{
			"api_base_url":  server.URL + "/api/v3/",
			"branch":        "main",
			"owner":         "octo",
			"path_template": "results/{task_id}.csv",
			"repo":          "demo",
			"token":         "pat-enterprise-secret",
		},
	}

	rawTestPayload, err := json.Marshal(map[string]any{"config": cfgSnapshot})
	if err != nil {
		t.Fatal(err)
	}
	testRes := service.Invoke("github.test", string(rawTestPayload))
	if !testRes.OK || testRes.Code != "GITHUB_EXPORT_TEST_OK" || !seenRepoCheck {
		t.Fatalf("github.test result = %#v, seenRepoCheck=%v", testRes, seenRepoCheck)
	}

	rawExportPayload, err := json.Marshal(map[string]any{
		"config":  cfgSnapshot,
		"task_id": "t-ent",
		"results": []map[string]any{
			{"address": "1.1.1.1", "colo": "HKG", "download_mbps": 25.0, "export_status": "exported", "source_port": 443, "test_port": 443},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	exportRes := service.Invoke("github.export", string(rawExportPayload))
	if !exportRes.OK || exportRes.Code != "GITHUB_EXPORT_OK" {
		t.Fatalf("github.export result = %#v", exportRes)
	}
	if seenPutPath != "/api/v3/repos/octo/demo/contents/results/t-ent.csv" {
		t.Fatalf("PUT path = %q, want custom /api/v3 contents path", seenPutPath)
	}
}
