// Author: zhangmengchao

package localrun

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07]*(\x07|\x1b\\)|\r`)

// cleanLine 解码非 UTF-8 输出（Windows 中文 GBK 兜底）并剥离 ANSI 颜色码
func cleanLine(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	if utf8.Valid(raw) {
		text = string(raw)
	} else {
		decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(raw)
		if err == nil {
			text = string(decoded)
		} else {
			text = string(raw)
		}
	}
	text = ansiEscapeRe.ReplaceAllString(text, "")
	return strings.TrimRight(text, "\r")
}

func scanLines(r io.Reader, stream string, cb func(string, string), mu *sync.Mutex) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := cleanLine(scanner.Bytes())
		mu.Lock()
		cb(stream, line)
		mu.Unlock()
	}
}

// Run 在本地执行命令并流式回调 stdout/stderr，支持 ctx 取消时杀进程树
func Run(ctx context.Context, workDir string, command string, shell string, env map[string]string, onLine func(stream, line string)) error {
	cmd, err := buildCommand(command, shell)
	if err != nil {
		return err
	}
	if workDir != "" {
		cmd.Dir = workDir
	}

	environ := os.Environ()
	for k, v := range env {
		environ = append(environ, k+"="+v)
	}
	cmd.Env = environ

	// 禁止弹出黑色 cmd 窗口（保留已设置的 CmdLine）
	attr := newSysProcAttr()
	cmd.SysProcAttr = attr
	if v, ok := rawCmdLineByCmd.Load(cmd); ok {
		if raw, okStr := v.(string); okStr {
			attr.CmdLine = raw
		}
		rawCmdLineByCmd.Delete(cmd)
	}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("获取标准输出管道失败: %w", err)
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("获取错误输出管道失败: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动本地命令失败: %w", err)
	}

	doneCh := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			killProcessTree(cmd.Process.Pid)
		case <-doneCh:
		}
	}()

	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		scanLines(stdoutPipe, "stdout", onLine, &mu)
	}()
	go func() {
		defer wg.Done()
		scanLines(stderrPipe, "stderr", onLine, &mu)
	}()

	waitErr := cmd.Wait()
	close(doneCh)
	wg.Wait()

	if ctx.Err() != nil {
		return ctx.Err()
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			return fmt.Errorf("命令执行失败，退出码 %d", exitErr.ExitCode())
		}
		return fmt.Errorf("命令执行异常: %w", waitErr)
	}
	return nil
}

var rawCmdLineByCmd sync.Map // *exec.Cmd -> string

func applyRawCmdLine(cmd *exec.Cmd, raw string) {
	rawCmdLineByCmd.Store(cmd, raw)
}

func buildCommand(command string, shell string) (*exec.Cmd, error) {
	switch strings.ToLower(strings.TrimSpace(shell)) {
	case "powershell", "pwsh":
		// 使用 EncodedCommand (UTF-16LE Base64) 彻底规避多行/引号转义问题
		u16 := utf16.Encode([]rune(command))
		raw := make([]byte, len(u16)*2)
		for i, v := range u16 {
			raw[i*2] = byte(v & 0xff)
			raw[i*2+1] = byte(v >> 8)
		}
		encoded := base64.StdEncoding.EncodeToString(raw)
		return exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encoded), nil
	default:
		cmd := exec.Command("cmd.exe", "/D", "/C", command)
		applyRawCmdLine(cmd, `cmd.exe /D /C `+command)
		return cmd, nil
	}
}

func newSysProcAttr() *syscall.SysProcAttr {
	attr := prepareSysProcAttr()
	hideWindow(attr)
	return attr
}

// RunWithTimeout 带超时便捷封装
func RunWithTimeout(ctx context.Context, workDir string, command string, shell string, timeoutSec int, env map[string]string, onLine func(stream, line string)) error {
	if timeoutSec > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
		defer cancel()
	}
	return Run(ctx, workDir, command, shell, env, onLine)
}
