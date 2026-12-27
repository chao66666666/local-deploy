// Author: zhangmengchao

package pipeline

import (
	"context"
	"os"
	"strings"
	"time"

	"local-deploy/internal/localrun"
)

const gitPullTimeout = 120 * time.Second

// runPreDeployGitPull 在项目本地目录执行 git pull 拉取最新代码。
// 仅当项目开启「打包前自动 git pull」时调用；任何失败只记录警告日志，不阻断后续流水线。
func (e *Engine) runPreDeployGitPull(ctx context.Context, rt *stepRuntime) {
	if rt.skipBuild {
		rt.systemLog("", -1, "已开启「打包前自动 git pull」，本次为跳过构建快速发布，已跳过拉取代码")
		return
	}
	workDir := rt.vars["localPath"]
	if strings.TrimSpace(workDir) == "" {
		rt.systemLog("", -1, "警告：本地项目目录为空，跳过自动 git pull")
		return
	}
	info, err := os.Stat(workDir)
	if err != nil || !info.IsDir() {
		rt.systemLog("", -1, "警告：本地项目目录不存在（%s），跳过自动 git pull", workDir)
		return
	}

	rt.systemLog("", -1, "执行打包前自动 git pull：%s（无论成功失败都不影响后续流水线）", workDir)
	pullCtx, cancel := context.WithTimeout(ctx, gitPullTimeout)
	defer cancel()

	// 禁止交互式凭据提示/弹窗，避免命令卡住等待输入
	env := map[string]string{
		"GIT_TERMINAL_PROMPT": "0",
		"GCM_INTERACTIVE":     "never",
	}
	err = localrun.Run(pullCtx, workDir, "git pull", "cmd", env, func(stream, line string) {
		rt.log(stream, "", -1, line)
	})

	if ctx.Err() != nil {
		rt.systemLog("", -1, "任务已取消，自动 git pull 已中断")
		return
	}
	if err != nil {
		if pullCtx.Err() == context.DeadlineExceeded {
			rt.systemLog("", -1, "警告：自动 git pull 超时（超过 %d 秒），已终止进程并继续后续流水线", int(gitPullTimeout.Seconds()))
			return
		}
		rt.systemLog("", -1, "警告：自动 git pull 失败（%v），已忽略并继续后续流水线", err)
		return
	}
	rt.systemLog("", -1, "自动 git pull 完成")
}
