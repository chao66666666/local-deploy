// Author: zhangmengchao

package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"local-deploy/internal/model"
	"local-deploy/internal/store"
)

type taskEntry struct {
	taskID      string
	mu          sync.Mutex
	summary     model.TaskSummary
	log         *LogCollector
	cancel      context.CancelFunc
	done        chan struct{}
	finalStatus string
	stopTailFn  func()
}

func (e *taskEntry) setStep(idx int, name string) {
	e.mu.Lock()
	e.summary.CurrentStepIndex = idx
	e.summary.CurrentStepName = name
	e.mu.Unlock()
}

func (e *taskEntry) setStopTail(fn func()) {
	e.mu.Lock()
	e.stopTailFn = fn
	e.mu.Unlock()
}

func (e *taskEntry) getStopTail() func() {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.stopTailFn
}

func (e *taskEntry) getSummary() model.TaskSummary {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.summary
}

type batchEntry struct {
	batchID          string
	cancel           context.CancelFunc
	currentTaskID    string
	total            int
	completed        int
	failed           int
	currentProjectID string
	currentProjectName string
}

// Manager 运行中任务注册表与批量部署调度器
type Manager struct {
	engine        *Engine
	projects      *store.ProjectRepo
	servers       *store.ServerRepo
	history       *store.HistoryRepo
	emit          emitFunc
	maxLogLinesFn func() int

	mu             sync.Mutex
	running        map[string]*taskEntry
	projectRunning map[string]string
	finishedLogs   map[string]*LogCollector
	finishedOrder  []string
	batches        map[string]*batchEntry
	wg             sync.WaitGroup
}

func NewManager(engine *Engine, projects *store.ProjectRepo, servers *store.ServerRepo, history *store.HistoryRepo, emit emitFunc, maxLogLinesFn func() int) *Manager {
	if emit == nil {
		emit = func(string, any) {}
	}
	return &Manager{
		engine:         engine,
		projects:       projects,
		servers:        servers,
		history:        history,
		emit:           emit,
		maxLogLinesFn:  maxLogLinesFn,
		running:        make(map[string]*taskEntry),
		projectRunning: make(map[string]string),
		finishedLogs:   make(map[string]*LogCollector),
		batches:        make(map[string]*batchEntry),
	}
}

func (m *Manager) maxLogLines() int {
	if m.maxLogLinesFn != nil {
		return m.maxLogLinesFn()
	}
	return 10000
}

func (m *Manager) isProjectRunningLocked(projectID string) bool {
	_, ok := m.projectRunning[projectID]
	return ok
}

// StartProject 异步启动单个项目部署，立即返回 taskID
func (m *Manager) StartProject(projectID string, skipBuild bool) (string, error) {
	project, err := m.projects.GetByID(projectID)
	if err != nil {
		return "", fmt.Errorf("查询项目失败: %w", err)
	}
	if project == nil {
		return "", fmt.Errorf("项目不存在或已被删除")
	}
	srv, err := m.servers.GetByID(project.ServerID)
	if err != nil || srv == nil {
		return "", fmt.Errorf("项目绑定的服务器不存在，请编辑项目重新选择服务器")
	}

	triggerType := "manual"
	if skipBuild {
		triggerType = "quick"
	}
	entry, err := m.launch(*project, *srv, project.Steps, skipBuild, triggerType, "", "", "", nil)
	if err != nil {
		return "", err
	}
	return entry.taskID, nil
}

