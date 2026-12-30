package webui

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const (
	webUIUploadSHA256Header = "X-Content-SHA256"
	webUIUploadMaxStemRunes = 64
	webUIUploadHashPrefix   = 12
)

type webUIUploadResponse struct {
	OK           bool   `json:"ok"`
	Path         string `json:"path"`
	FileName     string `json:"file_name"`
	DisplayName  string `json:"display_name"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256"`
	Verified     bool   `json:"verified"`
	Deduplicated bool   `json:"deduplicated"`
}

// handleWebUIFileUpload streams a browser-selected source file into <storageRoot>/imports,
// verifies its SHA-256 against X-Content-SHA256, deduplicates identical content, and returns
// the resulting host/container disk path so sources stay kind="file" instead of inlining content.
func (a *App) handleWebUIFileUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := webUIOrigins.Check(r); err != nil {
		writeWebUIUploadError(w, http.StatusForbidden, "WEBUI_ORIGIN_FORBIDDEN", "cross-origin writes are not allowed")
		return
	}
	release, ok := a.acquireWebUIRequestSlot(w)
	if !ok {
		return
	}
	defer release()
	expectedHash, err := normalizeSHA256Hex(r.Header.Get(webUIUploadSHA256Header))
	if err != nil {
		writeWebUIUploadError(w, http.StatusBadRequest, "UPLOAD_HASH_REQUIRED", err.Error())
		return
	}
	displayName := sanitizeUploadDisplayName(r.URL.Query().Get("name"))
	if displayName == "" {
		displayName = sanitizeUploadDisplayName(r.Header.Get("X-File-Name"))
	}
	if displayName == "" {
		displayName = "source.txt"
	}

	importsDir := filepath.Join(a.Host().Core.StorageLayout().Root, "imports")
	if err := os.MkdirAll(importsDir, 0o755); err != nil {
		writeWebUIUploadError(w, http.StatusInternalServerError, "UPLOAD_STORAGE_ERROR", err.Error())
		return
	}
	root, err := os.OpenRoot(importsDir)
	if err != nil {
		writeWebUIUploadError(w, http.StatusInternalServerError, "UPLOAD_STORAGE_ERROR", err.Error())
		return
	}
	defer root.Close()

	defer r.Body.Close()
	tmpFile, err := os.CreateTemp(importsDir, ".upload-*.tmp")
	if err != nil {
		writeWebUIUploadError(w, http.StatusInternalServerError, "UPLOAD_STORAGE_ERROR", err.Error())
		return
	}
	tmpPath := tmpFile.Name()
	tmpClosed := false
	cleanupTmp := true
	defer func() {
		if !tmpClosed {
			_ = tmpFile.Close()
		}
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	const maxBytes = int64(contracts.MaxSourceContentBytes)
	hasher := sha256.New()
	setWebUIReadDeadline(w, webUIUploadReadTimeout)
	written, copyErr := io.Copy(io.MultiWriter(tmpFile, hasher), io.LimitReader(r.Body, maxBytes+1))
	if copyErr != nil {
		writeWebUIUploadError(w, http.StatusBadRequest, "UPLOAD_READ_FAILED", copyErr.Error())
		return
	}
	clearWebUIReadDeadline(w)
	if written > maxBytes {
		limitMiB := maxBytes / (1024 * 1024)
		writeWebUIUploadError(
			w,
			http.StatusRequestEntityTooLarge,
			"UPLOAD_FILE_TOO_LARGE",
			i18n.Textf("上传文件超过 %d MiB 上限。", "Uploaded file exceeds %d MiB limit.", limitMiB),
		)
		return
	}
	if written == 0 {
		writeWebUIUploadError(
			w,
			http.StatusBadRequest,
			"UPLOAD_FILE_EMPTY",
			i18n.Text("不能上传空文件。", "Cannot upload an empty file."),
		)
		return
	}

	actualHash := hex.EncodeToString(hasher.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(actualHash), []byte(expectedHash)) != 1 {
		writeWebUIJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"ok":              false,
			"code":            "UPLOAD_HASH_MISMATCH",
			"message":         i18n.Text("上传文件 SHA-256 校验失败，已丢弃临时文件。", "Uploaded file SHA-256 verification failed; temporary file discarded."),
			"expected_sha256": expectedHash,
			"actual_sha256":   actualHash,
		})
		return
	}

	if err := tmpFile.Sync(); err != nil {
		writeWebUIUploadError(w, http.StatusInternalServerError, "UPLOAD_STORAGE_ERROR", err.Error())
		return
	}
	if err := tmpFile.Close(); err != nil {
		writeWebUIUploadError(w, http.StatusInternalServerError, "UPLOAD_STORAGE_ERROR", err.Error())
		return
	}
	tmpClosed = true

	targetName := buildHashedImportFileName(displayName, actualHash)
	targetPath := filepath.Join(importsDir, targetName)
	deduplicated := false

	if info, statErr := root.Lstat(targetName); statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			writeWebUIUploadError(
				w,
				http.StatusForbidden,
				"UPLOAD_TARGET_UNSAFE",
				i18n.Text("目标文件路径不安全，拒绝覆盖符号链接。", "Target path is unsafe; refusing to overwrite symlink."),
			)
			return
		}
		if info.IsDir() {
			writeWebUIUploadError(
				w,
				http.StatusConflict,
				"UPLOAD_TARGET_CONFLICT",
				i18n.Text("目标路径已存在同名目录。", "A directory already exists at the target path."),
			)
			return
		}
		if existingHash, existingSize, hashErr := hashFileInRoot(root, targetName); hashErr == nil && existingSize == written && subtle.ConstantTimeCompare([]byte(existingHash), []byte(actualHash)) == 1 {
			deduplicated = true
			// Refresh mtime so a freshly re-uploaded file gets a full cleanup grace window before config save.
			now := time.Now()
			_ = root.Chtimes(targetName, now, now)
		}
	}

	if !deduplicated {
		if existingName, ok := findExistingImportByHash(root, actualHash, written); ok {
			targetName = existingName
			targetPath = filepath.Join(importsDir, targetName)
			deduplicated = true
			now := time.Now()
			_ = root.Chtimes(targetName, now, now)
		}
	}

	if !deduplicated {
		if err := root.Rename(filepath.Base(tmpPath), targetName); err != nil {
			writeWebUIUploadError(w, http.StatusInternalServerError, "UPLOAD_STORAGE_ERROR", err.Error())
			return
		}
		cleanupTmp = false
		verifiedHash, verifiedSize, verifyErr := hashFileInRoot(root, targetName)
		if verifyErr != nil || verifiedSize != written || subtle.ConstantTimeCompare([]byte(verifiedHash), []byte(actualHash)) != 1 {
			_ = root.Remove(targetName)
			writeWebUIUploadError(
				w,
				http.StatusInternalServerError,
				"UPLOAD_VERIFY_FAILED",
				i18n.Text("落盘后 SHA-256 复核失败，已移除文件。", "Post-write SHA-256 verification failed; file removed."),
			)
			return
		}
	}

	absPath, err := filepath.Abs(filepath.Clean(targetPath))
	if err != nil {
		absPath = filepath.Clean(targetPath)
	}
	writeWebUIJSON(w, http.StatusOK, webUIUploadResponse{
		OK:           true,
		Path:         absPath,
		FileName:     targetName,
		DisplayName:  displayName,
		Size:         written,
		SHA256:       actualHash,
		Verified:     true,
		Deduplicated: deduplicated,
	})
}

