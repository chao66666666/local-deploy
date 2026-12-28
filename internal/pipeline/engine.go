// Author: zhangmengchao

package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"local-deploy/internal/model"
	"local-deploy/internal/remote"
	"local-deploy/internal/store"
)

// RemoteExecutor 抽象一次部署中复用的远端执行与上传能力（便于测试注入）
type RemoteExecutor interface {
	Exec(ctx context.Context, p remote.ExecParams, onLine func(stream, line string)) error
	Upload(ctx context.Context, localFile, remoteFile string, onProgress func(uploaded, total int64)) error
	Close() error
}

type sshRemoteExecutor struct {
	client   *ssh.Client
	sudoPass string
}

func (e *sshRemoteExecutor) Exec(ctx context.Context, p remote.ExecParams, onLine func(stream, line string)) error {
	if p.UseSudo && p.SudoPassword == "" {
		p.SudoPassword = e.sudoPass
	}
	return remote.ExecStream(ctx, e.client, p, onLine)
}

func (e *sshRemoteExecutor) Upload(ctx context.Context, localFile, remoteFile string, onProgress func(uploaded, total int64)) error {
	return remote.UploadWithProgress(ctx, e.client, localFile, remoteFile, onProgress)
}

func (e *sshRemoteExecutor) Close() error {
	if e.client != nil {
		return e.client.Close()
	}
	return nil
}

// RemoteFactory 创建远端执行器
type RemoteFactory func(ctx context.Context, srv model.Server) (RemoteExecutor, error)

// DefaultRemoteFactory 默认真实 SSH+SFTP 工厂
func DefaultRemoteFactory(ctx context.Context, srv model.Server) (RemoteExecutor, error) {
	client, err := remote.Dial(ctx, srv)
	if err != nil {
		return nil, err
	}
	_, _, sudoPass, err := remote.ResolveSecrets(srv)
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	return &sshRemoteExecutor{client: client, sudoPass: sudoPass}, nil
}

// LogCollector 任务日志收集器：seq 递增、内存缓冲、全量文本累积
type LogCollector struct {
	mu       sync.Mutex
	taskID   string
	seq      int64
	logs     []model.LogEvent
	maxLines   int
	text       strings.Builder
	onEmit     func(ev model.LogEvent)
	stepStates map[int]model.StepEvent
}

func NewLogCollector(taskID string, maxLines int, onEmit func(ev model.LogEvent)) *LogCollector {
	if maxLines <= 0 {
		maxLines = 10000
	}
	return &LogCollector{
		taskID:   taskID,
		logs:       make([]model.LogEvent, 0, 1024),
		maxLines:   maxLines,
		onEmit:     onEmit,
		stepStates: make(map[int]model.StepEvent),
	}
}

func (c *LogCollector) RecordStep(ev model.StepEvent) {
	c.mu.Lock()
	c.stepStates[ev.StepIndex] = ev
	c.mu.Unlock()
}

func (c *LogCollector) StepsSnapshot() []model.StepEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]model.StepEvent, 0, len(c.stepStates))
	for _, s := range c.stepStates {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].StepIndex < out[j].StepIndex
	})
	return out
}

func (c *LogCollector) Append(stream, stepID string, stepIndex int, line string) {
	now := time.Now()
	ev := model.LogEvent{
		TaskID:    c.taskID,
		Time:      now.Format("15:04:05"),
		StepID:    stepID,
		StepIndex: stepIndex,
		Stream:    stream,
		Line:      line,
	}

	c.mu.Lock()
	c.seq++
	ev.Seq = c.seq
	c.logs = append(c.logs, ev)
	if len(c.logs) > c.maxLines+1000 {
		cut := len(c.logs) - c.maxLines
		c.logs = append([]model.LogEvent(nil), c.logs[cut:]...)
	}
	c.text.WriteString("[")
	c.text.WriteString(now.Format("15:04:05"))
	c.text.WriteString("] ")
	c.text.WriteString(line)
	c.text.WriteByte('\n')
	c.mu.Unlock()

	if c.onEmit != nil {
		c.onEmit(ev)
	}
}

