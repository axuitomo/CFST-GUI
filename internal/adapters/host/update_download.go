package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/github/githubdownload"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/updatecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

type UpdateDownloadProgress struct {
	BytesRead  int64
	TotalBytes int64
	Percent    int
}

const (
	updateProgressThrottle = 100 * time.Millisecond
	updateTempMaxAge       = time.Hour
	updatePackageMaxAge    = 24 * time.Hour
)

// maxUpdateDownloadBytes caps downloaded update packages (matches archive per-file limit).
// Kept as a var so tests can override it.
var maxUpdateDownloadBytes int64 = 512 << 20

// cleanupStaleUpdateFiles removes orphaned temp/staging artifacts (>1h) and expired packages (>24h)
// from the app-managed updates directory. Never pass a user-selected directory.
func cleanupStaleUpdateFiles(updatesDir string, now time.Time) {
	entries, err := os.ReadDir(updatesDir)
	if err != nil {
		return
	}
	tempCutoff := now.Add(-updateTempMaxAge)
	packageCutoff := now.Add(-updatePackageMaxAge)
	for _, entry := range entries {
		name := entry.Name()
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		isTemp := strings.HasSuffix(strings.ToLower(name), ".part") ||
			strings.HasPrefix(name, "cfst-gui-update-") ||
			strings.HasPrefix(name, "cfst-linux-update-") ||
			strings.HasPrefix(name, "cfst-darwin-update-")
		cutoff := packageCutoff
		if isTemp {
			cutoff = tempCutoff
		}
		if info.ModTime().Before(cutoff) {
			_ = os.RemoveAll(filepath.Join(updatesDir, name))
		}
	}
}

func downloadAndInstallUpdate(ctx context.Context, info UpdateInfo, downloadDir string) (UpdateInstallResult, error) {
	return downloadAndInstallUpdateWithProgress(ctx, info, downloadDir, nil)
}

func downloadAndInstallUpdateWithProgress(ctx context.Context, info UpdateInfo, downloadDir string, onProgress func(UpdateDownloadProgress)) (UpdateInstallResult, error) {
	result := UpdateInstallResult{UpdateInfo: info}
	safeName, err := updatecore.ValidateAssetFileName(info.AssetName)
	if err != nil {
		return result, err
	}
	normalizedSHA, err := updatecore.ParseSHA256Digest(info.SHA256)
	if err != nil {
		return result, err
	}
	if !updatecore.IsOfficialMetadataURL(info.DownloadURL) {
		return result, errors.New(i18n.Textf("拒绝非官方更新包下载地址: %s", "Rejected unofficial update package download URL: %s", info.DownloadURL))
	}
	downloadDir = strings.TrimSpace(downloadDir)
	managedDir := downloadDir == ""
	if managedDir {
		downloadDir = filepath.Join(storageRoot(), "updates")
	}
	cleanDownloadDir := filepath.Clean(downloadDir)
	if err := os.MkdirAll(cleanDownloadDir, 0o755); err != nil {
		return result, err
	}
	if managedDir {
		cleanupStaleUpdateFiles(cleanDownloadDir, time.Now())
	}
	targetPath := filepath.Join(cleanDownloadDir, safeName)
	relPath, err := filepath.Rel(cleanDownloadDir, targetPath)
	if err != nil || !filepath.IsLocal(relPath) {
		return result, errors.New(i18n.Textf("更新包目标路径越界: %s", "Update package target path escapes directory: %s", info.AssetName))
	}
	if err := downloadFileWithProgress(ctx, info.DownloadURL, targetPath, normalizedSHA, onProgress); err != nil {
		return result, err
	}
	result.DownloadedPath = targetPath
	// downloadCandidateFile already verified SHA-256 on the temp file immediately before atomic rename.
	nextAction, err := startInstallStrategy(info.InstallMode, targetPath)
	if err != nil {
		if nextAction != "manual" {
			_ = os.Remove(targetPath)
		}
		return result, err
	}
	result.InstallStarted = nextAction != "manual"
	result.NextAction = nextAction
	return result, nil
}