func normalizeSHA256Hex(raw string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return "", errors.New(i18n.Text("缺少 X-Content-SHA256 校验头。", "Missing X-Content-SHA256 header."))
	}
	if len(trimmed) != sha256.Size*2 {
		return "", errors.New(i18n.Text("X-Content-SHA256 格式无效，应为 64 位十六进制字符串。", "Invalid X-Content-SHA256 format; expected 64 hex characters."))
	}
	if _, err := hex.DecodeString(trimmed); err != nil {
		return "", errors.New(i18n.Text("X-Content-SHA256 格式无效，包含非十六进制字符。", "Invalid X-Content-SHA256 format; contains non-hex characters."))
	}
	return trimmed, nil
}

func sanitizeUploadDisplayName(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	normalized := strings.ReplaceAll(trimmed, "\\", "/")
	base := strings.TrimSpace(filepath.Base(normalized))
	if base == "" || base == "." || base == ".." || base == "/" {
		return ""
	}
	var b strings.Builder
	for _, r := range base {
		switch {
		case unicode.IsControl(r):
		case strings.ContainsRune(`<>:"/\|?*`, r):
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	cleaned := strings.Trim(b.String(), ". ")
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return ""
	}
	return cleaned
}

func buildHashedImportFileName(displayName, sha256Hex string) string {
	ext := strings.ToLower(filepath.Ext(displayName))
	if len(ext) > 12 {
		ext = ""
	}
	stem := strings.TrimSuffix(displayName, filepath.Ext(displayName))
	stem = strings.TrimSpace(stem)
	stemRunes := []rune(stem)
	if len(stemRunes) > webUIUploadMaxStemRunes {
		stem = string(stemRunes[:webUIUploadMaxStemRunes])
	}
	stem = strings.Trim(stem, ".-_ ")
	if stem == "" {
		stem = "source"
	}
	prefix := sha256Hex
	if len(prefix) > webUIUploadHashPrefix {
		prefix = prefix[:webUIUploadHashPrefix]
	}
	return fmt.Sprintf("%s-%s%s", stem, prefix, ext)
}

func findExistingImportByHash(root *os.Root, fullHash string, size int64) (string, bool) {
	prefix := fullHash
	if len(prefix) > webUIUploadHashPrefix {
		prefix = prefix[:webUIUploadHashPrefix]
	}
	suffix := "-" + prefix
	dir, err := root.Open(".")
	if err != nil {
		return "", false
	}
	entries, err := dir.ReadDir(-1)
	_ = dir.Close()
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".upload-") {
			continue
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if !strings.HasSuffix(stem, suffix) {
			continue
		}
		info, statErr := root.Lstat(name)
		if statErr != nil || !info.Mode().IsRegular() || info.Size() != size {
			continue
		}
		existingHash, existingSize, hashErr := hashFileInRoot(root, name)
		if hashErr == nil && existingSize == size && subtle.ConstantTimeCompare([]byte(existingHash), []byte(fullHash)) == 1 {
			return name, true
		}
	}
	return "", false
}

func hashFileInRoot(root *os.Root, name string) (string, int64, error) {
	file, err := root.Open(name)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	hasher := sha256.New()
	size, err := io.Copy(hasher, file)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hasher.Sum(nil)), size, nil
}

func writeWebUIUploadError(w http.ResponseWriter, status int, code, message string) {
	writeWebUIJSON(w, status, map[string]any{
		"ok":      false,
		"code":    code,
		"message": message,
	})
}
