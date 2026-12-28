// Author: zhangmengchao

package remote_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"local-deploy/internal/model"
	"local-deploy/internal/remote"
	"local-deploy/internal/testutil"
)

func dialTestServer(t *testing.T, sshSrv *testutil.SSHTestServer) *ssh.Client {
	t.Helper()
	host, port := sshSrv.HostPort()
	srv := model.Server{
		Host: host, Port: port, Username: "deployer", AuthType: "password",
		PlainPassword: sshSrv.Password,
	}
	client, err := remote.Dial(context.Background(), srv)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestExecStreamNotBlockedByBackgroundPipeHolders(t *testing.T) {
	sshSrv := testutil.StartSSHTestServer(t)
	client := dialTestServer(t, sshSrv)

	var mu sync.Mutex
	var lines []string
	start := time.Now()
	err := remote.ExecStream(context.Background(), client, remote.ExecParams{
		Script:     "echo restart-begin\nsleep 12 &\necho restart-launched",
		TimeoutSec: 60,
	}, func(stream, line string) {
		mu.Lock()
		lines = append(lines, line)
		mu.Unlock()
	})
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("expected success, got err: %v", err)
	}
	if elapsed > 4*time.Second {
		t.Fatalf("script finished quickly but ExecStream blocked for %v (background pipe holder not detached?)", elapsed)
	}

	mu.Lock()
	joined := strings.Join(lines, "\n")
	mu.Unlock()
	if !strings.Contains(joined, "restart-begin") || !strings.Contains(joined, "restart-launched") {
		t.Fatalf("missing expected stdout lines, got:\n%s", joined)
	}
	if strings.Contains(joined, "__LD_SCRIPT_EXIT_") {
		t.Fatalf("internal exit marker must not leak to user logs:\n%s", joined)
	}
}

func TestExecStreamExitCodeSetEAndNoTrailingNewline(t *testing.T) {
	sshSrv := testutil.StartSSHTestServer(t)
	client := dialTestServer(t, sshSrv)

	// 1. 非零退出码 + stderr 摘要透传
	var stderrLines []string
	err := remote.ExecStream(context.Background(), client, remote.ExecParams{
		Script: "echo err-detail >&2\nexit 7", TimeoutSec: 20,
	}, func(stream, line string) {
		if stream == "stderr" {
			stderrLines = append(stderrLines, line)
		}
	})
	if err == nil || !strings.Contains(err.Error(), "退出码 7") || !strings.Contains(err.Error(), "err-detail") {
		t.Fatalf("expected exit code 7 error with stderr tail, got: %v", err)
	}

	// 2. set -e 子 shell 内失败立即中止，后续命令不执行
	var outLines []string
	err = remote.ExecStream(context.Background(), client, remote.ExecParams{
		Script: "set -e\necho before-fail\nfalse\necho should-not-print", TimeoutSec: 20,
	}, func(stream, line string) {
		outLines = append(outLines, line)
	})
	if err == nil || !strings.Contains(err.Error(), "退出码 1") {
		t.Fatalf("expected set -e failure exit code 1, got: %v", err)
	}
	joined := strings.Join(outLines, "\n")
	if !strings.Contains(joined, "before-fail") || strings.Contains(joined, "should-not-print") {
		t.Fatalf("unexpected set -e output lines: %q", joined)
	}

	// 3. 最后一行无换行符时，退出码标记仍须独占一行解析且原内容不丢失
	outLines = nil
	err = remote.ExecStream(context.Background(), client, remote.ExecParams{
		Script: `printf 'tail-without-newline'`, TimeoutSec: 20,
	}, func(stream, line string) {
		outLines = append(outLines, line)
	})
	if err != nil {
		t.Fatalf("expected success for printf without newline, got: %v", err)
	}
	foundTail := false
	for _, l := range outLines {
		if l == "tail-without-newline" {
			foundTail = true
		}
	}
	if !foundTail {
		t.Fatalf("expected exact line 'tail-without-newline', got: %#v", outLines)
	}
}