func (c *LogCollector) Snapshot() ([]model.LogEvent, int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]model.LogEvent, len(c.logs))
	copy(out, c.logs)
	return out, c.seq
}

func (c *LogCollector) Text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text.String()
}

type emitFunc func(eventName string, payload any)

// Engine 流水线执行引擎
type Engine struct {
	history       *store.HistoryRepo
	projects      *store.ProjectRepo
	emit          emitFunc
	newRemote     RemoteFactory
	maxLogLinesFn func() int
}

func NewEngine(projects *store.ProjectRepo, history *store.HistoryRepo, emit emitFunc, newRemote RemoteFactory, maxLogLinesFn func() int) *Engine {
	if emit == nil {
		emit = func(string, any) {}
	}
	if newRemote == nil {
		newRemote = DefaultRemoteFactory
	}
	return &Engine{
		projects:      projects,
		history:       history,
		emit:          emit,
		newRemote:     newRemote,
		maxLogLinesFn: maxLogLinesFn,
	}
}

// Execution 单次部署执行入参
type Execution struct {
	TaskID             string
	Project            model.Project
	Server             model.Server
	Steps              []model.Step
	SkipBuild          bool
	TriggerType        string
	BatchID            string
	OriginRecordID     string // 回滚来源记录 ID，回滚成功后标记原记录为 rolled_back
	InitialArtifactName string
	StartTime          string
	Log                *LogCollector
	OnStepStateChange  func(stepIndex int, stepName string) // 通知 Manager 更新运行摘要
	OnTailControl      func(cancelFn func())                // 注册/注销当前 tail 停止函数
	BeforeStatusEvent  func(status string)                  // 在广播终态事件前先清理运行注册表，避免刚收到完成就立即重部署/回滚被误判运行中
}

type stepRuntime struct {
	taskID     string
	project    model.Project
	skipBuild  bool
	vars       map[string]string
	collector  *LogCollector
	factory    RemoteFactory
	emit       emitFunc
	exec       RemoteExecutor
	snapshot   []model.Step
	tempDirs   []string
	backupPath string

	tailCancelMu sync.Mutex
	tailCancel   context.CancelFunc
}

func (r *stepRuntime) setTailCancel(c context.CancelFunc) {
	r.tailCancelMu.Lock()
	r.tailCancel = c
	r.tailCancelMu.Unlock()
}

func (r *stepRuntime) stopTail() {
	r.tailCancelMu.Lock()
	defer r.tailCancelMu.Unlock()
	if r.tailCancel != nil {
		r.tailCancel()
	}
}

func (r *stepRuntime) log(stream, stepID string, stepIndex int, line string) {
	r.collector.Append(stream, stepID, stepIndex, line)
}

func (r *stepRuntime) systemLog(stepID string, stepIndex int, format string, args ...any) {
	r.log("system", stepID, stepIndex, fmt.Sprintf(format, args...))
}

func (r *stepRuntime) ensureRemote(ctx context.Context, srv model.Server) (RemoteExecutor, error) {
	if r.exec != nil {
		return r.exec, nil
	}
	r.systemLog("", -1, "正在连接服务器 %s@%s:%d ...", srv.Username, srv.Host, srv.Port)
	ex, err := r.factory(ctx, srv)
	if err != nil {
		return nil, fmt.Errorf("连接服务器失败: %w", err)
	}
	r.exec = ex
	r.systemLog("", -1, "SSH 连接成功")
	return ex, nil
}

