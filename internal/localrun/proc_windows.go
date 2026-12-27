//go:build windows

// Author: zhangmengchao

package localrun

import (
	"os/exec"
	"strconv"
	"syscall"

	"golang.org/x/sys/windows"
)

// killProcessTree 在 Windows 上强制结束整棵进程树（含 cmd 派生的 java/node 子进程）
func killProcessTree(pid int) {
	cmd := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(pid))
	hideWindow(cmd.SysProcAttr)
	_ = cmd.Run()
}

func prepareSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{}
}



// hideWindow 设置子进程不弹出控制台黑框（GUI 程序必须设置）
func hideWindow(attr *syscall.SysProcAttr) {
	if attr == nil {
		return
	}
	attr.HideWindow = true
	attr.CreationFlags |= windows.CREATE_NO_WINDOW
}
