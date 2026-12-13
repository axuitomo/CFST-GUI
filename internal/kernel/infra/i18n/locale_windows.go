//go:build windows

package i18n

import (
	"syscall"
	"unsafe"
)

var (
	kernel32DLL              = syscall.NewLazyDLL("kernel32.dll")
	procGetUserDefaultLocale = kernel32DLL.NewProc("GetUserDefaultLocaleName")
	procGetUserDefaultUILang = kernel32DLL.NewProc("GetUserDefaultUILanguage")
)

const localeNameMaxLength = 85

func detectOSSystemLocale() string {
	if name := windowsDefaultLocaleName(); name != "" {
		if normalized := NormalizeLocale(name); normalized != "" {
			return normalized
		}
	}
	if lang := windowsDefaultUILangLocale(); lang != "" {
		return lang
	}
	return envSystemLocale()
}

func windowsDefaultLocaleName() string {
	if err := procGetUserDefaultLocale.Find(); err != nil {
		return ""
	}
	buf := make([]uint16, localeNameMaxLength)
	ret, _, _ := procGetUserDefaultLocale.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	if ret == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func windowsDefaultUILangLocale() string {
	if err := procGetUserDefaultUILang.Find(); err != nil {
		return ""
	}
	ret, _, _ := procGetUserDefaultUILang.Call()
	langID := uint16(ret)
	if langID == 0 {
		return ""
	}
	primaryLang := langID & 0x03ff
	// LANG_CHINESE = 0x04
	if primaryLang == 0x04 {
		return LocaleZhCN
	}
	return LocaleEnUS
}
