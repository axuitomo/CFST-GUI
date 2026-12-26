package archivecore

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestZipSingleFileAndParseConfigArchive(t *testing.T) {
	body := map[string]any{"config_snapshot": map[string]any{"probe": map[string]any{"tcp_port": 443}}}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	archive, err := ZipSingleFile(ConfigArchiveEntryName, raw, time.Date(2026, 5, 9, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("ZipSingleFile returned error: %v", err)
	}
	parsed, err := ParseConfigArchive(archive)
	if err != nil {
		t.Fatalf("ParseConfigArchive returned error: %v", err)
	}
	if _, ok := parsed["config_snapshot"]; !ok {
		t.Fatalf("parsed = %#v, want config_snapshot", parsed)
	}
}

func TestParseConfigArchiveAcceptsJSONAndFallbackEntry(t *testing.T) {
	parsed, err := ParseConfigArchive([]byte(`{"schema_version":"test"}`))
	if err != nil {
		t.Fatalf("ParseConfigArchive JSON returned error: %v", err)
	}
	if parsed["schema_version"] != "test" {
		t.Fatalf("parsed = %#v", parsed)
	}

	buffer := bytes.NewBuffer(nil)
	writer := zip.NewWriter(buffer)
	entry, err := writer.Create("fallback.json")
	if err != nil {
		t.Fatalf("create fallback entry: %v", err)
	}
	if _, err := entry.Write([]byte(`{"fallback":true}`)); err != nil {
		t.Fatalf("write fallback entry: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	parsed, err = ParseConfigArchive(buffer.Bytes())
	if err != nil {
		t.Fatalf("ParseConfigArchive fallback returned error: %v", err)
	}
	if parsed["fallback"] != true {
		t.Fatalf("parsed = %#v, want fallback true", parsed)
	}
}

func TestParseConfigArchiveRejectsOversizedInputAndExpandedJSON(t *testing.T) {
	if _, err := ParseConfigArchive(make([]byte, MaxConfigArchiveBytes+1)); err == nil {
		t.Fatal("oversized archive returned nil error")
	}

	buffer := bytes.NewBuffer(nil)
	writer := zip.NewWriter(buffer)
	entry, err := writer.Create(ConfigArchiveEntryName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte(`{"value":"` + strings.Repeat("a", MaxConfigArchiveJSONBytes) + `"}`)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseConfigArchive(buffer.Bytes()); err == nil {
		t.Fatal("oversized expanded JSON returned nil error")
	}
}

func TestArchivePayloadBytesSupportsBase64ContentAndPath(t *testing.T) {
	raw, name, err := ArchivePayloadBytes(map[string]any{
		"content_base64": base64.StdEncoding.EncodeToString([]byte(`{"a":1}`)),
	})
	if err != nil {
		t.Fatalf("ArchivePayloadBytes base64 returned error: %v", err)
	}
	if string(raw) != `{"a":1}` || name != DefaultConfigArchiveName {
		t.Fatalf("raw=%q name=%q", string(raw), name)
	}

	raw, name, err = ArchivePayloadBytes(map[string]any{"content": `{"b":2}`})
	if err != nil {
		t.Fatalf("ArchivePayloadBytes content returned error: %v", err)
	}
	if string(raw) != `{"b":2}` || name != ConfigArchiveEntryName {
		t.Fatalf("raw=%q name=%q", string(raw), name)
	}

	targetPath := filepath.Join(t.TempDir(), "config.zip")
	if err := os.WriteFile(targetPath, []byte("zip-bytes"), 0o600); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	raw, name, err = ArchivePayloadBytes(map[string]any{"path": targetPath})
	if err != nil {
		t.Fatalf("ArchivePayloadBytes path returned error: %v", err)
	}
	if string(raw) != "zip-bytes" || name != "config.zip" {
		t.Fatalf("raw=%q name=%q", string(raw), name)
	}

	if _, _, err := ArchivePayloadBytes(map[string]any{"path": "content://config.zip"}); err == nil {
		t.Fatal("ArchivePayloadBytes content URI returned nil error, want unsupported path error")
	}
	if _, _, err := ArchivePayloadBytes(map[string]any{"content": strings.Repeat("x", MaxConfigArchiveJSONBytes+1)}); err == nil {
		t.Fatal("ArchivePayloadBytes oversized content returned nil error, want JSON size limit error")
	}
}

func TestWebDAVConfigTargetURLRequestAndErrors(t *testing.T) {
	cfg, err := ParseWebDAVConfig(map[string]any{
		"password":        "pass",
		"remote_path":     "backups/cfst.zip",
		"server_url":      "https://example.com/dav/root",
		"timeout_seconds": 0,
		"username":        "user",
	})
	if err != nil {
		t.Fatalf("ParseWebDAVConfig returned error: %v", err)
	}
	if cfg.TimeoutSeconds != DefaultWebDAVTimeoutSeconds || cfg.RemotePath != "backups/cfst.zip" {
		t.Fatalf("cfg = %#v", cfg)
	}
	targetURL, err := WebDAVTargetURL(cfg)
	if err != nil {
		t.Fatalf("WebDAVTargetURL returned error: %v", err)
	}
	if targetURL != "https://example.com/dav/root/backups/cfst.zip" {
		t.Fatalf("targetURL = %q", targetURL)
	}

	var sawAuth bool
	var sawUserAgent bool
	var sawContentType bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		sawAuth = user == "user" && pass == "pass"
		sawUserAgent = r.Header.Get("User-Agent") == "CFST-GUI/test"
		sawContentType = r.Header.Get("Content-Type") == "application/zip"
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("created"))
	}))
	defer server.Close()
	cfg.ServerURL = server.URL
	targetURL, err = WebDAVTargetURL(cfg)
	if err != nil {
		t.Fatalf("WebDAVTargetURL test server returned error: %v", err)
	}
	status, body, err := WebDAVRequest(context.TODO(), cfg, http.MethodPut, targetURL, []byte("archive"), "CFST-GUI/test")
	if err != nil {
		t.Fatalf("WebDAVRequest returned error: %v", err)
	}
	if status != http.StatusCreated || string(body) != "created" || !sawAuth || !sawUserAgent || !sawContentType {
		t.Fatalf("status=%d body=%q auth=%v ua=%v contentType=%v", status, string(body), sawAuth, sawUserAgent, sawContentType)
	}

	message := WebDAVHTTPErrorMessage("WebDAV 备份失败", 500, []byte(strings.Repeat("x", 300)))
	if !strings.Contains(message, "HTTP 500") || len(message) > 280 {
		t.Fatalf("message = %q", message)
	}
}

