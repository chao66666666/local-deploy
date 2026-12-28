// Author: zhangmengchao

package pipeline

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"local-deploy/internal/model"
	"local-deploy/internal/presets"
	"local-deploy/internal/security"
	"local-deploy/internal/store"
	"local-deploy/internal/testutil"
)

// testEnv 装配真实 SQLite + Manager + 回环 SSH/SFTP 服务器
type testEnv struct {
	srvSSH   *testutil.SSHTestServer
	manager  *Manager
	projects *store.ProjectRepo
	servers  *store.ServerRepo
	history  *store.HistoryRepo

	mu       sync.Mutex
	events   []model.TaskStatusEvent
	stepEvts []model.StepEvent
}

func setupTestEnv(t *testing.T) (*testEnv, model.Server) {
	t.Helper()
	sshSrv := testutil.StartSSHTestServer(t)
	host, port := sshSrv.HostPort()

	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	env := &testEnv{
		srvSSH:   sshSrv,
		projects: store.NewProjectRepo(db),
		servers:  store.NewServerRepo(db),
		history:  store.NewHistoryRepo(db),
	}
	emit := func(name string, payload any) {
		env.mu.Lock()
		defer env.mu.Unlock()
		if name == "deploy:status" {
			if ev, ok := payload.(model.TaskStatusEvent); ok {
				if ev.Status != "running" {
					env.events = append(env.events, ev)
				}
			}
		}
		if name == "deploy:step" {
			if ev, ok := payload.(model.StepEvent); ok {
				env.stepEvts = append(env.stepEvts, ev)
			}
		}
	}

	engine := NewEngine(env.projects, env.history, emit, nil, func() int { return 5000 })
	env.manager = NewManager(engine, env.projects, env.servers, env.history, emit, func() int { return 5000 })
	t.Cleanup(env.manager.Shutdown)

	srv := model.Server{
		ID: "srv-it", Name: "回环测试服务器", Host: host, Port: port,
		Username: "deployer", AuthType: "password",
	}
	pwdEnc, err := security.EncryptString(sshSrv.Password)
	if err != nil {
		t.Fatal(err)
	}
	srv.PasswordEnc = pwdEnc
	if err := env.servers.Create(&srv); err != nil {
		t.Fatal(err)
	}
	return env, srv
}

func (e *testEnv) saveProject(t *testing.T, p *model.Project, srv model.Server) {
	t.Helper()
	p.ServerID = srv.ID
	p.CreatedAt = time.Now().Format(time.RFC3339Nano)
	p.UpdatedAt = p.CreatedAt
	if err := e.projects.Create(p); err != nil {
		t.Fatal(err)
	}
}

func (e *testEnv) startAndWait(t *testing.T, projectID string, skipBuild bool, timeout time.Duration) model.TaskStatusEvent {
	t.Helper()
	taskID, err := e.manager.StartProject(projectID, skipBuild)
	if err != nil {
		t.Fatalf("StartProject failed: %v", err)
	}
	return e.waitTaskEvent(t, taskID, timeout)
}

func (e *testEnv) waitTaskEvent(t *testing.T, taskID string, timeout time.Duration) model.TaskStatusEvent {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		e.mu.Lock()
		for _, ev := range e.events {
			if ev.TaskID == taskID {
				e.mu.Unlock()
				return ev
			}
		}
		e.mu.Unlock()
		time.Sleep(80 * time.Millisecond)
	}
	rec, _ := e.history.GetByID(taskID)
	logs := ""
	if rec != nil {
		logs = rec.LogText
	}
	t.Fatalf("timeout waiting for task %s completion\n%s", taskID, tailString(logs, 3000))
	return model.TaskStatusEvent{}
}

func tailString(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[len(s)-max:]
}