// Run 同步执行一条流水线，返回最终状态（success / failed / canceled）
func (e *Engine) Run(ctx context.Context, ex *Execution) (string, error) {
	maxLines := 10000
	if e.maxLogLinesFn != nil {
		maxLines = e.maxLogLinesFn()
	}
	collector := ex.Log
	if collector == nil {
		collector = NewLogCollector(ex.TaskID, maxLines, func(ev model.LogEvent) {
			e.emit("deploy:log", ev)
		})
	}

	steps := ex.Steps
	snapshot := make([]model.Step, len(steps))
	if b, err := json.Marshal(steps); err == nil {
		_ = json.Unmarshal(b, &snapshot)
	}

	targetDir := TrimTrailingSlash(ex.Project.TargetDir)
	logFile := ex.Project.LogFile
	if strings.TrimSpace(logFile) == "" && targetDir != "" {
		logFile = path.Join(targetDir, "app.log")
	}

	rt := &stepRuntime{
		taskID:    ex.TaskID,
		project:   ex.Project,
		skipBuild: ex.SkipBuild,
		collector: collector,
		factory:   e.newRemote,
		emit:      e.emit,
		snapshot:  snapshot,
		vars: map[string]string{
			"localPath":     ex.Project.LocalPath,
			"projectName":   ex.Project.Name,
			"projectId":     ex.Project.ID,
			"targetDir":     targetDir,
			"logFile":       logFile,
			"timestamp":     time.Now().Format("20060102-150405"),
			"remoteTmpDir":  "",
			"artifactPath":  "",
			"artifactName":  ex.InitialArtifactName,
		},
	}
	recordStep := func(ev model.StepEvent) { collector.RecordStep(ev); e.emit("deploy:step", ev) }

	// 预展开 vars 值之间的相互引用（如 logFile 默认值 ${targetDir}/app.log），最多 5 轮防循环引用
	for round := 0; round < 5; round++ {
		changed := false
		for k, v := range rt.vars {
			ex := ExpandVars(v, rt.vars)
			if ex != v {
				rt.vars[k] = ex
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	// 每 2 秒批量落库日志，避免高频写 SQLite
	flushStop := make(chan struct{})
	flushDone := make(chan struct{})
	go func() {
		defer close(flushDone)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_ = e.history.UpdateLogText(ex.TaskID, collector.Text())
			case <-flushStop:
				return
			}
		}
	}()

	startWall := time.Now()
	defer func() {
		close(flushStop)
		<-flushDone
		_ = e.history.UpdateLogText(ex.TaskID, collector.Text())
		// 清理本地打包临时目录
		for _, dir := range rt.tempDirs {
			_ = os.RemoveAll(dir)
		}
	}()

	rt.systemLog("", -1, "════════ 开始部署：%s ════════", ex.Project.Name)
	rt.systemLog("", -1, "目标服务器：%s@%s:%d，目标目录：%s", ex.Server.Username, ex.Server.Host, ex.Server.Port, targetDir)
	if ex.SkipBuild {
		rt.systemLog("", -1, "模式：跳过构建快速发布（仅跳过本地构建命令，收集产物与上传照常执行）")
	}

	// 打包前自动 git pull（项目开关开启时执行；失败仅告警，不阻断流水线）
	if ex.Project.AutoGitPull {
		e.runPreDeployGitPull(ctx, rt)
	}

	finalStatus := ""
	finalErrMsg := ""
	var finalErr error

	// 与下一步日志观察并行执行的重启脚本状态（脚本下发后立即进入 tail，不在重启步骤干等）
	var asyncMu sync.Mutex
	var asyncCancel context.CancelFunc
	var asyncDone chan struct{}
	var asyncErr error
	setAsyncErr := func(err error) {
		asyncMu.Lock()
		if asyncErr == nil {
			asyncErr = err
		}
		asyncMu.Unlock()
	}
	getAsyncErr := func() error {
		asyncMu.Lock()
		defer asyncMu.Unlock()
		return asyncErr
	}
	stopAsyncLocalWait := func() {
		asyncMu.Lock()
		cancel := asyncCancel
		done := asyncDone
		asyncMu.Unlock()
		if cancel == nil || done == nil {
			return
		}
		select {
		case <-done:
			return
		default:
		}
		if ctx.Err() == nil {
			rt.systemLog("", -1, "日志观察已结束，重启脚本仍在服务器后台继续执行，结束本地脚本等待")
		}
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}

	for i, step := range steps {
		if ctx.Err() != nil {
			finalStatus = "canceled"
			finalErrMsg = "任务已手动取消"
			break
		}
		if aErr := getAsyncErr(); aErr != nil {
			finalStatus = "failed"
			finalErr = aErr
			finalErrMsg = aErr.Error()
			break
		}

		stepIndex := i
		skipReason := ""
		if !step.Enabled {
			skipReason = "未启用"
		} else if ex.SkipBuild && step.Group == "build" {
			skipReason = "跳过构建快速发布"
		}

		if skipReason != "" {
			recordStep(model.StepEvent{
				TaskID: ex.TaskID, StepID: step.ID, StepIndex: stepIndex,
				StepName: step.Name, Status: "skipped", Message: skipReason,
			})
			rt.systemLog(step.ID, stepIndex, "── 跳过步骤：%s（%s）", step.Name, skipReason)
			continue
		}

		if ex.OnStepStateChange != nil {
			ex.OnStepStateChange(stepIndex, step.Name)
		}
		_ = e.history.UpdateProgress(ex.TaskID, stepIndex+1)

		recordStep(model.StepEvent{
			TaskID: ex.TaskID, StepID: step.ID, StepIndex: stepIndex,
			StepName: step.Name, Status: "running",
		})
		rt.systemLog(step.ID, stepIndex, "── 步骤 %d/%d：%s ──", stepIndex+1, len(steps), step.Name)

		// 重启/远程脚本后紧跟已启用的「日志观察」步骤时：脚本一经下发立即并行进入日志观察，
		// 不在本步骤阻塞等待脚本结束；脚本输出仍实时归集到本步骤（通过 stepIndex 区分）。
		if step.Type == "remote_cmd" && i+1 < len(steps) && steps[i+1].Enabled && steps[i+1].Type == "tail_log" {
			if _, ensureErr := rt.ensureRemote(ctx, ex.Server); ensureErr != nil {
				recordStep(model.StepEvent{
					TaskID: ex.TaskID, StepID: step.ID, StepIndex: stepIndex,
					StepName: step.Name, Status: "failed", Message: ensureErr.Error(),
				})
				rt.log("stderr", step.ID, stepIndex, "步骤执行失败："+ensureErr.Error())
				if !step.ContinueOnError {
					finalStatus = "failed"
					finalErr = ensureErr
					finalErrMsg = fmt.Sprintf("步骤「%s」失败：%s", step.Name, ensureErr.Error())
					break
				}
				continue
			}

			asyncStepCtx, asyncStepCancel := context.WithCancel(ctx)
			asyncMu.Lock()
			asyncCancel = asyncStepCancel
			asyncDone = make(chan struct{})
			doneCh := asyncDone
			asyncMu.Unlock()

			stepStart := time.Now()
			go func(st model.Step, sIdx int, aCtx context.Context, doneC chan struct{}, startAt time.Time) {
				defer close(doneC)
				err := e.executeStep(aCtx, rt, ex.Server, st, sIdx)
				durationMs := time.Since(startAt).Milliseconds()

				if ctx.Err() != nil {
					recordStep(model.StepEvent{
						TaskID: ex.TaskID, StepID: st.ID, StepIndex: sIdx,
						StepName: st.Name, Status: "canceled", DurationMs: durationMs, Message: "已取消",
					})
					rt.systemLog(st.ID, sIdx, "任务已被取消")
					return
				}
				if err != nil && errors.Is(aCtx.Err(), context.Canceled) {
					recordStep(model.StepEvent{
						TaskID: ex.TaskID, StepID: st.ID, StepIndex: sIdx,
						StepName: st.Name, Status: "success", DurationMs: durationMs, Message: "已在服务器触发执行",
					})
					rt.systemLog(st.ID, sIdx, "已结束本地脚本会话等待，服务器端任务继续运行")
					return
				}
				if err != nil {
					recordStep(model.StepEvent{
						TaskID: ex.TaskID, StepID: st.ID, StepIndex: sIdx,
						StepName: st.Name, Status: "failed", DurationMs: durationMs, Message: err.Error(),
					})
					rt.log("stderr", st.ID, sIdx, "步骤执行失败："+err.Error())
					if st.ContinueOnError {
						rt.systemLog(st.ID, sIdx, "已开启「失败后继续」，忽略该错误并继续日志观察")
						return
					}
					setAsyncErr(fmt.Errorf("步骤「%s」失败：%s", st.Name, err.Error()))
					rt.stopTail()
					return
				}
				recordStep(model.StepEvent{
					TaskID: ex.TaskID, StepID: st.ID, StepIndex: sIdx,
					StepName: st.Name, Status: "success", DurationMs: durationMs,
				})
				rt.systemLog(st.ID, sIdx, "脚本执行完成，耗时 %s（与日志观察并行进行）", formatDuration(durationMs))
			}(step, stepIndex, asyncStepCtx, doneCh, stepStart)

			rt.systemLog(step.ID, stepIndex, "脚本已下发到服务器执行，无需等待脚本结束，立即进入下一步观察日志")
			continue
		}

		stepStart := time.Now()
		stepCtx, stepCancel := context.WithCancel(ctx)
		if step.Type == "tail_log" {
			rt.setTailCancel(stepCancel)
			if ex.OnTailControl != nil {
				ex.OnTailControl(func() {
					rt.stopTail()
				})
			}
		}

		err := e.executeStep(stepCtx, rt, ex.Server, step, stepIndex)

		// 必须在 stepCancel() 之前记录：只有外部主动停止（StopCurrentTail 或任务取消）才会让 stepCtx 在执行结束前变为 Canceled
		wasStepCanceled := errors.Is(stepCtx.Err(), context.Canceled)

		rt.setTailCancel(nil)
		if ex.OnTailControl != nil {
			ex.OnTailControl(nil)
		}
		stepCancel()
		durationMs := time.Since(stepStart).Milliseconds()

		// 整个任务被取消：标记 canceled
		if ctx.Err() != nil {
			recordStep(model.StepEvent{
				TaskID: ex.TaskID, StepID: step.ID, StepIndex: stepIndex,
				StepName: step.Name, Status: "canceled", DurationMs: durationMs, Message: "已取消",
			})
			rt.systemLog(step.ID, stepIndex, "任务已被取消")
			finalStatus = "canceled"
			finalErrMsg = "任务已手动取消"
			break
		}

		// 仅当前步骤被手动停止（用户点了“停止日志观察并完成部署”）或并行重启脚本失败：视为当前步骤正常结束
		if err != nil && step.Type == "tail_log" && wasStepCanceled {
			msg := "手动停止日志观察"
			if getAsyncErr() != nil {
				msg = "重启脚本执行失败，提前结束日志观察"
			}
			recordStep(model.StepEvent{
				TaskID: ex.TaskID, StepID: step.ID, StepIndex: stepIndex,
				StepName: step.Name, Status: "success", DurationMs: durationMs, Message: msg,
			})
			rt.systemLog(step.ID, stepIndex, "%s，继续完成部署收尾", msg)
			continue
		}

		if err != nil {
			recordStep(model.StepEvent{
				TaskID: ex.TaskID, StepID: step.ID, StepIndex: stepIndex,
				StepName: step.Name, Status: "failed", DurationMs: durationMs, Message: err.Error(),
			})
			rt.log("stderr", step.ID, stepIndex, "步骤执行失败："+err.Error())
			if step.ContinueOnError {
				rt.systemLog(step.ID, stepIndex, "已开启「失败后继续」，忽略该错误并继续后续步骤")
				continue
			}
			finalStatus = "failed"
			finalErr = err
			finalErrMsg = fmt.Sprintf("步骤「%s」失败：%s", step.Name, err.Error())
			break
		}

		recordStep(model.StepEvent{
			TaskID: ex.TaskID, StepID: step.ID, StepIndex: stepIndex,
			StepName: step.Name, Status: "success", DurationMs: durationMs,
		})
		rt.systemLog(step.ID, stepIndex, "步骤完成，耗时 %s", formatDuration(durationMs))
	}

	// 收尾前等待并行重启脚本的本地执行状态落定（仍在后台运行的仅停止本地等待，不阻塞收尾）
	stopAsyncLocalWait()

	if finalStatus == "" {
		if ctx.Err() != nil {
			finalStatus = "canceled"
			finalErrMsg = "任务已手动取消"
		} else if aErr := getAsyncErr(); aErr != nil {
			finalStatus = "failed"
			finalErr = aErr
			finalErrMsg = aErr.Error()
		} else {
			finalStatus = "success"
		}
	}

	// 远端暂存目录尽力清理（使用独立的短超时 context，不受任务取消影响）
	if rt.exec != nil {
		if tmpDir, ok := rt.vars["remoteTmpDir"]; ok && tmpDir != "" {
			cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = rt.exec.Exec(cleanCtx, remote.ExecParams{
				Script:     "rm -rf " + ShellQuote(tmpDir) + " 2>/dev/null || true",
				TimeoutSec: 10,
			}, nil)
			cleanCancel()
		}
		_ = rt.exec.Close()
		rt.exec = nil
	}

	endTime := time.Now().Format(time.RFC3339Nano)
	durationMs := time.Since(startWall).Milliseconds()
	startTimeStr := ex.StartTime
	if startTimeStr == "" {
		startTimeStr = startWall.Format(time.RFC3339Nano)
	}
	snapJSON, _ := json.Marshal(rt.snapshot)
	_ = e.history.UpdateStepsSnapshot(ex.TaskID, string(snapJSON))
	_ = e.history.Finish(ex.TaskID, finalStatus, finalErrMsg, endTime, durationMs, rt.backupPath)
	_ = e.projects.UpdateDeployStatus(ex.Project.ID, finalStatus, endTime)
	if finalStatus == "success" && ex.OriginRecordID != "" {
		_ = e.history.MarkRolledBack(ex.OriginRecordID)
	}

	if finalStatus == "success" {
		rt.systemLog("", -1, "════════ 部署成功！总耗时 %s ════════", formatDuration(durationMs))
	} else if finalStatus == "canceled" {
		rt.systemLog("", -1, "════════ 任务已取消 ════════")
	} else {
		rt.systemLog("", -1, "════════ 部署失败：%s ════════", finalErrMsg)
	}
	// 最后再触发一次落库，保证最终状态日志也入库
	_ = e.history.UpdateLogText(ex.TaskID, collector.Text())

	// 先通知 Manager 清理运行中标记，再广播终态事件，确保前端收到完成事件后即可立即发起下一次部署/回滚
	if ex.BeforeStatusEvent != nil {
		ex.BeforeStatusEvent(finalStatus)
	}

	e.emit("deploy:status", model.TaskStatusEvent{
		TaskID:       ex.TaskID,
		ProjectID:    ex.Project.ID,
		ProjectName:  ex.Project.Name,
		Status:       finalStatus,
		ErrorMessage: finalErrMsg,
		StartTime:    startTimeStr,
		EndTime:      endTime,
		DurationMs:   durationMs,
		TriggerType:  ex.TriggerType,
		BatchID:      ex.BatchID,
	})

	return finalStatus, finalErr
}

func formatDuration(ms int64) string {
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	d := time.Duration(ms) * time.Millisecond
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	m := int(d.Minutes())
	s := int(d.Seconds()) % 60
	return fmt.Sprintf("%dm%ds", m, s)
}
