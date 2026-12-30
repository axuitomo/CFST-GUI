package host

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func startInstallStrategy(mode, downloadedPath string) (string, error) {
	switch strings.TrimSpace(mode) {
	case "windows_msix":
		return startWindowsInstaller(downloadedPath)
	case "windows_exe":
		return startWindowsInstaller(downloadedPath)
	case "replace_binary":
		return startLinuxReplacement(downloadedPath)
	case "replace_app":
		return startDarwinReplacement(downloadedPath)
	case "docker_compose":
		return "manual", nil
	case "android_apk":
		return "manual", errors.New(i18n.Text("Android APK 安装必须由 Android 原生插件触发", "Android APK installation must be triggered by the Android native plugin"))
	default:
		return "manual", OpenPathDetached(downloadedPath)
	}
}

func startWindowsInstaller(downloadedPath string) (string, error) {
	if runtime.GOOS != "windows" {
		return "manual", OpenPathDetached(downloadedPath)
	}
	if err := buildWindowsInstallerCommand(downloadedPath, os.Getpid()).Start(); err != nil {
		return "", err
	}
	return "windows_package_opened", nil
}

const windowsInstallerCleanupScript = "$ErrorActionPreference = 'SilentlyContinue'; " +
	"$updatePath = $env:CFST_UPDATE_PATH; " +
	"$ownerPid = [int]$env:CFST_OWNER_PID; " +
	"if (-not $updatePath) { exit 0 }; " +
	"$installer = Start-Process -FilePath $updatePath -PassThru; " +
	"if ($installer) { Wait-Process -Id $installer.Id -ErrorAction SilentlyContinue }; " +
	"if ($ownerPid -gt 0) { Wait-Process -Id $ownerPid -ErrorAction SilentlyContinue }; " +
	"for ($i = 0; $i -lt 30; $i++) { " +
	"Remove-Item -LiteralPath $updatePath -Force -ErrorAction SilentlyContinue; " +
	"if (-not (Test-Path -LiteralPath $updatePath)) { break }; " +
	"Start-Sleep -Seconds 2 " +
	"}"

func buildWindowsInstallerCommand(downloadedPath string, ownerPID int) *exec.Cmd {
	cmd := exec.Command(
		"powershell",
		"-NoProfile",
		"-ExecutionPolicy",
		"Bypass",
		"-Command",
		windowsInstallerCleanupScript,
	)
	cmd.Env = append(os.Environ(),
		"CFST_UPDATE_PATH="+downloadedPath,
		"CFST_OWNER_PID="+strconv.Itoa(ownerPID),
	)
	return cmd
}

func startLinuxReplacement(downloadedPath string) (string, error) {
	currentExe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if err := ensureWritableTarget(currentExe); err != nil {
		return "manual", OpenPathDetached(downloadedPath)
	}
	stamp := strconv.FormatInt(time.Now().UnixNano(), 10)
	extractedBinary, cleanup, err := extractLinuxBinary(downloadedPath)
	if err != nil {
		if cleanup != nil {
			cleanup()
		}
		return "", err
	}
	replacementPath := filepath.Join(filepath.Dir(downloadedPath), "cfst-gui-update-binary-"+stamp)
	if err := copyUpdateFile(extractedBinary, replacementPath, 0o755); err != nil {
		if cleanup != nil {
			cleanup()
		}
		return "", err
	}
	if cleanup != nil {
		cleanup()
	}
	scriptPath := filepath.Join(filepath.Dir(downloadedPath), "cfst-gui-update-"+stamp+".sh")
	script := buildUnixReplaceScript(currentExe, replacementPath, downloadedPath, os.Getpid())
	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		_ = os.Remove(replacementPath)
		return "", err
	}
	if err := exec.Command("sh", scriptPath).Start(); err != nil {
		_ = os.Remove(replacementPath)
		_ = os.Remove(scriptPath)
		return "", err
	}
	return "restart_pending", nil
}