func TestEndToEndWebDistDeployAndRollback(t *testing.T) {
	env, srv := setupTestEnv(t)

	// 本地 dist 源文件
	localDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(localDir, "dist", "static"), 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(localDir, "dist", "index.html"), []byte("<html>V1</html>"), 0644)
	_ = os.WriteFile(filepath.Join(localDir, "dist", "static", "app.js"), []byte("V1_JS"), 0644)

	// 远端目标目录（使用 MSYS 绝对路径形式 /c/...，同时满足 Linux / 开头与 MSYS 真实可写）
	targetWin := filepath.Join(t.TempDir(), "html")
	_ = os.MkdirAll(targetWin, 0755)
	// 预先放入一个线上旧文件，验证第一次部署 cleanTarget 的备份腾挪
	_ = os.WriteFile(filepath.Join(targetWin, "index.html"), []byte("OLD_PROD_V0"), 0644)
	remoteDir := env.srvSSH.ToMSYSPath(t, targetWin)

	steps := presets.BuildSteps(presets.PresetWebDist, model.PresetInput{})
	// 关闭本地 npm 构建步骤（本地只造静态文件，直接测打包→上传→解压→落位）
	steps[0].Enabled = false

	proj := &model.Project{
		ID: "proj-web", Name: "测试前端站点", Type: presets.PresetWebDist,
		LocalPath: localDir, TargetDir: remoteDir, Steps: steps,
	}
	env.saveProject(t, proj, srv)

	// 第 1 次部署
	ev1 := env.startAndWait(t, proj.ID, false, 40*time.Second)
	if ev1.Status != "success" {
		rec, _ := env.history.GetByID(ev1.TaskID)
		t.Fatalf("deploy 1 failed: %s\n%s", ev1.ErrorMessage, rec.LogText)
	}
	got, _ := os.ReadFile(filepath.Join(targetWin, "index.html"))
	if string(got) != "<html>V1</html>" {
		t.Fatalf("expected V1 deployed, got %q", string(got))
	}

	// 第 2 次部署：修改 index.html 为 V2，删除旧的 app.js，新增 new.js
	_ = os.WriteFile(filepath.Join(localDir, "dist", "index.html"), []byte("<html>V2</html>"), 0644)
	_ = os.Remove(filepath.Join(localDir, "dist", "static", "app.js"))
	_ = os.WriteFile(filepath.Join(localDir, "dist", "static", "new.js"), []byte("NEW_JS"), 0644)

	ev2 := env.startAndWait(t, proj.ID, false, 40*time.Second)
	if ev2.Status != "success" {
		rec, _ := env.history.GetByID(ev2.TaskID)
		t.Fatalf("deploy 2 failed: %s\n%s", ev2.ErrorMessage, rec.LogText)
	}
	got2, _ := os.ReadFile(filepath.Join(targetWin, "index.html"))
	if string(got2) != "<html>V2</html>" {
		t.Fatalf("expected V2 deployed, got %q", string(got2))
	}
	// cleanTarget=true 应把旧 hash 文件 app.js 清掉
	if _, err := os.Stat(filepath.Join(targetWin, "static", "app.js")); !os.IsNotExist(err) {
		t.Fatalf("old static/app.js should be cleaned after cleanTarget deploy")
	}

	// 验证历史备份路径存在且在站点目录之外（不包含在 targetWin 里）
	rec2, err := env.history.GetByID(ev2.TaskID)
	if err != nil || rec2.BackupPath == "" {
		t.Fatalf("expected non-empty backupPath for deploy 2, got %+v", rec2)
	}
	if strings.HasPrefix(rec2.BackupPath, remoteDir+"/") {
		t.Fatalf("backup must be outside site dir, got %s (site: %s)", rec2.BackupPath, remoteDir)
	}

	// 一键回滚到部署 V2 之前（即 V1 版本）
	rollbackTaskID, err := env.manager.Rollback(ev2.TaskID)
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	evRb := env.waitTaskEvent(t, rollbackTaskID, 40*time.Second)
	if evRb.Status != "success" {
		rec, _ := env.history.GetByID(rollbackTaskID)
		t.Fatalf("rollback failed: %s\n%s", evRb.ErrorMessage, rec.LogText)
	}

	gotRb, _ := os.ReadFile(filepath.Join(targetWin, "index.html"))
	if string(gotRb) != "<html>V1</html>" {
		t.Fatalf("expected rollback to restore V1, got %q", string(gotRb))
	}
	if _, err := os.Stat(filepath.Join(targetWin, "static", "app.js")); err != nil {
		t.Fatalf("expected old static/app.js restored after rollback: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetWin, "static", "new.js")); !os.IsNotExist(err) {
		t.Fatalf("expected new.js removed after full rollback")
	}
	origRec, _ := env.history.GetByID(ev2.TaskID)
	if origRec.Status != "rolled_back" {
		t.Fatalf("original record should become rolled_back, got %s", origRec.Status)
	}
}

