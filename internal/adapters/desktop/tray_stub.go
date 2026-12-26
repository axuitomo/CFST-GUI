//go:build !tray || darwin

package desktop

import "github.com/wailsapp/wails/v3/pkg/application"

func (a *App) initTray(_ *application.App) {
	a.setTrayAvailable(false)
}

func (a *App) refreshTrayLanguage() {}
