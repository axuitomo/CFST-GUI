package main

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

// SHBrowseForFolder 是老 API，但它是这里唯一不需要额外依赖、
// 也不引入 COM 接口定义的选择目录对话框。Windows 10/11 仍然正常工作。
const (
	bifReturnOnlyFSDirs = 0x0001
	bifEditBox          = 0x0010
	bifNewDialogStyle   = 0x0040
)

var (
	shell32               = syscall.NewLazyDLL("shell32.dll")
	ole32                 = syscall.NewLazyDLL("ole32.dll")
	procBrowseForFolder   = shell32.NewProc("SHBrowseForFolderW")
	procGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")
	procCoTaskMemFree     = ole32.NewProc("CoTaskMemFree")
)

// browseInfo matches the Windows BROWSEINFOW struct layout across 32-bit and 64-bit targets.
type browseInfo struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName uintptr
	lpszTitle      uintptr
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

// pickFolder 返回用户选择的目录；取消时返回空串且无错误。
func pickFolder(string) (string, error) {
	title, err := syscall.UTF16PtrFromString(it("选择安装位置", "Choose install location"))
	if err != nil {
		return "", err
	}
	display := make([]uint16, syscall.MAX_PATH)

	bi := browseInfo{
		pszDisplayName: uintptr(unsafe.Pointer(&display[0])),
		lpszTitle:      uintptr(unsafe.Pointer(title)),
		ulFlags:        bifReturnOnlyFSDirs | bifEditBox | bifNewDialogStyle,
	}

	pidl, _, _ := procBrowseForFolder.Call(uintptr(unsafe.Pointer(&bi)))
	runtime.KeepAlive(title)
	runtime.KeepAlive(display)
	if pidl == 0 {
		return "", nil
	}
	defer func() { _, _, _ = procCoTaskMemFree.Call(pidl) }()

	out := make([]uint16, syscall.MAX_PATH)
	result, _, _ := procGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&out[0])))
	if result == 0 {
		return "", errors.New(it("读取所选目录失败", "Failed to read the selected directory"))
	}
	return syscall.UTF16ToString(out), nil
}
