// Author: zhangmengchao

package pipeline

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"local-deploy/internal/localrun"
	"local-deploy/internal/model"
	"local-deploy/internal/remote"
)

func (e *Engine) executeStep(ctx context.Context, rt *stepRuntime, srv model.Server, step model.Step, index int) error {
	switch step.Type {
	case "local_cmd":
		return runLocalCmdStep(ctx, rt, step, index)
	case "package":
		return runPackageStep(ctx, rt, step, index)
	case "upload":
		return runUploadStep(ctx, rt, srv, step, index)
	case "remote_cmd":
		return runRemoteCmdStep(ctx, rt, srv, step, index)
	case "tail_log":
		return runTailStep(ctx, rt, srv, step, index)
	default:
		return fmt.Errorf("未知的步骤类型: %s", step.Type)
	}
}

func runLocalCmdStep(ctx context.Context, rt *stepRuntime, step model.Step, index int) error {
	p := step.Local
	if p == nil {
		return fmt.Errorf("本地命令步骤参数为空")
	}
	command := strings.TrimSpace(ExpandVars(p.Command, rt.vars))
	if command == "" {
		rt.systemLog(step.ID, index, "本地命令内容为空，跳过执行")
		return nil
	}
	workDir := rt.vars["localPath"]
	if strings.TrimSpace(workDir) == "" {
		return fmt.Errorf("本地项目目录为空，无法执行本地命令")
	}
	if info, err := os.Stat(workDir); err != nil || !info.IsDir() {
		return fmt.Errorf("本地工作目录不存在: %s", workDir)
	}

	timeoutSec := p.TimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = 1800
	}
	shell := p.Shell
	if shell == "" {
		shell = "cmd"
	}

	rt.systemLog(step.ID, index, "工作目录：%s", workDir)
	rt.systemLog(step.ID, index, "执行命令：%s", command)

	cmdCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	err := localrun.Run(cmdCtx, workDir, command, shell, map[string]string{"LOCALDEPLOY": "1"}, func(stream, line string) {
		rt.log(stream, step.ID, index, line)
	})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if cmdCtx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("本地命令执行超时（超过 %d 秒），已终止进程树", timeoutSec)
		}
		return err
	}
	return nil
}

func expandStrings(items []string, vars map[string]string) []string {
	out := make([]string, 0, len(items))
	for _, s := range items {
		ex := strings.TrimSpace(ExpandVars(s, vars))
		if ex != "" {
			out = append(out, ex)
		}
	}
	return out
}

func runPackageStep(ctx context.Context, rt *stepRuntime, step model.Step, index int) error {
	p := step.Pkg
	if p == nil {
		return fmt.Errorf("打包步骤参数为空")
	}
	localRoot := rt.vars["localPath"]
	if strings.TrimSpace(localRoot) == "" {
		return fmt.Errorf("本地项目目录为空，无法收集产物")
	}

	expanded := *p
	expanded.Items = expandStrings(p.Items, rt.vars)
	expanded.Excludes = expandStrings(p.Excludes, rt.vars)
	expanded.ArchiveName = ExpandVars(p.ArchiveName, rt.vars)

	projectName := sanitizeFileName(rt.vars["projectName"])
	res, err := CollectAndPackage(ctx, localRoot, expanded, projectName, func(msg string) {
		rt.log("stdout", step.ID, index, msg)
	})
	if err != nil {
		return err
	}

	rt.vars["artifactPath"] = res.Path
	rt.vars["artifactName"] = res.Name
	if res.TempDir != "" {
		rt.tempDirs = append(rt.tempDirs, res.TempDir)
	}

	// 回填展开后的参数到快照，方便历史记录查看真实内容
	if index >= 0 && index < len(rt.snapshot) && rt.snapshot[index].Pkg != nil {
		rt.snapshot[index].Pkg.Items = expanded.Items
		rt.snapshot[index].Pkg.Mode = expanded.Mode
	}

	if res.IsArchive {
		rt.systemLog(step.ID, index, "产物收集完成（tar.gz 压缩包）：%s", res.Name)
	} else {
		rt.systemLog(step.ID, index, "产物就绪（单文件原样上传）：%s", res.Name)
	}
	return nil
}

