package desktop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/adapters/desktop/wailsruntime"
	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/archivecore"
	configvalue "github.com/axuitomo/CFST-GUI/internal/kernel/domain/config"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

type App struct {
	host          *host.Host
	ctx           atomic.Pointer[context.Context]
	trayStartOnce sync.Once
	trayStopOnce  sync.Once
	trayMu        sync.Mutex
	trayAvailable bool
	trayMenus     any
	quitting      bool
}

func (a *App) setContext(ctx context.Context) {
	if ctx == nil {
		a.ctx.Store(nil)
		return
	}
	a.ctx.Store(&ctx)
}

func (a *App) currentContext() context.Context {
	ptr := a.ctx.Load()
	if ptr == nil {
		return nil
	}
	return *ptr
}

func NewApp() *App {
	app := &App{}
	app.host = host.NewHost(host.Options{
		OnConfigSaved: func(map[string]any) {
			app.refreshTrayLanguage()
		},
		OnEmitEvent:       app.emitProbeEvent,
		OnQuitAfterUpdate: app.scheduleQuitAfterUpdate,
		StartupSources:    host.TakeStartupDroppedSources(),
	})
	return app
}

func (a *App) Host() *host.Host {
	return a.host
}

func (a *App) Invoke(command, payloadJSON string) string {
	return a.host.Invoke(command, payloadJSON)
}

func (a *App) GetHealth() host.HealthResult {
	return a.host.GetHealth()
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
	return a.host.OpenReleasePage()
}

func (a *App) scheduleQuitAfterUpdate() {
	go func() {
		time.Sleep(200 * time.Millisecond)
		a.markQuitting()
		if ctx := a.currentContext(); ctx != nil {
			wailsruntime.Quit(ctx)
		}
	}()
}

func (a *App) ShowMainWindow() appcore.CommandResult {
	ctx := a.currentContext()
	if ctx == nil {
		return appcore.NewCommandResult("WINDOW_UNAVAILABLE", nil, i18n.Text("主窗口尚未初始化。", "Main window is not initialized yet."), false, nil, nil)
	}
	wailsruntime.WindowShow(ctx)
	return appcore.NewCommandResult("WINDOW_SHOWN", nil, i18n.Text("主界面已打开。", "Main window opened."), true, nil, nil)
}

func (a *App) HideMainWindow() appcore.CommandResult {
	ctx := a.currentContext()
	if ctx == nil {
		return appcore.NewCommandResult("WINDOW_UNAVAILABLE", nil, i18n.Text("主窗口尚未初始化。", "Main window is not initialized yet."), false, nil, nil)
	}
	wailsruntime.WindowHide(ctx)
	return appcore.NewCommandResult("WINDOW_HIDDEN", nil, i18n.Text("主界面已隐藏。", "Main window hidden."), true, nil, nil)
}

func (a *App) QuitApplication() appcore.CommandResult {
	a.markQuitting()
	if ctx := a.currentContext(); ctx != nil {
		wailsruntime.Quit(ctx)
	}
	return appcore.NewCommandResult("APP_QUIT_REQUESTED", nil, i18n.Text("已请求关闭软件。", "Quit requested."), true, nil, nil)
}

func (a *App) OpenPath(targetPath string) error {
	targetPath = strings.TrimSpace(targetPath)
	if targetPath == "" {
		return nil
	}
	return host.OpenPathDetached(targetPath)
}

func (a *App) OpenLogDirectory(payload map[string]any) appcore.CommandResult {
	_ = payload
	logDir := host.LogDirectoryPath()
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return appcore.NewCommandResult("LOG_DIRECTORY_OPEN_FAILED", nil, err.Error(), false, nil, nil)
	}
	if err := a.OpenPath(logDir); err != nil {
		return appcore.NewCommandResult("LOG_DIRECTORY_OPEN_FAILED", map[string]any{
			"directory": logDir,
			"path":      logDir,
		}, err.Error(), false, nil, nil)

	}
	return appcore.NewCommandResult("LOG_DIRECTORY_OPENED", map[string]any{
		"directory": logDir,
		"path":      logDir,
	}, i18n.Text("日志目录已打开。", "Log directory opened."), true, nil, nil)

}

