//go:build windows

package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
)

var procGetUserDefaultUILanguage = syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")

// installerIsEnglish 按 Windows 显示语言选择安装器文案；CFST_INSTALLER_LANG=zh|en 可强制覆盖。
func installerIsEnglish() bool {
	override := strings.ToLower(strings.TrimSpace(os.Getenv("CFST_INSTALLER_LANG")))
	if strings.HasPrefix(override, "en") {
		return true
	}
	if strings.HasPrefix(override, "zh") {
		return false
	}
	if langID, _, _ := procGetUserDefaultUILanguage.Call(); langID != 0 {
		// LANGID 低 10 位为主语言 ID，0x04 为中文（含简繁与地区变体）。
		return uint16(langID)&0x03ff != 0x04
	}
	return false
}

func installerLocaleTag() string {
	if installerIsEnglish() {
		return "en"
	}
	return "zh-CN"
}

// it 返回当前系统语言对应的文案；中文为默认回退。
func it(zh, en string) string {
	if installerIsEnglish() {
		return en
	}
	return zh
}

func itf(zh, en string, args ...any) string {
	return fmt.Sprintf(it(zh, en), args...)
}