func buildUnixReplaceScript(currentExe, replacementPath, downloadedPath string, ownerPID int) string {
	return fmt.Sprintf(`#!/usr/bin/env sh
set -e
owner_pid=%d
i=0
while [ "$owner_pid" -gt 0 ] && kill -0 "$owner_pid" 2>/dev/null && [ "$i" -lt 15 ]; do
  sleep 1
  i=$((i + 1))
done
current_exe=%s
replacement=%s
backup="${current_exe}.cfst-update-backup-$$"
chmod +x "$replacement"
if [ -e "$current_exe" ]; then
  cp -p "$current_exe" "$backup" 2>/dev/null || rm -f "$backup"
fi
if mv -f "$replacement" "$current_exe"; then
  chmod +x "$current_exe"
  "$current_exe" >/dev/null 2>&1 &
  rm -f "$backup" || true
else
  if [ -e "$backup" ]; then
    mv -f "$backup" "$current_exe" || true
  fi
  exit 1
fi
rm -f %s
rm -- "$0"
`, ownerPID, shellQuote(currentExe), shellQuote(replacementPath), shellQuote(downloadedPath))
}

func startDarwinReplacement(downloadedPath string) (string, error) {
	currentExe, err := os.Executable()
	if err != nil {
		return "", err
	}
	appRoot := findDarwinAppRoot(currentExe)
	if appRoot == "" {
		return "manual", OpenPathDetached(downloadedPath)
	}
	if err := ensureWritableTarget(filepath.Dir(appRoot)); err != nil {
		return "manual", OpenPathDetached(downloadedPath)
	}
	extractDir, err := os.MkdirTemp(filepath.Dir(downloadedPath), "cfst-darwin-update-*")
	if err != nil {
		return "", err
	}
	if err := unzip(downloadedPath, extractDir); err != nil {
		_ = os.RemoveAll(extractDir)
		return "", err
	}
	replacementApp, err := findFirstAppBundle(extractDir)
	if err != nil {
		_ = os.RemoveAll(extractDir)
		return "", err
	}
	scriptPath := filepath.Join(filepath.Dir(downloadedPath), "cfst-gui-update-"+strconv.FormatInt(time.Now().UnixNano(), 10)+".sh")
	script := buildDarwinReplaceScript(appRoot, replacementApp, extractDir, downloadedPath, os.Getpid())
	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		_ = os.RemoveAll(extractDir)
		return "", err
	}
	if err := exec.Command("sh", scriptPath).Start(); err != nil {
		_ = os.RemoveAll(extractDir)
		_ = os.Remove(scriptPath)
		return "", err
	}
	return "restart_pending", nil
}

func buildDarwinReplaceScript(appRoot, replacementApp, extractDir, downloadedPath string, ownerPID int) string {
	return fmt.Sprintf(`#!/usr/bin/env sh
set -e
owner_pid=%d
i=0
while [ "$owner_pid" -gt 0 ] && kill -0 "$owner_pid" 2>/dev/null && [ "$i" -lt 15 ]; do
  sleep 1
  i=$((i + 1))
done
app_root=%s
staging="${app_root}.cfst-update-new-$$"
backup="${app_root}.cfst-update-backup-$$"
ditto %s "$staging"
if [ -e "$app_root" ]; then
  mv "$app_root" "$backup"
fi
if mv "$staging" "$app_root"; then
  open "$app_root" >/dev/null 2>&1 &
  rm -rf "$backup" || true
else
  if [ -e "$backup" ] && [ ! -e "$app_root" ]; then
    mv "$backup" "$app_root"
  fi
  exit 1
fi
rm -rf %s
rm -f %s
rm -- "$0"
`, ownerPID, shellQuote(appRoot), shellQuote(replacementApp), shellQuote(extractDir), shellQuote(downloadedPath))
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func OpenExternalURL(rawURL string) error {
	parsed, err := url.ParseRequestURI(rawURL)
	if err != nil {
		return err
	}
	if !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
		return fmt.Errorf("unsupported external URL scheme: %s", parsed.Scheme)
	}
	return OpenPathDetached(parsed.String())
}

func OpenPathDetached(targetPath string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", targetPath)
	case "darwin":
		cmd = exec.Command("open", targetPath)
	default:
		cmd = exec.Command("xdg-open", targetPath)
	}
	return cmd.Start()
}
