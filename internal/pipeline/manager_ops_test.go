// Author: zhangmengchao

package pipeline

import (
	"context"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"local-deploy/internal/model"
	"local-deploy/internal/remote"
)

func TestCancelTaskAndStopCurrentTail(t *testing.T) {
	env, srv := setupTestEnv(t)

	// 1. 测试连接与远程目录浏览
	hostPart, portStr, err := net.SplitHostPort(env.srvSSH.Addr)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}
	srvModel := model.Server{
		Host: hostPart, Port: port, Username: "deployer", AuthType: "password",
		PlainPassword: env.srvSSH.Password,
	}

	connRes := remote.TestConnection(context.Background(), srvModel)
	if !connRes.Success || !connRes.SftpOK {
		t.Fatalf("expected TestConnection success with SFTP OK, got %+v", connRes)
	}

	// ListDir 测试（通过 SFTP 列出 /tmp 目录）
	client, err := remote.Dial(context.Background(), srvModel)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	listing, err := remote.ListDir(context.Background(), client, "/tmp")
	if err != nil {
		t.Fatalf("ListDir /tmp failed: %v", err)
	}
	if listing.Path == "" || listing.Entries == nil {
		t.Fatalf("unexpected empty listing: %+v", listing)
	}

	// 2. CancelTask：远程脚本执行 sleep 60 时取消，应快速变为 canceled
	localDir := t.TempDir()
	_ = os.WriteFile(localDir+"/dummy.txt", []byte("hi"), 0644)
	targetWin := t.TempDir()
	remoteDir := env.srvSSH.ToMSYSPath(t, targetWin)

	cancelSteps := []model.Step{
		{
			ID: "s-sleep", Name: "长耗时远程命令", Type: "remote_cmd", Group: "deploy", Enabled: true,
			Remote: &model.RemoteCmdParams{Script: "sleep 60", TimeoutSec: 120},
		},
	}
	projCancel := &model.Project{
		ID: "p-cancel", Name: "取消测试项目", Type: "custom", LocalPath: localDir,
		TargetDir: remoteDir, Steps: cancelSteps,
	}
	env.saveProject(t, projCancel, srv)

	taskID, err := env.manager.StartProject(projCancel.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	// 等待远程脚本开始执行（轮询步骤事件）
	waitFor := time.Now().Add(10 * time.Second)
	started := false
	for time.Now().Before(waitFor) {
		env.mu.Lock()
		for _, se := range env.stepEvts {
			if se.TaskID == taskID && se.StepID == "s-sleep" && se.Status == "running" {
				started = true
				break
			}
		}
		env.mu.Unlock()
		if started {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !started {
		t.Fatal("remote sleep step did not start")
	}
	// 给 SSH 脚本真正启动留出一点时间
	time.Sleep(500 * time.Millisecond)
	c0 := time.Now()
	_ = env.manager.CancelTask(taskID)
	evCancel := env.waitTaskEvent(t, taskID, 10*time.Second)
	if evCancel.Status != "canceled" {
		t.Fatalf("expected canceled, got %s (%s)", evCancel.Status, evCancel.ErrorMessage)
	}
	if time.Since(c0) > 5*time.Second {
		t.Fatalf("cancel took too long: %v", time.Since(c0))
	}

	// 3. StopCurrentTail：durationSec=0 持续 tail 时手动停止，任务应标记 success 而非 canceled
	tailSteps := []model.Step{
		{
			ID: "s-tail", Name: "持续观察日志", Type: "tail_log", Group: "log", Enabled: true,
			Tail: &model.TailParams{Command: "tail -F -n 10 \"" + remoteDir + "/never-exist.log\"", DurationSec: 0},
		},
	}
	projTail := &model.Project{
		ID: "p-tail", Name: "手动停止Tail测试", Type: "custom", LocalPath: localDir,
		TargetDir: remoteDir, LogFile: remoteDir + "/never-exist.log", Steps: tailSteps,
	}
	env.saveProject(t, projTail, srv)

	tid2, err := env.manager.StartProject(projTail.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	// 轮询直到 tail 步骤启动且日志显示开始观察
	startDeadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(startDeadline) {
		snap, err := env.manager.GetTaskLogs(tid2)
		if err == nil {
			found := false
			for _, l := range snap.Logs {
				if strings.Contains(l.Line, "开始观察远程日志") {
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond)
	if err := env.manager.StopCurrentTail(tid2); err != nil {
		t.Fatalf("StopCurrentTail failed: %v", err)
	}
	evTail := env.waitTaskEvent(t, tid2, 10*time.Second)
	if evTail.Status != "success" {
		t.Fatalf("expected StopCurrentTail to finish task as success, got %s", evTail.Status)
	}
}
