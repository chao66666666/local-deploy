// Author: zhangmengchao

package remote

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// ExecParams 远程脚本执行参数
type ExecParams struct {
	Script      string
	WorkDir     string
	SudoPassword string
	UseSudo     bool
	TimeoutSec  int
}

// ShellQuote 安全的 shell 单引号转义，防止路径含空格或特殊字符导致注入
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func normalizeScript(script string) string {
	s := strings.ReplaceAll(script, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimRight(s, "\n")
}

func buildShellCmd(shellName string, p ExecParams) string {
	if p.UseSudo {
		return "sudo -S -p '' " + shellName + " -s"
	}
	return shellName + " -s"
}

// runShellOnce 通过 stdin 发送脚本并流式收集 stdout/stderr
func runShellOnce(ctx context.Context, client *ssh.Client, shellName string, p ExecParams, onLine func(stream, line string)) (int, error) {
	session, err := client.NewSession()
	if err != nil {
		return -1, fmt.Errorf("创建远程会话失败: %w", err)
	}
	defer session.Close()

	stdoutPipe, err := session.StdoutPipe()
	if err != nil {
		return -1, err
	}
	stderrPipe, err := session.StderrPipe()
	if err != nil {
		return -1, err
	}
	stdinPipe, err := session.StdinPipe()
	if err != nil {
		return -1, err
	}

	cmdStr := buildShellCmd(shellName, p)
	if err := session.Start(cmdStr); err != nil {
		return -1, fmt.Errorf("启动远程命令 (%s) 失败: %w", cmdStr, err)
	}

	// 写入 stdin：sudo 时首行写入密码，然后写脚本
	go func() {
		defer stdinPipe.Close()
		if p.UseSudo {
			_, _ = io.WriteString(stdinPipe, p.SudoPassword+"\n")
		}
		_, _ = io.WriteString(stdinPipe, p.Script+"\n")
	}()

	var cbMu sync.Mutex
	var stderrTail []string
	scanPipe := func(r io.Reader, stream string, wg *sync.WaitGroup) {
		defer wg.Done()
		scanner := bufio.NewScanner(r)
		scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			line := strings.TrimRight(scanner.Text(), "\r")
			cbMu.Lock()
			if stream == "stderr" {
				stderrTail = append(stderrTail, line)
				if len(stderrTail) > 8 {
					stderrTail = stderrTail[1:]
				}
			}
			cbMu.Unlock()
			if onLine != nil {
				onLine(stream, line)
			}
		}
	}

	var scanWG sync.WaitGroup
	scanWG.Add(2)
	go scanPipe(stdoutPipe, "stdout", &scanWG)
	go scanPipe(stderrPipe, "stderr", &scanWG)

	waitCh := make(chan error, 1)
	go func() {
		err := session.Wait()
		scanWG.Wait()
		waitCh <- err
	}()

	var timeoutCh <-chan time.Time
	if p.TimeoutSec > 0 {
		timer := time.NewTimer(time.Duration(p.TimeoutSec) * time.Second)
		defer timer.Stop()
		timeoutCh = timer.C
	}

	select {
	case waitErr := <-waitCh:
		if waitErr != nil {
			var exitErr *ssh.ExitError
			if errors.As(waitErr, &exitErr) {
				code := exitErr.ExitStatus()
				if code == 0 {
					return 0, nil
				}
				cbMu.Lock()
				tailMsg := strings.Join(stderrTail, " | ")
				cbMu.Unlock()
				if tailMsg != "" {
					return code, fmt.Errorf("远程脚本退出码 %d：%s", code, tailMsg)
				}
				return code, fmt.Errorf("远程脚本退出码 %d", code)
			}
			return -1, waitErr
		}
		return 0, nil

	case <-ctx.Done():
		_ = session.Close()
		<-waitCh
		return -1, ctx.Err()

	case <-timeoutCh:
		_ = session.Close()
		<-waitCh
		return -1, fmt.Errorf("远程脚本执行超时（超过 %d 秒）", p.TimeoutSec)
	}
}

// ExecStream 执行远程脚本：CRLF 转 LF，优先 bash -s，不存在（退出码 127）自动回退 sh -s
func ExecStream(ctx context.Context, client *ssh.Client, p ExecParams, onLine func(stream, line string)) error {
	script := normalizeScript(p.Script)
	if strings.TrimSpace(script) == "" {
		return nil
	}
	if p.WorkDir != "" {
		script = "cd " + ShellQuote(p.WorkDir) + "\n" + script
	}
	p.Script = script

	code, err := runShellOnce(ctx, client, "bash", p, onLine)
	if code == 127 && ctx.Err() == nil {
		// 远端可能没有安装 bash，尝试回退到 sh
		if onLine != nil {
			onLine("system", "提示：未检测到 bash 或返回 127，自动切换 sh 重新执行...")
		}
		_, err = runShellOnce(ctx, client, "sh", p, onLine)
	}
	return err
}
