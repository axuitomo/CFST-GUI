//go:build tray && !darwin

package desktop

import (
	"fmt"
	"runtime"

	"github.com/axuitomo/CFST-GUI/internal/adapters/host"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
	"github.com/getlantern/systray"
)

func (a *App) startTray() {
	a.trayStartOnce.Do(func() {
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			defer func() {
				if recovered := recover(); recovered != nil {
					fmt.Println(i18n.Text("托盘初始化失败:", "Tray initialization failed:"), recovered)
					a.setTrayAvailable(false)
				}
			}()

			systray.Run(func() { a.onTrayReady() }, func() { a.setTrayAvailable(false) })
		}()
	})
}

type trayMenuRefs struct {
	open *systray.MenuItem
	quit *systray.MenuItem
}

func (a *App) onTrayReady() {
	a.setTrayAvailable(true)
	if icon := host.RuntimeResources().TrayIconBytes(); len(icon) > 0 {
		systray.SetIcon(icon)
	}
	systray.SetTitle("CFST-GUI")
	openItem := systray.AddMenuItem(i18n.Text("打开主界面", "Open Main Window"), i18n.Text("打开 CFST-GUI 主界面", "Open the CFST-GUI main window"))
	quitItem := systray.AddMenuItem(i18n.Text("关闭软件", "Quit"), i18n.Text("退出 CFST-GUI", "Quit CFST-GUI"))
	a.trayMu.Lock()
	a.trayMenus = &trayMenuRefs{open: openItem, quit: quitItem}
	a.trayMu.Unlock()
	a.refreshTrayLanguage()
	go func() {
		for {
			select {
			case <-openItem.ClickedCh:
				go a.ShowMainWindow()
			case <-quitItem.ClickedCh:
				go a.QuitApplication()
				return
			}
		}
	}()
}

func (a *App) refreshTrayLanguage() {
	a.trayMu.Lock()
	available := a.trayAvailable
	menus, _ := a.trayMenus.(*trayMenuRefs)
	a.trayMu.Unlock()
	if !available {
		return
	}
	systray.SetTooltip(i18n.Text("CFST-GUI 正在后台运行", "CFST-GUI is running in the background"))
	if menus != nil {
		if menus.open != nil {
			menus.open.SetTitle(i18n.Text("打开主界面", "Open Main Window"))
			menus.open.SetTooltip(i18n.Text("打开 CFST-GUI 主界面", "Open the CFST-GUI main window"))
		}
		if menus.quit != nil {
			menus.quit.SetTitle(i18n.Text("关闭软件", "Quit"))
			menus.quit.SetTooltip(i18n.Text("退出 CFST-GUI", "Quit CFST-GUI"))
		}
	}
}

func (a *App) stopTray() {
	a.trayStopOnce.Do(func() {
		if a.trayIsAvailable() {
			systray.Quit()
		}
	})
}
