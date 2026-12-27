// Author: zhangmengchao

package localrun

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRunLocalEcho(t *testing.T) {
	var mu sync.Mutex
	lines := make([]string, 0)
	err := Run(context.Background(), t.TempDir(), "echo hello-local-deploy", "cmd", nil, func(stream, line string) {
		mu.Lock()
		lines = append(lines, stream+":"+line)
		mu.Unlock()
	})
	if err != nil {
		t.Fatalf("Run echo error: %v", err)
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "hello-local-deploy") {
		t.Fatalf("expected output to contain hello-local-deploy, got: %s", joined)
	}
}

func TestRunLocalCancelKillsProcessTree(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows ping cancellation test")
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(1200 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	err := Run(ctx, t.TempDir(), "ping -n 30 127.0.0.1 >nul", "cmd", nil, func(stream, line string) {})
	elapsed := time.Since(start)

	if err != context.Canceled {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("cancellation took too long: %v", elapsed)
	}
}

func TestPowerShellEncodedCommand(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows powershell test")
	}
	out := make([]string, 0)
	err := Run(context.Background(), t.TempDir(), `Write-Output "中文测试 $((1+2))"`, "powershell", nil, func(stream, line string) {
		out = append(out, line)
	})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(out, "\n")
	if !strings.Contains(joined, "中文测试 3") {
		t.Fatalf("powershell output mismatch: %q", joined)
	}
}