func TestSpringBootSkipBuildAndAtomicReplace(t *testing.T) {
	env, srv := setupTestEnv(t)

	localDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(localDir, "target"), 0755)
	_ = os.WriteFile(filepath.Join(localDir, "target", "demo-1.0.jar"), []byte("FAKE_JAR_V1"), 0644)

	targetWin := filepath.Join(t.TempDir(), "springboot-app")
	_ = os.MkdirAll(targetWin, 0755)
	remoteDir := env.srvSSH.ToMSYSPath(t, targetWin)
	logFileWin := filepath.Join(targetWin, "logs", "app.log")
	logFileMSYS := env.srvSSH.ToMSYSPath(t, logFileWin)

	steps := presets.BuildSteps(presets.PresetSpringBoot, model.PresetInput{})
	// 本地构建步骤写一个标记文件，用来验证 skipBuild 是否跳过它
	markerWin := filepath.Join(localDir, "build_marker.txt")
	steps[0].Local.Command = `echo RAN > "` + filepath.ToSlash(markerWin) + `"`
	// 远程重启脚本改为快速验证脚本（写日志文件供 tail 观察）
	steps[3].Remote.Script = "mkdir -p \"$(dirname \"" + logFileMSYS + "\")\"\n" +
		"echo \"STARTED ${artifactName}\" >> \"" + logFileMSYS + "\"\n"
	steps[4].Tail.DurationSec = 5
	steps[4].Tail.FailOnPattern = ""

	proj := &model.Project{
		ID: "proj-sb", Name: "测试SpringBoot", Type: presets.PresetSpringBoot,
		LocalPath: localDir, TargetDir: remoteDir, LogFile: logFileMSYS, Steps: steps,
	}
	env.saveProject(t, proj, srv)

	// 第 1 次完整部署（会跑本地命令生成 marker）
	ev1 := env.startAndWait(t, proj.ID, false, 40*time.Second)
	if ev1.Status != "success" {
		rec, _ := env.history.GetByID(ev1.TaskID)
		t.Fatalf("deploy1 failed: %s\n%s", ev1.ErrorMessage, rec.LogText)
	}
	jarData, _ := os.ReadFile(filepath.Join(targetWin, "demo-1.0.jar"))
	if string(jarData) != "FAKE_JAR_V1" {
		t.Fatalf("jar not deployed, content=%q", string(jarData))
	}
	if _, err := os.Stat(markerWin); err != nil {
		t.Fatalf("build marker should exist after full deploy: %v", err)
	}
	// tail 日志应该在 logText 中抓到 STARTED
	rec1, _ := env.history.GetByID(ev1.TaskID)
	if !strings.Contains(rec1.LogText, "STARTED demo-1.0.jar") {
		t.Fatalf("expected tail log to capture STARTED line, logText tail:\n%s", tailString(rec1.LogText, 1200))
	}

	// 删掉 marker，修改本地 jar 为 V2，执行「跳过构建快速发布」(skipBuild=true)
	_ = os.Remove(markerWin)
	_ = os.WriteFile(filepath.Join(localDir, "target", "demo-1.0.jar"), []byte("FAKE_JAR_V2"), 0644)

	ev2 := env.startAndWait(t, proj.ID, true, 40*time.Second)
	if ev2.Status != "success" {
		rec, _ := env.history.GetByID(ev2.TaskID)
		t.Fatalf("quick deploy failed: %s\n%s", ev2.ErrorMessage, rec.LogText)
	}
	if _, err := os.Stat(markerWin); !os.IsNotExist(err) {
		t.Fatalf("skipBuild=true should NOT run local build step, but marker was created")
	}
	jarData2, _ := os.ReadFile(filepath.Join(targetWin, "demo-1.0.jar"))
	if string(jarData2) != "FAKE_JAR_V2" {
		t.Fatalf("quick deploy should upload new jar V2, got %q", string(jarData2))
	}
	rec2, _ := env.history.GetByID(ev2.TaskID)
	// 检查备份中存有 V1 jar
	bkJarWin := rec2.BackupPath // MSYS 形式，用 bash 或转换校验
	_ = bkJarWin
	out, lsErr := execLS(env.srvSSH, rec2.BackupPath)
	if lsErr == nil && strings.Contains(out, "demo-1.0.jar") {
		// 确认备份文件内容确实是 V1
		backupContent := runMSYSBash(env.srvSSH, `cat "`+rec2.BackupPath+`/demo-1.0.jar"`)
		if backupContent != "FAKE_JAR_V1" {
			t.Fatalf("expected backed up jar to be V1, got %q", backupContent)
		}
	} else {
		t.Fatalf("backup dir missing demo-1.0.jar: ls=%q err=%v (rec.BackupPath=%s)", out, lsErr, rec2.BackupPath)
	}
}