func downloadFile(ctx context.Context, sourceURL, targetPath, expectedSHA256 string) error {
	return downloadFileWithProgress(ctx, sourceURL, targetPath, expectedSHA256, nil)
}

func downloadFileWithProgress(ctx context.Context, sourceURL, targetPath, expectedSHA256 string, onProgress func(UpdateDownloadProgress)) error {
	normalizedSHA, err := updatecore.ParseSHA256Digest(expectedSHA256)
	if err != nil {
		return err
	}
	if !updatecore.IsOfficialMetadataURL(sourceURL) {
		return errors.New(i18n.Textf("拒绝非官方更新包下载地址: %s", "Rejected unofficial update package download URL: %s", sourceURL))
	}
	expectedSHA256 = normalizedSHA
	candidates := githubdownload.Candidates(sourceURL)
	if len(candidates) == 0 {
		return errors.New(i18n.Text("缺少更新包下载地址", "Missing update package download URL"))
	}
	tracker := &updateProgressTracker{onProgress: onProgress}
	tracker.emit(0, 0, true)
	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan updateDownloadResult, len(candidates))
	var claimMu sync.Mutex
	won := false
	for _, candidate := range candidates {
		go func(candidate string) {
			tempPath, err := downloadCandidateFile(raceCtx, candidate, targetPath, expectedSHA256, tracker)
			if err != nil {
				if tempPath != "" {
					_ = os.Remove(tempPath)
				}
				results <- updateDownloadResult{candidate: candidate, err: err}
				return
			}
			claimMu.Lock()
			if won || raceCtx.Err() != nil {
				cancelErr := raceCtx.Err()
				if cancelErr == nil {
					cancelErr = context.Canceled
				}
				claimMu.Unlock()
				_ = os.Remove(tempPath)
				results <- updateDownloadResult{candidate: candidate, err: cancelErr}
				return
			}
			won = true
			cancel()
			claimMu.Unlock()
			results <- updateDownloadResult{candidate: candidate, tempPath: tempPath}
		}(candidate)
	}

	var errs []error
	received := 0
	drainLosers := func() {
		cancel()
		for ; received < len(candidates); received++ {
			loser := <-results
			if loser.tempPath != "" {
				_ = os.Remove(loser.tempPath)
			}
		}
	}
	for range candidates {
		result := <-results
		received++
		if result.err != nil {
			errs = append(errs, result.err)
			continue
		}
		if err := os.Remove(targetPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			_ = os.Remove(result.tempPath)
			drainLosers()
			return err
		}
		if err := os.Rename(result.tempPath, targetPath); err != nil {
			_ = os.Remove(result.tempPath)
			drainLosers()
			return err
		}
		tracker.complete()
		drainLosers()
		return nil
	}
	return errors.Join(errs...)
}

type updateProgressTracker struct {
	mu         sync.Mutex
	completed  bool
	maxBytes   int64
	totalBytes int64
	lastEmitAt time.Time
	lastPct    int
	onProgress func(UpdateDownloadProgress)
}

func (t *updateProgressTracker) emit(bytesRead, totalBytes int64, force bool) {
	if t == nil || t.onProgress == nil {
		return
	}
	t.mu.Lock()
	if t.completed {
		t.mu.Unlock()
		return
	}
	if totalBytes > t.totalBytes {
		t.totalBytes = totalBytes
	}
	if bytesRead < t.maxBytes {
		t.mu.Unlock()
		return
	}
	t.maxBytes = bytesRead
	effectiveTotal := t.totalBytes
	percent := -1
	if effectiveTotal > 0 {
		percent = min(int((bytesRead*100)/effectiveTotal), 100)
	}
	now := time.Now()
	if !force && percent == t.lastPct && now.Sub(t.lastEmitAt) < updateProgressThrottle {
		t.mu.Unlock()
		return
	}
	t.lastEmitAt = now
	t.lastPct = percent
	cb := t.onProgress
	t.mu.Unlock()
	cb(UpdateDownloadProgress{BytesRead: bytesRead, TotalBytes: effectiveTotal, Percent: percent})
}

