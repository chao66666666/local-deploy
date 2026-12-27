//go:build windows

// Author: zhangmengchao

package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// showFatalStartupError 在无控制台（windowsgui）模式下，启动失败时弹出原生消息框说明原因
func showFatalStartupError(err error) {
	user32 := windows.NewLazySystemDLL("user32.dll")
	msgBox := user32.NewProc("MessageBoxW")

	text, _ := windows.UTF16PtrFromString(fmt.Sprintf("LocalDeploy 无法正常启动，数据库初始化失败。\n\n原因：%v\n\n请确认当前用户对数据目录有读写权限，或磁盘空间是否充足。", err))
	title, _ := windows.UTF16PtrFromString("LocalDeploy 启动失败")
	// MB_OK (0x0) | MB_ICONERROR (0x10) | MB_SETFOREGROUND (0x10000)
	_, _, _ = msgBox.Call(0, uintptr(unsafePointer(text)), uintptr(unsafePointer(title)), 0x10010)
	os.Exit(1)
}