func TestPythonProtectVenvAndFailOnPattern(t *testing.T) {
	env, srv := setupTestEnv(t)

	localDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(localDir, "main.py"), []byte("print('hello')"), 0644)

	targetWin := filepath.Join(t.TempDir(), "py-app")
	_ = os.MkdirAll(filepath.Join(targetWin, "venv", "bin"), 0755)
	_ = os.WriteFile(filepath.Join(targetWin, "venv", "bin", "python"), []byte("ONLINE_VENV"), 0644)
	remoteDir := env.srvSSH.ToMSYSPath(t, targetWin)

	steps := presets.BuildSteps(presets.PresetPython, model.PresetInput{})
	steps[3].Enabled = false // 关闭远程命令，专注测试合并覆盖保护 venv

	proj := &model.Project{
		ID: "proj-py", Name: "Python测试", Type: presets.PresetPython,
		LocalPath: localDir, TargetDir: remoteDir, Steps: steps,
	}
	env.saveProject(t, proj, srv)

	ev := env.startAndWait(t, proj.ID, false, 40*time.Second)
	if ev.Status != "success" {
		rec, _ := env.history.GetByID(ev.TaskID)
		t.Fatalf("python deploy failed: %s\n%s", ev.ErrorMessage, rec.LogText)
	}
	venvContent, err := os.ReadFile(filepath.Join(targetWin, "venv", "bin", "python"))
	if err != nil || string(venvContent) != "ONLINE_VENV" {
		t.Fatalf("online venv must be preserved! err=%v content=%q", err, string(venvContent))
	}
	if _, err := os.Stat(filepath.Join(targetWin, "main.py")); err != nil {
		t.Fatalf("main.py should be uploaded and extracted: %v", err)
	}

	// 测试 failOnPattern：日志里输出失败关键字，应在 30 秒观察时间内立即判定失败（无需等满 30 秒）
	projFailSteps := presets.BuildSteps(presets.PresetSpringBoot, model.PresetInput{})
	projFailSteps[0].Enabled = false
	projFailSteps[1].Pkg.Items = []string{"main.py"} // 打包一个存在的文件当 jar 用
	projFailSteps[3].Remote.Script = `echo "APPLICATION FAILED TO START" > "${logFile}"`
	projFailSteps[4].Tail.DurationSec = 30
	projFailSteps[4].Tail.FailOnPattern = "APPLICATION FAILED TO START"

	projFail := &model.Project{
		ID: "proj-fail", Name: "启动失败测试", Type: presets.PresetSpringBoot,
		LocalPath: localDir, TargetDir: remoteDir, LogFile: env.srvSSH.ToMSYSPath(t, filepath.Join(targetWin, "fail.log")),
		Steps: projFailSteps,
	}
	env.saveProject(t, projFail, srv)

	start := time.Now()
	evFail := env.startAndWait(t, projFail.ID, false, 20*time.Second)
	elapsed := time.Since(start)
	if evFail.Status != "failed" {
		t.Fatalf("expected failed status due to failOnPattern, got %s", evFail.Status)
	}
	if !strings.Contains(evFail.ErrorMessage, "APPLICATION FAILED TO START") {
		t.Fatalf("expected error message to mention failure pattern, got: %s", evFail.ErrorMessage)
	}
	if elapsed > 15*time.Second {
		t.Fatalf("failOnPattern should abort tail early, but took %v", elapsed)
	}
}

