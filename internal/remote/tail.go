// Author: zhangmengchao

package remote

import (
	"bufio"
	"context"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

// RunTail 执行长连接日志跟踪命令（如 tail -F / journalctl -f），ctx 取消时关闭会话退出
func RunTail(ctx context.Context, client *ssh.Client, command string, onLine func(stream, line string)) error {
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()

	stdoutPipe, err := session.StdoutPipe()
	if err != nil {
		return err
	}
	stderrPipe, err := session.StderrPipe()
	if err != nil {
		return err
	}

	if err := session.Start(command); err != nil {
		return err
	}

	doneCh := make(chan struct{})
	defer close(doneCh)
	go func() {
		select {
		case <-ctx.Done():
			_ = session.Close()
		case <-doneCh:
		}
	}()

	var wg sync.WaitGroup
	scan := func(r interface{ Read([]byte) (int, error) }, stream string) {
		defer wg.Done()
		scanner := bufio.NewScanner(r)
		scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			line := strings.TrimRight(scanner.Text(), "\r")
			onLine(stream, line)
		}
	}

	wg.Add(2)
	go scan(stdoutPipe, "stdout")
	go scan(stderrPipe, "stderr")

	err = session.Wait()
	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
