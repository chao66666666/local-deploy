// Author: zhangmengchao

package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"local-deploy/internal/model"
	"local-deploy/internal/presets"
)

func TestSmartTailDirectoryAutoSwitchAndFileWait(t *testing.T) {
	env, srv := setupTestEnv(t)

	// 准备远端日志目录（映射到本地临时目录，MSYS 绝对路径以 / 开头）
	logDirWin := filepath.Join(t.TempDir(), "genomic-admin-logs")
	_ = os.MkdirAll(logDirWin, 0755)
	logDirMSYS := env.srvSSH.ToMSYSPath(t, logDirWin)

	// 先放一个较早的旧日志文件
	oldLogWin := filepath.Join(logDirWin, "app.2026-12-25.log")
	_ = os.WriteFile(oldLogWin, []byte("OLD_DAY_CONTENT\n"), 0644)
	oldTime := time.Now().Add(-10 * time.Minute)
	_ = os.Chtimes(oldLogWin, oldTime, oldTime)

	// 构造目录模式 tail 任务（不带本地构建/上传，纯 tail_log 步骤）
	steps := []model.Step{
		{
			ID: "tail-dir", Name: "目录日志观察", Type: "tail_log", Group: "log", Enabled: true,
			Tail: &model.TailParams{
				Command:     `tail -F -n 100 "${logFile}"`,
				DurationSec: 11,
			},
		},
	}
	projDir := &model.Project{
		ID: "p-smart-dir", Name: "目录日志测试", Type: presets.PresetSpringBoot,
		LocalPath: t.TempDir(), TargetDir: logDirMSYS, LogFile: logDirMSYS, Steps: steps,
	}
	env.saveProject(t, projDir, srv)

	taskID, err := env.manager.StartProject(projDir.ID, false)
	if err != nil {
		t.Fatal(err)
	}

	// 等 3.5 秒让它先抓到旧文件，然后写入今天的新日志文件（模拟跨天/滚动日志生成）
	time.Sleep(3500 * time.Millisecond)
	todayLogWin := filepath.Join(logDirWin, "app.2026-12-26.log")
	_ = os.WriteFile(todayLogWin, []byte("TODAY_NEW_LOG_LINE\n"), 0644)

	evDir := env.waitTaskEvent(t, taskID, 30*time.Second)
	if evDir.Status != "success" {
		t.Fatalf("expected directory tail success, got %s (%s)", evDir.Status, evDir.ErrorMessage)
	}
	recDir, _ := env.history.GetByID(taskID)
	logText := recDir.LogText
	if !strings.Contains(logText, "目录模式：自动追踪") {
		t.Fatalf("expected directory mode banner, got:\n%s", tailString(logText, 2000))
	}
	if !strings.Contains(logText, "OLD_DAY_CONTENT") {
		t.Fatalf("expected initial old log line captured, got:\n%s", tailString(logText, 2500))
	}
	if !strings.Contains(logText, "TODAY_NEW_LOG_LINE") {
		t.Fatalf("expected rolled new log file to be auto-tracked and captured, got:\n%s", tailString(logText, 2500))
	}
	if strings.Contains(logText, TailHeartbeatToken) {
		t.Fatalf("heartbeat token must be filtered out of user logs")
	}

	// 文件模式（文件尚未生成）：logFile 以 .log 结尾，文件 3 秒后才创建
	futureLogWin := filepath.Join(logDirWin, "future-app.log")
	futureLogMSYS := env.srvSSH.ToMSYSPath(t, futureLogWin)
	projFile := &model.Project{
		ID: "p-smart-file", Name: "文件日志等待测试", Type: presets.PresetSpringBoot,
		LocalPath: t.TempDir(), TargetDir: logDirMSYS, LogFile: futureLogMSYS,
		Steps: []model.Step{
			{
				ID: "tail-file", Name: "文件日志观察", Type: "tail_log", Group: "log", Enabled: true,
				Tail: &model.TailParams{
					Command:     `tail -F -n 100 "${logFile}"`,
					DurationSec: 8,
				},
			},
		},
	}
	env.saveProject(t, projFile, srv)
	tidFile, err := env.manager.StartProject(projFile.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	_ = os.WriteFile(futureLogWin, []byte("FUTURE_FILE_CREATED_LINE\n"), 0644)

	evFile := env.waitTaskEvent(t, tidFile, 30*time.Second)
	if evFile.Status != "success" {
		t.Fatalf("expected file tail success, got %s", evFile.Status)
	}
	recFile, _ := env.history.GetByID(tidFile)
	if !strings.Contains(recFile.LogText, "FUTURE_FILE_CREATED_LINE") {
		t.Fatalf("expected future log line captured after file creation, got:\n%s", tailString(recFile.LogText, 2000))
	}
}