func TestRestartStepDoesNotBlockBeforeTail(t *testing.T) {
	env, srv := setupTestEnv(t)

	localDir := t.TempDir()
	targetWin := t.TempDir()
	remoteDir := env.srvSSH.ToMSYSPath(t, targetWin)
	logFileWin := filepath.Join(targetWin, "app.log")
	logFileMSYS := env.srvSSH.ToMSYSPath(t, logFileWin)

	// 重启脚本内部 sleep 5（模拟 hubo-start.sh 内部等待 30s）并在结束时往 app.log 写标记，另有后台 sleep 20 占用管道句柄；
	// tail 观察 8 秒：必须一启动就开始 tail（不等脚本 5s 跑完），并能抓到第 5 秒写入的 APP_STARTED。
	steps := []model.Step{
		{
			ID: "s-restart", Name: "执行重启脚本", Type: "remote_cmd", Group: "deploy", Enabled: true,
			Remote: &model.RemoteCmdParams{
				Script:     "echo restarting\nsleep 20 &\nsleep 5\necho APP_STARTED >> \"" + logFileMSYS + "\"\necho restart-script-done",
				TimeoutSec: 60,
			},
		},
		{
			ID: "s-tail", Name: "观察启动日志", Type: "tail_log", Group: "log", Enabled: true,
			Tail: &model.TailParams{Command: `tail -F -n 50 "${logFile}"`, DurationSec: 8, FailOnPattern: ""},
		},
	}
	proj := &model.Project{
		ID: "proj-fast-restart", Name: "快速重启观察测试", Type: "custom",
		LocalPath: localDir, TargetDir: remoteDir, LogFile: logFileMSYS, Steps: steps,
	}
	env.saveProject(t, proj, srv)

	start := time.Now()
	taskID, err := env.manager.StartProject(proj.ID, false)
	if err != nil {
		t.Fatalf("StartProject failed: %v", err)
	}

	// 轮询验证：在重启脚本执行期间（前 4 秒内），tail 步骤已经开始运行并输出「开始观察远程日志」
	tailStartedEarly := false
	for time.Now().Sub(start) < 4*time.Second {
		snap, snapErr := env.manager.GetTaskLogs(taskID)
		if snapErr == nil {
			for _, l := range snap.Logs {
				if l.StepIndex == 1 && strings.Contains(l.Line, "开始观察远程日志") {
					tailStartedEarly = true
					break
				}
			}
		}
		if tailStartedEarly {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !tailStartedEarly {
		t.Fatalf("tail step did NOT start immediately while restart script was still running (4s elapsed < 5s script sleep)")
	}

	ev := env.waitTaskEvent(t, taskID, 20*time.Second)
	elapsed := time.Since(start)

	if ev.Status != "success" {
		rec, _ := env.history.GetByID(ev.TaskID)
		logs := ""
		if rec != nil {
			logs = rec.LogText
		}
		t.Fatalf("expected success, got %s (%s)\n%s", ev.Status, ev.ErrorMessage, logs)
	}
	// 总耗时约等于 tail 时长 8s，而不是 脚本 5s + tail 8s = 13s，也不能被后台 sleep 20 拖到 20s
	if elapsed > 12*time.Second {
		t.Fatalf("pipeline took too long (%v), restart script blocked pipeline", elapsed)
	}

	rec, _ := env.history.GetByID(ev.TaskID)
	if rec == nil || !strings.Contains(rec.LogText, "APP_STARTED") {
		t.Fatalf("expected tail to observe APP_STARTED log written at 5s, logText:\n%s", rec.LogText)
	}
	if rec == nil || !strings.Contains(rec.LogText, "restart-script-done") {
		t.Fatalf("expected restart script output to be collected under its own step, logText:\n%s", rec.LogText)
	}
}

func TestParallelRestartScriptFailureFailsFast(t *testing.T) {
	env, srv := setupTestEnv(t)

	localDir := t.TempDir()
	targetWin := t.TempDir()
	remoteDir := env.srvSSH.ToMSYSPath(t, targetWin)
	logFileMSYS := env.srvSSH.ToMSYSPath(t, filepath.Join(targetWin, "app.log"))

	steps := []model.Step{
		{
			ID: "s-restart-bad", Name: "执行重启脚本", Type: "remote_cmd", Group: "deploy", Enabled: true,
			Remote: &model.RemoteCmdParams{Script: "sleep 1\necho restart-broken >&2\nexit 3", TimeoutSec: 30},
		},
		{
			ID: "s-tail-long", Name: "观察启动日志", Type: "tail_log", Group: "log", Enabled: true,
			Tail: &model.TailParams{Command: `tail -F -n 50 "${logFile}"`, DurationSec: 60, FailOnPattern: ""},
		},
	}
	proj := &model.Project{
		ID: "proj-restart-fail", Name: "重启失败快速判定测试", Type: "custom",
		LocalPath: localDir, TargetDir: remoteDir, LogFile: logFileMSYS, Steps: steps,
	}
	env.saveProject(t, proj, srv)

	start := time.Now()
	ev := env.startAndWait(t, proj.ID, false, 20*time.Second)
	elapsed := time.Since(start)

	if ev.Status != "failed" {
		t.Fatalf("expected failed status when parallel restart script fails, got %s (%s)", ev.Status, ev.ErrorMessage)
	}
	if elapsed > 15*time.Second {
		t.Fatalf("restart failure should abort 60s tail immediately, but took %v", elapsed)
	}
	if !strings.Contains(ev.ErrorMessage, "执行重启脚本") || !strings.Contains(ev.ErrorMessage, "退出码 3") {
		t.Fatalf("expected error message to identify restart script exit code, got: %s", ev.ErrorMessage)
	}
}

func execLS(sshSrv *testutil.SSHTestServer, msysDir string) (string, error) {
	cmd := exec.Command(sshSrv.BashPath, "-c", `ls -1 "$1"`, "_", msysDir)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func runMSYSBash(sshSrv *testutil.SSHTestServer, script string) string {
	cmd := exec.Command(sshSrv.BashPath, "-c", script)
	out, _ := cmd.Output()
	return strings.TrimSpace(string(out))
}
