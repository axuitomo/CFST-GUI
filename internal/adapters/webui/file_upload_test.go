package webui

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
)

type eofRepeatReader struct {
	b         byte
	remaining int64
}

func (r *eofRepeatReader) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > r.remaining {
		n = r.remaining
	}
	for i := int64(0); i < n; i++ {
		p[i] = r.b
	}
	r.remaining -= n
	return int(n), nil
}

func TestWebUIFileUploadVerifiesHashDeduplicatesAndSanitizes(t *testing.T) {
	root := t.TempDir()
	setConfigHomeForTest(t, root)
	t.Setenv("CFST_GUI_PORTABLE_ROOT", root)
	t.Setenv("CFST_WEBUI_ALLOWED_ROOTS", "")
	app := NewApp()

	payload := []byte("1.1.1.1\n104.16.0.0/16\n")
	sum := sha256.Sum256(payload)
	hashHex := hex.EncodeToString(sum[:])

	doUpload := func(rawName, headerHash string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/files/upload?name="+rawName, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/octet-stream")
		if headerHash != "" {
			req.Header.Set(webUIUploadSHA256Header, headerHash)
		}
		rec := httptest.NewRecorder()
		app.handleWebUIFileUpload(rec, req)
		return rec
	}

	// Missing hash header must be rejected.
	if rec := doUpload("ips.txt", "", payload); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing hash status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}

	// Empty body must be rejected.
	emptySum := sha256.Sum256(nil)
	if rec := doUpload("empty.txt", hex.EncodeToString(emptySum[:]), nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty body status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}

	// Mismatched hash must fail with 422 and leave no stray files.
	wrongHash := strings.Repeat("0", 64)
	if rec := doUpload("bad.txt", wrongHash, payload); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("mismatch status = %d, want 422 (body=%s)", rec.Code, rec.Body.String())
	}
	importsDir := filepath.Join(app.Host().Core.StorageLayout().Root, "imports")
	if entries, err := os.ReadDir(importsDir); err == nil && len(entries) != 0 {
		t.Fatalf("expected clean imports dir after hash mismatch, found %d entries", len(entries))
	}

	// Valid upload with traversal-like filename sanitizes into importsDir.
	rec := doUpload("..%2F..%2Fips.txt", strings.ToUpper(hashHex), payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	var first webUIUploadResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &first); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !first.OK || !first.Verified || first.Deduplicated || first.SHA256 != hashHex || first.Size != int64(len(payload)) {
		t.Fatalf("unexpected upload response: %#v", first)
	}
	if !strings.HasPrefix(first.Path, importsDir) {
		t.Fatalf("uploaded path %q escaped imports dir %q", first.Path, importsDir)
	}
	saved, err := os.ReadFile(first.Path)
	if err != nil || !bytes.Equal(saved, payload) {
		t.Fatalf("saved bytes mismatch: err=%v saved=%q", err, saved)
	}
	// Returned host path must pass WebUI path validation and openWebUIAllowedPath.
	if err := validateWebUICommandPayloadPaths([]byte(`{"sources":[{"kind":"file","path":` + jsonString(first.Path) + `}]}`)); err != nil {
		t.Fatalf("returned host path failed command validation: %v", err)
	}
	opened, _, err := openWebUIAllowedPath(first.Path)
	if err != nil {
		t.Fatalf("returned host path failed openWebUIAllowedPath: %v", err)
	}
	opened.Close()

	// Re-uploading the exact same bytes deduplicates cleanly.
	rec2 := doUpload("ips.txt", hashHex, payload)
	if rec2.Code != http.StatusOK {
		t.Fatalf("re-upload status = %d, want 200 (body=%s)", rec2.Code, rec2.Body.String())
	}
	var second webUIUploadResponse
	if err := json.Unmarshal(rec2.Body.Bytes(), &second); err != nil {
		t.Fatalf("decode re-upload response: %v", err)
	}
	if !second.OK || !second.Verified || !second.Deduplicated || second.Path != first.Path {
		t.Fatalf("expected deduplicated same path: first=%#v second=%#v", first, second)
	}

	// Re-uploading the exact same bytes under a different filename also deduplicates.
	rec3 := doUpload("other-name.txt", hashHex, payload)
	if rec3.Code != http.StatusOK {
		t.Fatalf("cross-name re-upload status = %d, want 200 (body=%s)", rec3.Code, rec3.Body.String())
	}
	var third webUIUploadResponse
	if err := json.Unmarshal(rec3.Body.Bytes(), &third); err != nil {
		t.Fatalf("decode cross-name re-upload response: %v", err)
	}
	if !third.OK || !third.Verified || !third.Deduplicated || third.Path != first.Path || third.DisplayName != "other-name.txt" {
		t.Fatalf("expected cross-name dedup to first path: first=%#v third=%#v", first, third)
	}

	// Oversized upload must be rejected with 413 without leaving temp files.
	bigReq := httptest.NewRequest(http.MethodPost, "/api/files/upload?name=huge.txt", &eofRepeatReader{b: 'a', remaining: int64(contracts.MaxSourceContentBytes) + 1})
	bigReq.Header.Set("Content-Type", "application/octet-stream")
	bigReq.Header.Set(webUIUploadSHA256Header, hashHex)
	bigRec := httptest.NewRecorder()
	app.handleWebUIFileUpload(bigRec, bigReq)
	if bigRec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized status = %d, want 413 (body=%s)", bigRec.Code, bigRec.Body.String())
	}
}

func TestWebUIFileUploadRejectsSymlinkTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may require elevated privileges on Windows")
	}
	root := t.TempDir()
	setConfigHomeForTest(t, root)
	t.Setenv("CFST_GUI_PORTABLE_ROOT", root)
	app := NewApp()

	payload := []byte("1.0.0.1\n")
	sum := sha256.Sum256(payload)
	hashHex := hex.EncodeToString(sum[:])

	importsDir := filepath.Join(app.Host().Core.StorageLayout().Root, "imports")
	if err := os.MkdirAll(importsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside.txt")
	if err := os.WriteFile(outside, []byte("keep-me"), 0o600); err != nil {
		t.Fatal(err)
	}
	targetName := buildHashedImportFileName("sym.txt", hashHex)
	if err := os.Symlink(outside, filepath.Join(importsDir, targetName)); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/files/upload?name=sym.txt", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set(webUIUploadSHA256Header, hashHex)
	rec := httptest.NewRecorder()
	app.handleWebUIFileUpload(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("symlink status = %d, want 403 (body=%s)", rec.Code, rec.Body.String())
	}
	got, err := os.ReadFile(outside)
	if err != nil || string(got) != "keep-me" {
		t.Fatalf("outside target modified: err=%v got=%q", err, got)
	}
}
