//go:build tray && !darwin

package desktop

import (
	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type trayMenuRefs struct {
	tray *application.SystemTray
	menu *application.Menu
	open *application.MenuItem
	quit *application.MenuItem
}

// initTray configures the native Wails SystemTray before wailsApp.Run() starts it;
// Wails owns the tray loop and destroys registered trays automatically during shutdown.
func (a *App) initTray(wailsApp *application.App) {
	if wailsApp == nil {
		a.setTrayAvailable(false)
		return
	}
	tray := wailsApp.SystemTray.New()
	if icon := host.RuntimeResources().TrayIconBytes(); len(icon) > 0 {
		tray.SetIcon(icon)
	}
	tray.SetLabel("CFST-GUI")
	menu := application.NewMenu()
	openItem := menu.Add(i18n.Text("打开主界面", "Open Main Window")).
		SetTooltip(i18n.Text("打开 CFST-GUI 主界面", "Open the CFST-GUI main window")).
		OnClick(func(*application.Context) { go a.ShowMainWindow() })
	quitItem := menu.Add(i18n.Text("关闭软件", "Quit")).
		SetTooltip(i18n.Text("退出 CFST-GUI", "Quit CFST-GUI")).
		OnClick(func(*application.Context) { go a.QuitApplication() })
	tray.SetMenu(menu)
	tray.SetTooltip(i18n.Text("CFST-GUI 正在后台运行", "CFST-GUI is running in the background"))
	a.trayMu.Lock()
	a.trayMenus = &trayMenuRefs{tray: tray, menu: menu, open: openItem, quit: quitItem}
	a.trayAvailable = true
	a.trayMu.Unlock()
}

func (a *App) refreshTrayLanguage() {
	a.trayMu.Lock()
	available := a.trayAvailable
	menus, _ := a.trayMenus.(*trayMenuRefs)
	a.trayMu.Unlock()
	if !available || menus == nil {
		return
	}
	menus.tray.SetTooltip(i18n.Text("CFST-GUI 正在后台运行", "CFST-GUI is running in the background"))
	menus.open.SetLabel(i18n.Text("打开主界面", "Open Main Window"))
	menus.open.SetTooltip(i18n.Text("打开 CFST-GUI 主界面", "Open the CFST-GUI main window"))
	menus.quit.SetLabel(i18n.Text("关闭软件", "Quit"))
	menus.quit.SetTooltip(i18n.Text("退出 CFST-GUI", "Quit CFST-GUI"))
	menus.menu.Update()
}
