//go:build !windows

// Author: zhangmengchao

package main

import "log"

func showFatalStartupError(err error) {
	log.Fatalf("LocalDeploy 启动失败: %v", err)
}