func (t *updateProgressTracker) complete() {
	if t == nil || t.onProgress == nil {
		return
	}
	t.mu.Lock()
	if t.completed {
		t.mu.Unlock()
		return
	}
	t.completed = true
	bytesRead := t.maxBytes
	totalBytes := t.totalBytes
	if totalBytes > bytesRead {
		bytesRead = totalBytes
	}
	cb := t.onProgress
	t.mu.Unlock()
	cb(UpdateDownloadProgress{BytesRead: bytesRead, TotalBytes: totalBytes, Percent: 100})
}

type updateDownloadResult struct {
	candidate string
	tempPath  string
	err       error
}

func downloadCandidateFile(ctx context.Context, candidate, targetPath, expectedSHA256 string, tracker *updateProgressTracker) (string, error) {
	requestCtx, cancel := context.WithTimeout(ctx, updateDownloadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, candidate, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "CFST-GUI/"+appVersion())
	res, err := httpClientForUpdates.Do(req)
	if err != nil {
		return "", fmt.Errorf("%s: %w", candidate, err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", errors.New(i18n.Textf("%s: 下载更新包返回状态 %s", "%s: update package download returned status %s", candidate, res.Status))
	}
	if res.ContentLength > maxUpdateDownloadBytes {
		return "", errors.New(i18n.Textf("%s: 更新包超过大小上限 %d MiB", "%s: update package exceeds size limit of %d MiB", candidate, maxUpdateDownloadBytes>>20))
	}
	// os.CreateTemp uses O_CREATE|O_EXCL|O_WRONLY (0600) so pre-existing symlinks cannot be overwritten.
	output, err := os.CreateTemp(filepath.Dir(targetPath), filepath.Base(targetPath)+".*.part")
	if err != nil {
		return "", err
	}
	tempPath := output.Name()
	written, copyErr := copyWithProgress(output, io.LimitReader(res.Body, maxUpdateDownloadBytes+1), res.ContentLength, tracker)
	closeErr := output.Close()
	if copyErr != nil {
		_ = os.Remove(tempPath)
		return "", fmt.Errorf("%s: %w", candidate, copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(tempPath)
		return "", fmt.Errorf("%s: %w", candidate, closeErr)
	}
	if written > maxUpdateDownloadBytes {
		_ = os.Remove(tempPath)
		return "", errors.New(i18n.Textf("%s: 更新包超过大小上限 %d MiB", "%s: update package exceeds size limit of %d MiB", candidate, maxUpdateDownloadBytes>>20))
	}
	if err := verifySHA256(tempPath, expectedSHA256); err != nil {
		_ = os.Remove(tempPath)
		return "", fmt.Errorf("%s: %w", candidate, err)
	}
	return tempPath, nil
}

func copyWithProgress(dst io.Writer, src io.Reader, totalBytes int64, tracker *updateProgressTracker) (int64, error) {
	buf := make([]byte, 32*1024)
	var written int64
	if totalBytes > 0 {
		tracker.emit(0, totalBytes, true)
	}
	for {
		nr, er := src.Read(buf)
		if nr > 0 {
			nw, ew := dst.Write(buf[:nr])
			if nw > 0 {
				written += int64(nw)
				tracker.emit(written, totalBytes, false)
			}
			if ew != nil {
				return written, ew
			}
			if nr != nw {
				return written, io.ErrShortWrite
			}
		}
		if er != nil {
			if errors.Is(er, io.EOF) {
				tracker.emit(written, totalBytes, true)
				return written, nil
			}
			return written, er
		}
	}
}

func verifySHA256(path, expected string) error {
	normalizedExpected, err := updatecore.ParseSHA256Digest(expected)
	if err != nil {
		return err
	}
	expected = normalizedExpected
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	actual := hex.EncodeToString(hash.Sum(nil))
	if actual != expected {
		return errors.New(i18n.Textf("SHA256 校验失败：期望 %s，实际 %s", "SHA256 verification failed: expected %s, got %s", expected, actual))
	}
	return nil
}