func TestParseWebDAVConfigRejectsAbsoluteRemotePath(t *testing.T) {
	_, err := ParseWebDAVConfig(map[string]any{
		"remote_path": "https://attacker.example/loot.zip",
		"server_url":  "https://example.com/dav/root",
	})
	if err == nil || !strings.Contains(err.Error(), "必须是相对路径") {
		t.Fatalf("ParseWebDAVConfig error = %v, want relative path error", err)
	}
}

func TestWebDAVTargetURLRejectsAbsoluteRemotePath(t *testing.T) {
	_, err := WebDAVTargetURL(WebDAVConfig{
		RemotePath: "https://attacker.example/loot.zip",
		ServerURL:  "https://example.com/dav/root",
	})
	if err == nil || !strings.Contains(err.Error(), "必须是相对路径") {
		t.Fatalf("WebDAVTargetURL error = %v, want relative path error", err)
	}
}

func TestSetWebDAVTimestampAndSensitiveWarnings(t *testing.T) {
	snapshot := map[string]any{}
	SetWebDAVTimestamp(snapshot, "last_backup_at", "2026-05-09T12:00:00Z")
	backup, ok := snapshot["backup"].(map[string]any)
	if !ok {
		t.Fatalf("snapshot = %#v, want backup map", snapshot)
	}
	webdav, ok := backup["webdav"].(map[string]any)
	if !ok || webdav["last_backup_at"] != "2026-05-09T12:00:00Z" {
		t.Fatalf("webdav = %#v", webdav)
	}
	if got := SensitiveArchiveWarnings(); len(got) != 1 || !strings.Contains(got[0], "Cloudflare") || !strings.Contains(got[0], "WebDAV") || !strings.Contains(got[0], "Email") {
		t.Fatalf("warnings = %#v", got)
	}
}

func TestWebDAVClientDoesNotFollowSystemProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://proxy.invalid:3128")
	client := webDAVHTTPClient(time.Second)
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport = %T, want *http.Transport", client.Transport)
	}
	if transport.Proxy != nil {
		t.Fatal("Proxy is set, want a direct WebDAV client")
	}
}

func TestWebDAVRejectsDisallowedURLAndPathTraversal(t *testing.T) {
	for _, serverURL := range []string{
		"http://169.254.169.254/dav",
		"https://user:pass@example.com/dav",
		"https://metadata.google.internal/dav",
	} {
		if _, err := WebDAVTargetURL(WebDAVConfig{ServerURL: serverURL, RemotePath: "backup.zip"}); err == nil {
			t.Fatalf("WebDAVTargetURL(%q) = nil, want error", serverURL)
		}
		if _, _, err := WebDAVRequest(context.Background(), WebDAVConfig{TimeoutSeconds: 1}, http.MethodHead, serverURL+"/backup.zip", nil, "CFST-GUI/test"); err == nil {
			t.Fatalf("WebDAVRequest(%q) = nil, want error", serverURL)
		}
	}
	if _, err := WebDAVTargetURL(WebDAVConfig{ServerURL: "https://example.com/dav", RemotePath: "../escape.zip"}); err == nil {
		t.Fatal("WebDAVTargetURL accepted .. traversal path")
	}
}

func TestWebDAVRequestCapsErrorBodyAndRejectsOversizedGet(t *testing.T) {
	errorServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write(bytes.Repeat([]byte("e"), MaxWebDAVErrorBodyBytes+1024))
	}))
	defer errorServer.Close()

	status, body, err := WebDAVRequest(context.Background(), WebDAVConfig{TimeoutSeconds: 5}, http.MethodPut, errorServer.URL+"/config.zip", []byte("x"), "CFST-GUI/test")
	if err != nil {
		t.Fatalf("WebDAVRequest PUT returned error: %v", err)
	}
	if status != http.StatusInternalServerError || len(body) != MaxWebDAVErrorBodyBytes {
		t.Fatalf("status=%d len(body)=%d, want 500 and %d", status, len(body), MaxWebDAVErrorBodyBytes)
	}

	oversizedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		chunk := bytes.Repeat([]byte("z"), 1024*1024)
		for range 33 {
			_, _ = w.Write(chunk)
		}
	}))
	defer oversizedServer.Close()

	if _, _, err := WebDAVRequest(context.Background(), WebDAVConfig{TimeoutSeconds: 10}, http.MethodGet, oversizedServer.URL+"/config.zip", nil, "CFST-GUI/test"); err == nil {
		t.Fatal("WebDAVRequest GET accepted oversized archive")
	}
}
