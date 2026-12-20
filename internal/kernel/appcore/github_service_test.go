package appcore

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func TestServiceInvokeGitHubExportFromCSVAppliesSelectionAndTopN(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v3/repos/octo/demo/contents/"):
			http.NotFound(w, r)
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/v3/repos/octo/demo/contents/"):
			_, _ = w.Write([]byte(`{"content":{"html_url":"https://github.enterprise.local/octo/demo/blob/main/results/t-csv.csv"}}`))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	csvPath := filepath.Join(t.TempDir(), "result.csv")
	csv := "\xEF\xBB\xBFIP 地址,已发送,已接收,丢包率,TCP延迟(ms),平均速率(MB/s),最高速率(MB/s),地区码,追踪延迟(ms),输入源端口,测试端口\n1.1.1.1,4,4,0.00,12.34,56.78,78.90,HKG,34.56,8443,443\n2.2.2.2,4,4,0.00,20.00,10.00,20.00,LAX,40.00,8443,443\n"
	if err := os.WriteFile(csvPath, []byte(csv), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	service := NewService(ServiceOptions{Storage: StorageLayout{Root: t.TempDir()}})
	cfgSnapshot := map[string]any{
		"github": map[string]any{
			"api_base_url":  server.URL + "/api/v3/",
			"branch":        "main",
			"owner":         "octo",
			"path_template": "results/{task_id}.csv",
			"repo":          "demo",
			"token":         "pat-enterprise-secret",
			"top_n":         1,
		},
	}
	rawPayload, err := json.Marshal(map[string]any{
		"config":  cfgSnapshot,
		"path":    csvPath,
		"task_id": "t-csv",
	})
	if err != nil {
		t.Fatal(err)
	}
	result := service.Invoke("github.export", string(rawPayload))
	if !result.OK || result.Code != "GITHUB_EXPORT_OK" {
		t.Fatalf("github.export result = %#v", result)
	}
	data, _ := result.Data.(map[string]any)
	if written, ok := data["written_rows"].(int); !ok || written != 1 {
		t.Fatalf("written_rows = %v, want 1 after top_n selection", data["written_rows"])
	}
}