// BatchDeploy 串行执行多个项目的部署，立即返回 batchID
func (m *Manager) BatchDeploy(projectIDs []string, stopOnError bool) (string, error) {
	if len(projectIDs) == 0 {
		return "", fmt.Errorf("请至少勾选一个要部署的项目")
	}
	validProjects := make([]model.Project, 0, len(projectIDs))
	serversMap := make(map[string]model.Server)
	seen := make(map[string]bool)

	m.mu.Lock()
	for _, pid := range projectIDs {
		if seen[pid] {
			continue
		}
		seen[pid] = true
		if m.isProjectRunningLocked(pid) {
			continue
		}
		p, err := m.projects.GetByID(pid)
		if err != nil || p == nil {
			continue
		}
		if _, ok := serversMap[p.ServerID]; !ok {
			srv, err := m.servers.GetByID(p.ServerID)
			if err != nil || srv == nil {
				continue
			}
			serversMap[p.ServerID] = *srv
		}
		validProjects = append(validProjects, *p)
	}
	m.mu.Unlock()

	if len(validProjects) == 0 {
		return "", fmt.Errorf("所选项目均不存在、未绑定有效服务器或正在部署中")
	}

	batchID := uuid.NewString()
	bctx, bcancel := context.WithCancel(context.Background())
	be := &batchEntry{
		batchID: batchID,
		cancel:  bcancel,
		total:   len(validProjects),
	}

	m.mu.Lock()
	m.batches[batchID] = be
	m.mu.Unlock()

	m.emitBatch(be, "running", "批量部署已开始")

	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		defer func() {
			m.mu.Lock()
			delete(m.batches, batchID)
			m.mu.Unlock()
			bcancel()
		}()

		for i, p := range validProjects {
			if bctx.Err() != nil {
				break
			}
			srv := serversMap[p.ServerID]
			m.mu.Lock()
			be.currentProjectID = p.ID
			be.currentProjectName = p.Name
			m.mu.Unlock()
			m.emitBatch(be, "running", fmt.Sprintf("正在部署 (%d/%d)：%s", i+1, len(validProjects), p.Name))

			entry, err := m.launch(p, srv, p.Steps, false, "batch", batchID, "", "", nil)
			if err != nil {
				m.mu.Lock()
				be.completed++
				be.failed++
				m.mu.Unlock()
				m.emitBatch(be, "running", fmt.Sprintf("项目 %s 启动失败：%s", p.Name, err.Error()))
				if stopOnError {
					break
				}
				continue
			}

			m.mu.Lock()
			be.currentTaskID = entry.taskID
			m.mu.Unlock()

			// 等待子任务结束，或批量被取消时取消当前子任务
			select {
			case <-entry.done:
			case <-bctx.Done():
				entry.cancel()
				<-entry.done
			}

			m.mu.Lock()
			be.completed++
			if entry.finalStatus != "success" {
				be.failed++
			}
			failedNow := entry.finalStatus == "failed"
			m.mu.Unlock()

			if failedNow && stopOnError {
				break
			}
		}

		m.mu.Lock()
		completed := be.completed
		failed := be.failed
		canceled := bctx.Err() != nil
		m.mu.Unlock()

		finalStatus := "success"
		msg := "全部批量部署任务已成功完成"
		if canceled {
			finalStatus = "canceled"
			msg = "批量部署已取消"
		} else if failed > 0 {
			if completed-failed <= 0 {
				finalStatus = "failed"
				msg = fmt.Sprintf("批量部署结束，%d 个项目全部失败", failed)
			} else {
				finalStatus = "partial_failed"
				msg = fmt.Sprintf("批量部署结束，部分项目失败（失败 %d 个）", failed)
			}
		}
		m.emitBatchSummary(be, finalStatus, completed, failed, msg)
	}()

	return batchID, nil
}

func (m *Manager) emitBatch(be *batchEntry, status string, message string) {
	m.mu.Lock()
	ev := model.BatchStatusEvent{
		BatchID:            be.batchID,
		Status:             status,
		Total:              be.total,
		Completed:          be.completed,
		Failed:             be.failed,
		CurrentProjectID:   be.currentProjectID,
		CurrentProjectName: be.currentProjectName,
		Message:            message,
	}
	m.mu.Unlock()
	m.emit("batch:status", ev)
}

func (m *Manager) emitBatchSummary(be *batchEntry, status string, completed int, failed int, message string) {
	m.emit("batch:status", model.BatchStatusEvent{
		BatchID:  be.batchID,
		Status:   status,
		Total:    be.total,
		Completed: completed,
		Failed:   failed,
		Message:  message,
	})
}

