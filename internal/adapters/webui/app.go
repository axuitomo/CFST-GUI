package webui

import (
	"context"
	"path/filepath"
	"runtime"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const maxWebUIConcurrentRequests = 32

type App struct {
	host       *host.Host
	eventHub   *webUIEventHub
	requestSem chan struct{}
}

func NewApp() *App {
	app := &App{
		eventHub:   newWebUIEventHub(),
		requestSem: make(chan struct{}, maxWebUIConcurrentRequests),
	}
	app.host = host.NewHost(host.Options{
		DefaultExportDir: filepath.Join(host.StorageRoot(), "exports"),
		InstallMode:      currentInstallMode,
		OnConfigSaved: func(_ map[string]any) {
			app.emitProbeEvent(appcore.ProbeEvent{
				Event: "config.updated",
				TS:    time.Now().UTC().Format(time.RFC3339),
			})
		},
		OnEmitEvent:           app.emitProbeEvent,
		ValidateArchiveImport: validateWebUIArchiveImport,
	})
	return app
}

func (a *App) Host() *host.Host {
	return a.host
}

func (a *App) startup(ctx context.Context) {
	a.host.PrepareRuntime(ctx)
	a.host.ReloadSchedulerFromDisk()
}

func (a *App) shutdown() {
	a.host.Shutdown()
}

func currentInstallMode() string {
	if runtime.GOOS == "linux" {
		return "docker_compose"
	}
	return host.DefaultInstallMode(runtime.GOOS)
}

func (a *App) Invoke(command, payloadJSON string) string {
	return a.host.Invoke(command, payloadJSON)
}

func (a *App) GetAppInfo() appcore.CommandResult {
	return a.host.GetAppInfo()
}

func (a *App) CheckForUpdates(payload map[string]any) appcore.CommandResult {
	return a.host.CheckForUpdates(payload)
}

func (a *App) DownloadAndInstallUpdate(payload map[string]any) appcore.CommandResult {
	return a.host.DownloadAndInstallUpdate(payload)
}

func (a *App) OpenReleasePage() appcore.CommandResult {
	return appcore.NewCommandResult("RELEASE_OPENED", map[string]any{"release_url": host.ReleasePageURL}, i18n.Text("已准备打开发行页。", "Ready to open release page."), true, nil, nil)
}

func (a *App) OpenLogDirectory(payload map[string]any) appcore.CommandResult {
	_ = payload
	logDir := host.LogDirectoryPath()
	return appcore.NewCommandResult("LOG_DIRECTORY_WEBUI", map[string]any{
		"directory": logDir,
		"path":      logDir,
	}, i18n.Text("WebUI 模式请在服务端日志目录查看。", "In WebUI mode, please check the server log directory."), true, nil, nil)
}