func (a *App) SelectPath(payload map[string]any) appcore.CommandResult {
	ctx := a.currentContext()
	if ctx == nil {
		return appcore.NewCommandResult("PATH_DIALOG_UNAVAILABLE", nil, i18n.Text("系统文件选择器尚未初始化。", "System file picker is not initialized yet."), false, nil, nil)
	}

	mode := host.NormalizePathSelectionMode(configvalue.String(configvalue.FirstNonNil(payload["mode"], payload["kind"]), ""))
	currentPath := strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(payload["current_path"], payload["currentPath"]), ""))
	defaultFileName := strings.TrimSpace(configvalue.String(configvalue.FirstNonNil(payload["default_file_name"], payload["defaultFileName"]), ""))
	title := strings.TrimSpace(configvalue.String(payload["title"], ""))
	defaultDir := host.SelectPathDefaultDirectory(currentPath)

	data := map[string]any{
		"canceled": false,
		"mode":     mode,
	}
	cancel := func(message string) appcore.CommandResult {
		data["canceled"] = true
		return appcore.NewCommandResult("PATH_SELECTION_CANCELED", data, message, true, nil, nil)
	}
	if mode == "storage_dir" {
		data["path"] = host.StorageRoot()
		data["directory"] = host.StorageRoot()
		return appcore.NewCommandResult("PATH_SELECTION_DEPRECATED", data, i18n.Text("当前版本不再支持自定义储存目录，已固定使用应用数据目录。", "Custom storage directory is no longer supported; the app data directory is used."), true, nil, nil)
	}

	switch mode {
	case "export_target", "export_dir", "directory":
		if title == "" {
			title = i18n.Text("选择导出目录", "Select Export Directory")
		}
		selected, err := wailsruntime.OpenDirectoryDialog(ctx, wailsruntime.OpenDialogOptions{
			Title:            title,
			DefaultDirectory: defaultDir,
		})
		if err != nil {
			return appcore.NewCommandResult("PATH_SELECTION_FAILED", nil, err.Error(), false, nil, nil)
		}
		if strings.TrimSpace(selected) == "" {
			return cancel(i18n.Text("已取消选择导出目录。", "Export directory selection canceled."))
		}
		data["path"] = selected
		data["directory"] = selected
		return appcore.NewCommandResult("PATH_SELECTED", data, i18n.Text("已选择导出目录。", "Export directory selected."), true, nil, nil)

	case "config_import", "import_config", "config_archive_import":
		if title == "" {
			if mode == "config_archive_import" {
				title = i18n.Text("加载配置压缩包", "Load Config Archive")
			} else {
				title = i18n.Text("导入配置文件", "Import Config File")
			}
		}
		filters := []wailsruntime.FileFilter{
			{DisplayName: i18n.Text("JSON 配置文件 (*.json)", "JSON Config Files (*.json)"), Pattern: "*.json"},
			{DisplayName: i18n.Text("所有文件 (*.*)", "All Files (*.*)"), Pattern: "*.*"},
		}
		if mode == "config_archive_import" {
			filters = []wailsruntime.FileFilter{
				{DisplayName: i18n.Text("配置压缩包 (*.zip)", "Config Archives (*.zip)"), Pattern: "*.zip"},
				{DisplayName: i18n.Text("JSON 配置文件 (*.json)", "JSON Config Files (*.json)"), Pattern: "*.json"},
				{DisplayName: i18n.Text("所有文件 (*.*)", "All Files (*.*)"), Pattern: "*.*"},
			}
		}
		selected, err := wailsruntime.OpenFileDialog(ctx, wailsruntime.OpenDialogOptions{
			Title:            title,
			DefaultDirectory: defaultDir,
			Filters:          filters,
		})
		if err != nil {
			return appcore.NewCommandResult("PATH_SELECTION_FAILED", nil, err.Error(), false, nil, nil)
		}
		if strings.TrimSpace(selected) == "" {
			return cancel(i18n.Text("已取消导入配置。", "Config import canceled."))
		}
		info, err := os.Stat(selected)
		if err != nil {
			return appcore.NewCommandResult("CONFIG_IMPORT_READ_FAILED", nil, err.Error(), false, nil, nil)
		}
		data["path"] = selected
		if mode == "config_archive_import" {
			if strings.EqualFold(filepath.Ext(selected), ".json") {
				if info.Size() > archivecore.MaxConfigArchiveJSONBytes {
					return appcore.NewCommandResult("CONFIG_IMPORT_READ_FAILED", nil, fmt.Sprintf("configuration JSON exceeds %d bytes", archivecore.MaxConfigArchiveJSONBytes), false, nil, nil)
				}
			} else if info.Size() > archivecore.MaxConfigArchiveBytes {
				return appcore.NewCommandResult("CONFIG_IMPORT_READ_FAILED", nil, fmt.Sprintf("configuration archive exceeds %d bytes", archivecore.MaxConfigArchiveBytes), false, nil, nil)
			}
			return appcore.NewCommandResult("PATH_SELECTED", data, i18n.Text("已选择配置压缩包。", "Config archive selected."), true, nil, nil)
		}
		if info.Size() > archivecore.MaxConfigArchiveJSONBytes {
			return appcore.NewCommandResult("CONFIG_IMPORT_READ_FAILED", nil, fmt.Sprintf("configuration JSON exceeds %d bytes", archivecore.MaxConfigArchiveJSONBytes), false, nil, nil)
		}
		raw, err := os.ReadFile(selected)
		if err != nil {
			return appcore.NewCommandResult("CONFIG_IMPORT_READ_FAILED", nil, err.Error(), false, nil, nil)
		}
		data["content"] = string(raw)
		return appcore.NewCommandResult("PATH_SELECTED", data, i18n.Text("已读取配置文件。", "Config file loaded."), true, nil, nil)

	case "export_file", "save_file", "config_export", "config_archive_export":
		if title == "" {
			if mode == "config_export" || mode == "config_archive_export" {
				title = i18n.Text("导出配置文件", "Export Config File")
			} else {
				title = i18n.Text("选择导出文件", "Select Export File")
			}
		}
		if defaultFileName == "" {
			switch mode {
			case "config_archive_export":
				defaultFileName = fmt.Sprintf("cfst-gui-config-%s.zip", time.Now().Format("20060102-150405"))
			case "config_export":
				defaultFileName = fmt.Sprintf("cfst-gui-config-%s.json", time.Now().Format("20060102-150405"))
			default:
				defaultFileName = "result.csv"
			}
		}
		filters := []wailsruntime.FileFilter{
			{DisplayName: i18n.Text("CSV 文件 (*.csv)", "CSV Files (*.csv)"), Pattern: "*.csv"},
			{DisplayName: i18n.Text("所有文件 (*.*)", "All Files (*.*)"), Pattern: "*.*"},
		}
		switch mode {
		case "config_export":
			filters = []wailsruntime.FileFilter{
				{DisplayName: i18n.Text("JSON 配置文件 (*.json)", "JSON Config Files (*.json)"), Pattern: "*.json"},
				{DisplayName: i18n.Text("所有文件 (*.*)", "All Files (*.*)"), Pattern: "*.*"},
			}
		case "config_archive_export":
			filters = []wailsruntime.FileFilter{
				{DisplayName: i18n.Text("配置压缩包 (*.zip)", "Config Archives (*.zip)"), Pattern: "*.zip"},
				{DisplayName: i18n.Text("所有文件 (*.*)", "All Files (*.*)"), Pattern: "*.*"},
			}
		}
		selected, err := wailsruntime.SaveFileDialog(ctx, wailsruntime.SaveDialogOptions{
			Title:            title,
			DefaultDirectory: defaultDir,
			DefaultFilename:  defaultFileName,
			Filters:          filters,
		})
		if err != nil {
			return appcore.NewCommandResult("PATH_SELECTION_FAILED", nil, err.Error(), false, nil, nil)
		}
		if strings.TrimSpace(selected) == "" {
			return cancel(i18n.Text("已取消选择导出文件。", "Export file selection canceled."))
		}
		data["path"] = selected
		data["directory"] = filepath.Dir(selected)
		data["file_name"] = filepath.Base(selected)
		return appcore.NewCommandResult("PATH_SELECTED", data, i18n.Text("已选择导出文件。", "Export file selected."), true, nil, nil)

	default:
		if title == "" {
			title = i18n.Text("选择输入源文件", "Select Source File")
		}
		selected, err := wailsruntime.OpenFileDialog(ctx, wailsruntime.OpenDialogOptions{
			Title:            title,
			DefaultDirectory: defaultDir,
			Filters: []wailsruntime.FileFilter{
				{DisplayName: i18n.Text("文本/CSV 文件 (*.txt, *.csv)", "Text/CSV Files (*.txt, *.csv)"), Pattern: "*.txt;*.csv"},
				{DisplayName: i18n.Text("所有文件 (*.*)", "All Files (*.*)"), Pattern: "*.*"},
			},
		})
		if err != nil {
			return appcore.NewCommandResult("PATH_SELECTION_FAILED", nil, err.Error(), false, nil, nil)
		}
		if strings.TrimSpace(selected) == "" {
			return cancel(i18n.Text("已取消选择输入源文件。", "Source file selection canceled."))
		}
		data["path"] = selected
		return appcore.NewCommandResult("PATH_SELECTED", data, i18n.Text("已选择输入源文件。", "Source file selected."), true, nil, nil)
	}
}