// launch 内部启动一条任务（立即入库并注册到运行表）
func (m *Manager) launch(project model.Project, srv model.Server, steps []model.Step, skipBuild bool, triggerType string, batchID string, originRecordID string, initialArtifactName string, _ any) (*taskEntry, error) {
	taskID := uuid.NewString()
	ctx, cancel := context.WithCancel(context.Background())

	m.mu.Lock()
	if _, exists := m.projectRunning[project.ID]; exists {
		m.mu.Unlock()
		cancel()
		return nil, fmt.Errorf("项目「%s」正在部署中，请前往部署控制台查看", project.Name)
	}
	m.projectRunning[project.ID] = taskID
	m.mu.Unlock()

	cleanupRegistration := func() {
		cancel()
		m.mu.Lock()
		if m.projectRunning[project.ID] == taskID {
			delete(m.projectRunning, project.ID)
		}
		m.mu.Unlock()
	}

	if steps == nil {
		steps = make([]model.Step, 0)
	}
	snapJSON, _ := json.Marshal(steps)
	startTime := time.Now().Format(time.RFC3339Nano)

	collector := NewLogCollector(taskID, m.maxLogLines(), func(ev model.LogEvent) {
		m.emit("deploy:log", ev)
	})

	entry := &taskEntry{
		taskID: taskID,
		summary: model.TaskSummary{
			TaskID:      taskID,
			ProjectID:   project.ID,
			ProjectName: project.Name,
			ProjectType: project.Type,
			ServerName:  srv.Name,
			ServerHost:  srv.Host,
			Status:      "running",
			TotalSteps:  len(steps),
			StartTime:   startTime,
			TriggerType: triggerType,
			BatchID:     batchID,
		},
		log:    collector,
		cancel: cancel,
		done:   make(chan struct{}),
	}

	rec := &model.DeployRecord{
		ID:                taskID,
		ProjectID:         project.ID,
		ProjectName:       project.Name,
		ProjectType:       project.Type,
		ServerID:          srv.ID,
		ServerName:        srv.Name,
		ServerHost:        srv.Host,
		Status:            "running",
		CurrentStep:       0,
		TotalSteps:        len(steps),
		StepsSnapshotJSON: string(snapJSON),
		TriggerType:       triggerType,
		BatchID:           batchID,
		StartTime:         startTime,
	}
	if err := m.history.Insert(rec); err != nil {
		cleanupRegistration()
		return nil, fmt.Errorf("创建部署记录失败: %w", err)
	}
	_ = m.projects.UpdateDeployStatus(project.ID, "running", startTime)

	m.mu.Lock()
	m.running[taskID] = entry
	m.mu.Unlock()

	m.emit("deploy:status", model.TaskStatusEvent{
		TaskID:      taskID,
		ProjectID:   project.ID,
		ProjectName: project.Name,
		Status:      "running",
		StartTime:   startTime,
		TriggerType: triggerType,
		BatchID:     batchID,
	})

	var cleanupOnce sync.Once
	cleanupRunning := func(status string) {
		cleanupOnce.Do(func() {
			m.mu.Lock()
			delete(m.running, taskID)
			if m.projectRunning[project.ID] == taskID {
				delete(m.projectRunning, project.ID)
			}
			entry.finalStatus = status
			m.finishedLogs[taskID] = collector
			m.finishedOrder = append(m.finishedOrder, taskID)
			if len(m.finishedOrder) > 30 {
				oldest := m.finishedOrder[0]
				m.finishedOrder = m.finishedOrder[1:]
				delete(m.finishedLogs, oldest)
			}
			m.mu.Unlock()
		})
	}

	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		defer func() {
			if r := recover(); r != nil {
				_ = m.history.Finish(taskID, "failed", fmt.Sprintf("内部异常: %v", r), time.Now().Format(time.RFC3339Nano), 0, "")
				cleanupRunning("failed")
			}
			cleanupRunning(entry.finalStatus)
			cancel()
			close(entry.done)
		}()

		ex := &Execution{
			TaskID:              taskID,
			Project:             project,
			Server:              srv,
			Steps:               steps,
			SkipBuild:           skipBuild,
			TriggerType:         triggerType,
			BatchID:             batchID,
			OriginRecordID:      originRecordID,
			InitialArtifactName: initialArtifactName,
			StartTime:           startTime,
			Log:                 collector,
			OnStepStateChange: func(idx int, name string) {
				entry.setStep(idx, name)
			},
			OnTailControl: func(cancelFn func()) {
				entry.setStopTail(cancelFn)
			},
			BeforeStatusEvent: func(status string) {
				cleanupRunning(status)
			},
		}
		m.engine.Run(ctx, ex)
	}()

	return entry, nil
}

// CancelTask 取消运行中的任务
func (m *Manager) CancelTask(taskID string) error {
	m.mu.Lock()
	entry, ok := m.running[taskID]
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("任务不在运行中或已结束")
	}
	entry.cancel()
	return nil
}

