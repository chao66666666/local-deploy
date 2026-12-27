// Author: zhangmengchao

package pipeline

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"local-deploy/internal/model"
	"local-deploy/internal/presets"
)

func runGitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v 失败: %v\n%s", args, err, string(out))
	}
}

func writeFileAndCommit(t *testing.T, dir, name, content, message string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, dir, "add", name)
	runGitCmd(t, dir, "commit", "-m", message)
}

func TestAutoGitPullSwitch(t *testing.T) {
	env, srv := setupTestEnv(t)

	base := t.TempDir()
	remoteDir := filepath.Join(base, "remote.git")
	workDir := filepath.Join(base, "repo")
	peerDir := filepath.Join(base, "peer")

	runGitCmd(t, base, "init", "--bare", remoteDir)
	runGitCmd(t, base, "clone", remoteDir, workDir)
	runGitCmd(t, workDir, "config", "user.name", "test")
	runGitCmd(t, workDir, "config", "user.email", "test@example.com")
	writeFileAndCommit(t, workDir, "app.txt", "V1", "init")
	runGitCmd(t, workDir, "push", "-u", "origin", "HEAD")

	// 另一个协作者推送新提交，模拟远端领先
	runGitCmd(t, base, "clone", remoteDir, peerDir)
	runGitCmd(t, peerDir, "config", "user.name", "peer")
	runGitCmd(t, peerDir, "config", "user.email", "peer@example.com")
	writeFileAndCommit(t, peerDir, "app.txt", "V2_FROM_REMOTE", "remote update")
	runGitCmd(t, peerDir, "push")

	// 场景 A：开启开关，git pull 成功拉到最新代码，再执行本地步骤
	stepsA := []model.Step{
		{
			ID: "local-a", Name: "本地步骤", Type: "local_cmd", Group: "build", Enabled: true,
			Local: &model.LocalCmdParams{Command: "echo DEPLOY_STEP_OK", Shell: "cmd", TimeoutSec: 60},
		},
	}
	projA := &model.Project{
		ID: "p-gitpull-on", Name: "自动拉取成功", Type: presets.PresetCustom,
		LocalPath: workDir, TargetDir: "/opt/gitpull-test", AutoGitPull: true, Steps: stepsA,
	}
	env.saveProject(t, projA, srv)

	evA := env.startAndWait(t, projA.ID, false, 60*time.Second)
	if evA.Status != "success" {
		rec, _ := env.history.GetByID(evA.TaskID)
		t.Fatalf("expected deploy success, got %s (%s)\n%s", evA.Status, evA.ErrorMessage, rec.LogText)
	}
	got, err := os.ReadFile(filepath.Join(workDir, "app.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "V2_FROM_REMOTE" {
		t.Fatalf("expected git pull to update app.txt to V2_FROM_REMOTE, got %q", string(got))
	}
	recA, _ := env.history.GetByID(evA.TaskID)
	if !strings.Contains(recA.LogText, "执行打包前自动 git pull") || !strings.Contains(recA.LogText, "自动 git pull 完成") {
		t.Fatalf("expected git pull success logs, got:\n%s", tailString(recA.LogText, 2000))
	}
	if !strings.Contains(recA.LogText, "DEPLOY_STEP_OK") {
		t.Fatalf("expected subsequent step to run after git pull, got:\n%s", tailString(recA.LogText, 2000))
	}

	// 场景 B：非 git 目录导致 git pull 失败，但流水线仍成功并继续后续步骤
	notRepoDir := t.TempDir()
	projB := &model.Project{
		ID: "p-gitpull-fail", Name: "自动拉取失败不阻断", Type: presets.PresetCustom,
		LocalPath: notRepoDir, TargetDir: "/opt/gitpull-test", AutoGitPull: true,
		Steps: []model.Step{
			{
				ID: "local-b", Name: "本地步骤", Type: "local_cmd", Group: "build", Enabled: true,
				Local: &model.LocalCmdParams{Command: "echo STEP_STILL_RUNS", Shell: "cmd", TimeoutSec: 60},
			},
		},
	}
	env.saveProject(t, projB, srv)

	evB := env.startAndWait(t, projB.ID, false, 60*time.Second)
	if evB.Status != "success" {
		rec, _ := env.history.GetByID(evB.TaskID)
		t.Fatalf("git pull failure must not fail pipeline, got %s (%s)\n%s", evB.Status, evB.ErrorMessage, rec.LogText)
	}
	recB, _ := env.history.GetByID(evB.TaskID)
	if !strings.Contains(recB.LogText, "自动 git pull 失败") || !strings.Contains(recB.LogText, "已忽略并继续后续流水线") {
		t.Fatalf("expected git pull failure warning, got:\n%s", tailString(recB.LogText, 2000))
	}
	if !strings.Contains(recB.LogText, "STEP_STILL_RUNS") {
		t.Fatalf("expected subsequent step to run after git pull failure, got:\n%s", tailString(recB.LogText, 2000))
	}

	// 场景 C：开关关闭时不执行 git pull
	projC := &model.Project{
		ID: "p-gitpull-off", Name: "关闭开关不拉取", Type: presets.PresetCustom,
		LocalPath: workDir, TargetDir: "/opt/gitpull-test", AutoGitPull: false,
		Steps: []model.Step{
			{
				ID: "local-c", Name: "本地步骤", Type: "local_cmd", Group: "build", Enabled: true,
				Local: &model.LocalCmdParams{Command: "echo NO_PULL_STEP", Shell: "cmd", TimeoutSec: 60},
			},
		},
	}
	env.saveProject(t, projC, srv)

	evC := env.startAndWait(t, projC.ID, false, 60*time.Second)
	if evC.Status != "success" {
		t.Fatalf("expected deploy success when switch off, got %s (%s)", evC.Status, evC.ErrorMessage)
	}
	recC, _ := env.history.GetByID(evC.TaskID)
	if strings.Contains(recC.LogText, "执行打包前自动 git pull") {
		t.Fatalf("git pull should not run when switch is off, got:\n%s", tailString(recC.LogText, 2000))
	}
}
