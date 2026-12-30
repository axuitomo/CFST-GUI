//go:build !windows

package desktop

func detectSystemDarkMode() bool {
	return false
}