// CancelBatch 取消批量任务：停止后续排队并取消当前正在执行的子任务
func (m *Manager) CancelBatch(batchID string) error {
	m.mu.Lock()
	be, ok := m.batches[batchID]
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("批量任务不存在或已结束")
	}
	be.cancel()
	m.mu.Lock()
	curTask := be.currentTaskID
	m.mu.Unlock()
	if curTask != "" {
		m.mu.Lock()
		if entry, ok := m.running[curTask]; ok {
			entry.cancel()
		}
		m.mu.Unlock()
	}
	return nil
}

// StopCurrentTail 仅停止当前日志观察步骤，并让部署正常完成
func (m *Manager) StopCurrentTail(taskID string) error {
	m.mu.Lock()
	entry, ok := m.running[taskID]
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("任务不在运行中")
	}
	stopFn := entry.getStopTail()
	if stopFn == nil {
		return fmt.Errorf("当前任务不在日志观察阶段")
	}
	stopFn()
	return nil
}

// ListRunningTasks 返回当前所有运行中任务摘要
func (m *Manager) ListRunningTasks() []model.TaskSummary {
	m.mu.Lock()
	entries := make([]*taskEntry, 0, len(m.running))
	for _, e := range m.running {
		entries = append(entries, e)
	}
	m.mu.Unlock()

	list := make([]model.TaskSummary, 0, len(entries))
	for _, e := range entries {
		list = append(list, e.getSummary())
	}
	return list
}

// GetTaskLogs 获取任务日志快照（内存中优先返回结构化事件，已结束久远的从数据库还原）
func (m *Manager) GetTaskLogs(taskID string) (*model.TaskLogsSnapshot, error) {
	m.mu.Lock()
	if entry, ok := m.running[taskID]; ok {
		col := entry.log
		m.mu.Unlock()
		logs, lastSeq := col.Snapshot()
		return &model.TaskLogsSnapshot{TaskID: taskID, Status: "running", Logs: logs, LastSeq: lastSeq, Steps: col.StepsSnapshot()}, nil
	}
	if col, ok := m.finishedLogs[taskID]; ok {
		m.mu.Unlock()
		logs, lastSeq := col.Snapshot()
		status := "success"
		errMsg := ""
		if rec, err := m.history.GetByID(taskID); err == nil && rec != nil {
			status = rec.Status
			errMsg = rec.ErrorMessage
		}
		return &model.TaskLogsSnapshot{TaskID: taskID, Status: status, Logs: logs, LastSeq: lastSeq, ErrorMessage: errMsg, Steps: col.StepsSnapshot()}, nil
	}
	m.mu.Unlock()

	rec, err := m.history.GetByID(taskID)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, fmt.Errorf("任务记录不存在: %s", taskID)
	}
	snapshot := make([]model.Step, 0)
	if rec.StepsSnapshotJSON != "" {
		_ = json.Unmarshal([]byte(rec.StepsSnapshotJSON), &snapshot)
	}

	logs := make([]model.LogEvent, 0)
	var seq int64
	currentStepIdx := -1
	currentStepID := ""
	lines := strings.Split(strings.TrimRight(rec.LogText, "\n"), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		seq++
		// 剥离落库时的 "[15:04:05] " 时间前缀（如果有）
		displayTime := ""
		text := line
		if len(line) > 11 && line[0] == '[' && line[9] == ']' {
			displayTime = line[1:9]
			text = line[11:]
		}

		// 落库文本未保存每行 stepIndex，按引擎输出的步骤分隔标记顺序还原步骤归属，保证按步骤过滤历史日志可用
		if idx, ok := parseStepHeaderIndex(text, snapshot); ok {
			currentStepIdx = idx
			currentStepID = ""
			if idx >= 0 && idx < len(snapshot) {
				currentStepID = snapshot[idx].ID
			}
		} else if strings.HasPrefix(text, "════") {
			currentStepIdx = -1
			currentStepID = ""
		}

		stream := "stdout"
		if strings.HasPrefix(text, "──") || strings.HasPrefix(text, "════") {
			stream = "system"
		}
		logs = append(logs, model.LogEvent{
			TaskID:    taskID,
			Seq:       seq,
			Time:      displayTime,
			StepID:    currentStepID,
			StepIndex: currentStepIdx,
			Stream:    stream,
			Line:      text,
		})
	}
	return &model.TaskLogsSnapshot{
		TaskID:       taskID,
		Status:       rec.Status,
		Logs:         logs,
		LastSeq:      seq,
		ErrorMessage: rec.ErrorMessage,
		Steps:        buildHistoryStepEvents(rec, seq),
	}, nil
}