func runRemoteCmdStep(ctx context.Context, rt *stepRuntime, srv model.Server, step model.Step, index int) error {
	p := step.Remote
	if p == nil {
		return fmt.Errorf("远程脚本步骤参数为空")
	}
	script := ExpandVars(p.Script, rt.vars)
	if strings.TrimSpace(script) == "" {
		rt.systemLog(step.ID, index, "远程脚本内容为空，跳过执行")
		return nil
	}
	workDir := ExpandVars(p.WorkDir, rt.vars)

	execClient, err := rt.ensureRemote(ctx, srv)
	if err != nil {
		return err
	}

	timeoutSec := p.TimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = 600
	}
	rt.systemLog(step.ID, index, "开始在服务器执行远程脚本（sudo=%v，超时 %d 秒）...", p.UseSudo, timeoutSec)

	err = execClient.Exec(ctx, remote.ExecParams{
		Script:     script,
		WorkDir:    workDir,
		UseSudo:    p.UseSudo,
		TimeoutSec: timeoutSec,
	}, func(stream, line string) {
		rt.log(stream, step.ID, index, line)
	})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return nil
}

func runTailStep(ctx context.Context, rt *stepRuntime, srv model.Server, step model.Step, index int) error {
	p := step.Tail
	if p == nil {
		return fmt.Errorf("日志观察步骤参数为空")
	}
	rawCommand := strings.TrimSpace(p.Command)
	logFileVar := rt.vars["logFile"]
	command := ExpandVars(rawCommand, rt.vars)
	if command == "" {
		return fmt.Errorf("日志观察命令为空，请填写 tail 命令")
	}

	useSmart := ShouldUseSmartTail(rawCommand)
	execScript := command
	if useSmart {
		execScript = SmartTailScript(logFileVar, parseTailLineCount(rawCommand))
		rt.systemLog(step.ID, index, "日志路径：%s", logFileVar)
	}

	execClient, err := rt.ensureRemote(ctx, srv)
	if err != nil {
		return err
	}

	tailCtx, tailCancel := context.WithCancel(ctx)
	defer tailCancel()

	// durationSec > 0：观察指定秒数后自动正常结束；0 表示持续追踪
	if p.DurationSec > 0 {
		timer := time.NewTimer(time.Duration(p.DurationSec) * time.Second)
		defer timer.Stop()
		go func() {
			select {
			case <-timer.C:
				rt.systemLog(step.ID, index, "已达到设定的观察时长（%d 秒），自动结束日志追踪", p.DurationSec)
				tailCancel()
			case <-tailCtx.Done():
			}
		}()
	}

	rt.systemLog(step.ID, index, "开始观察远程日志：%s", command)

	var failMu sync.Mutex
	failHit := ""
	failPattern := strings.TrimSpace(p.FailOnPattern)

	err = execClient.Exec(tailCtx, remote.ExecParams{
		Script:     execScript,
		WorkDir:    "",
		UseSudo:    false,
		TimeoutSec: 0, // 时长完全由 tailCtx 控制
	}, func(stream, line string) {
		if line == TailHeartbeatToken {
			return // 过滤心跳，不污染用户日志
		}
		rt.log("tail", step.ID, index, line)
		if failPattern != "" && strings.Contains(line, failPattern) {
			failMu.Lock()
			if failHit == "" {
				failHit = line
				tailCancel() // 立即终止 tail，节省时间
			}
			failMu.Unlock()
		}
	})

	failMu.Lock()
	hitLine := failHit
	failMu.Unlock()

	if hitLine != "" {
		return fmt.Errorf("启动日志命中失败关键字「%s」，判定部署失败（触发内容：%s）", failPattern, hitLine)
	}
	if rtCtxErr := ctx.Err(); rtCtxErr != nil {
		// 仅外层（任务根）取消才返回取消错误；StopCurrentTail 或时长到期返回 nil 由引擎标为成功
		return rtCtxErr
	}
	// tailCtx 到期/手动停止 tail，而根任务未取消（StopCurrentTail 取消的是传入的 stepCtx，这里 ctx 即 stepCtx）
	// 注意：当 StopCurrentTail 触发时 ctx.Err() != nil，但根任务未取消。返回 nil 让引擎检查根任务 ctx 后标记成功。
	return nil
}
