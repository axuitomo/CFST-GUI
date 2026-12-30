//go:build windows

package desktop

import "golang.org/x/sys/windows/registry"

// detectSystemDarkMode reads Windows app theme preference before wailsApp.Run() initializes app.impl.
func detectSystemDarkMode() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer func() { _ = key.Close() }()
	value, _, err := key.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return false
	}
	return value == 0
}
