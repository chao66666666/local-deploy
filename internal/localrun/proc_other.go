//go:build !windows

// Author: zhangmengchao

package localrun

import (
	"syscall"
)

func killProcessTree(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}

func prepareSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}