// parseStepHeaderIndex 解析步骤开始/跳过标记行，返回对应的 0-based 步骤下标
func parseStepHeaderIndex(text string, snapshot []model.Step) (int, bool) {
	if strings.HasPrefix(text, "── 步骤 ") {
		rest := text[len("── 步骤 "):]
		slash := strings.IndexByte(rest, '/')
		if slash > 0 {
			if n, err := strconv.Atoi(rest[:slash]); err == nil && n >= 1 {
				return n - 1, true
			}
		}
		return 0, false
	}
	if strings.HasPrefix(text, "── 跳过步骤：") {
		rest := text[len("── 跳过步骤："):]
		if paren := strings.Index(rest, "（"); paren > 0 {
			name := rest[:paren]
			for i, s := range snapshot {
				if s.Name == name {
					return i, true
				}
			}
		}
	}
	return 0, false
}

// buildHistoryStepEvents 对重启后或不在内存的历史记录，根据状态与快照还原步骤条状态
func buildHistoryStepEvents(rec *model.DeployRecord, lastSeq int64) []model.StepEvent {
	snapshot := make([]model.Step, 0)
	if rec.StepsSnapshotJSON != "" {
		_ = json.Unmarshal([]byte(rec.StepsSnapshotJSON), &snapshot)
	}
	total := len(snapshot)
	if total == 0 {
		total = rec.TotalSteps
	}
	out := make([]model.StepEvent, 0, total)
	for i := 0; i < total; i++ {
		idx1 := i + 1
		id := ""
		name := ""
		enabled := true
		if i < len(snapshot) {
			id = snapshot[i].ID
			name = snapshot[i].Name
			enabled = snapshot[i].Enabled
		}
		st := "pending"
		if !enabled {
			st = "skipped"
		} else if rec.Status == "success" || rec.Status == "rolled_back" {
			st = "success"
		} else if rec.Status == "failed" {
			if rec.CurrentStep > 0 && idx1 == rec.CurrentStep {
				st = "failed"
			} else if rec.CurrentStep > 0 && idx1 < rec.CurrentStep {
				st = "success"
			}
		} else if rec.Status == "canceled" {
			if rec.CurrentStep > 0 && idx1 == rec.CurrentStep {
				st = "canceled"
			} else if rec.CurrentStep > 0 && idx1 < rec.CurrentStep {
				st = "success"
			}
		}
		out = append(out, model.StepEvent{
			TaskID: rec.ID, StepID: id, StepIndex: i, StepName: name, Status: st, Message: "",
		})
	}
	_ = lastSeq
	return out
}

// Rollback 对指定历史记录发起回滚部署
func (m *Manager) Rollback(recordID string) (string, error) {
	rec, err := m.history.GetByID(recordID)
	if err != nil {
		return "", err
	}
	if rec == nil {
		return "", fmt.Errorf("历史记录不存在")
	}
	srv, err := m.servers.GetByID(rec.ServerID)
	if err != nil || srv == nil {
		return "", fmt.Errorf("该次部署对应的服务器已不在服务器列表中，请重新添加后再回滚")
	}
	proj, steps, artifactName, err := BuildRollbackPlan(rec)
	if err != nil {
		return "", err
	}
	// 回滚时把 targetDir 变量指向远端目标目录，logFile 继承当前项目（若还在）
	if p, _ := m.projects.GetByID(rec.ProjectID); p != nil {
		proj.LogFile = p.LogFile
		proj.LocalPath = p.LocalPath
	}
	entry, err := m.launch(proj, *srv, steps, false, "rollback", "", rec.ID, artifactName, nil)
	if err != nil {
		return "", err
	}
	return entry.taskID, nil
}

// Shutdown 取消所有运行中任务与批量任务，最多等待 3 秒让日志落库收尾
func (m *Manager) Shutdown() {
	m.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(m.running))
	for _, e := range m.running {
		cancels = append(cancels, e.cancel)
	}
	for _, b := range m.batches {
		b.cancel()
	}
	m.mu.Unlock()

	for _, c := range cancels {
		c()
	}

	doneCh := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(doneCh)
	}()

	select {
	case <-doneCh:
	case <-time.After(3 * time.Second):
	}
}
