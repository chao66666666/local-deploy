// Author: zhangmengchao

package service

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"local-deploy/internal/model"
	"local-deploy/internal/pipeline"
	"local-deploy/internal/store"
)

type DeployService struct {
	manager *pipeline.Manager
	history *store.HistoryRepo
	dbClose func() error
}

func NewDeployService(manager *pipeline.Manager, history *store.HistoryRepo, dbClose func() error) *DeployService {
	return &DeployService{manager: manager, history: history, dbClose: dbClose}
}

// ServiceShutdown 应用退出时取消所有运行任务并落库日志，最后关闭数据库
func (s *DeployService) ServiceShutdown() error {
	s.manager.Shutdown()
	if s.dbClose != nil {
		_ = s.dbClose()
	}
	return nil
}

func (s *DeployService) StartDeploy(projectID string, skipBuild bool) (string, error) {
	return s.manager.StartProject(projectID, skipBuild)
}

func (s *DeployService) BatchDeploy(projectIDs []string, stopOnError bool) (string, error) {
	return s.manager.BatchDeploy(projectIDs, stopOnError)
}

func (s *DeployService) CancelTask(taskID string) error {
	return s.manager.CancelTask(taskID)
}

func (s *DeployService) CancelBatch(batchID string) error {
	return s.manager.CancelBatch(batchID)
}

func (s *DeployService) StopCurrentTail(taskID string) error {
	return s.manager.StopCurrentTail(taskID)
}

func (s *DeployService) ListRunningTasks() ([]model.TaskSummary, error) {
	list := s.manager.ListRunningTasks()
	if list == nil {
		list = make([]model.TaskSummary, 0)
	}
	return list, nil
}

func (s *DeployService) GetTaskLogs(taskID string) (*model.TaskLogsSnapshot, error) {
	return s.manager.GetTaskLogs(taskID)
}

func (s *DeployService) ListHistory(filter model.HistoryFilter) ([]model.DeployRecordDTO, error) {
	return s.history.List(filter)
}

func (s *DeployService) GetHistoryDetail(id string) (*model.DeployRecordDetail, error) {
	rec, err := s.history.GetByID(id)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, fmt.Errorf("部署记录不存在")
	}
	steps := make([]model.Step, 0)
	if rec.StepsSnapshotJSON != "" {
		_ = json.Unmarshal([]byte(rec.StepsSnapshotJSON), &steps)
	}
	return &model.DeployRecordDetail{
		ID:           rec.ID,
		ProjectID:    rec.ProjectID,
		ProjectName:  rec.ProjectName,
		ProjectType:  rec.ProjectType,
		ServerID:     rec.ServerID,
		ServerName:   rec.ServerName,
		ServerHost:   rec.ServerHost,
		Status:       rec.Status,
		CurrentStep:  rec.CurrentStep,
		TotalSteps:   rec.TotalSteps,
		ErrorMessage: rec.ErrorMessage,
		TriggerType:  rec.TriggerType,
		BatchID:      rec.BatchID,
		BackupPath:   rec.BackupPath,
		StartTime:    rec.StartTime,
		EndTime:      rec.EndTime,
		DurationMs:   rec.DurationMs,
		LogText:      rec.LogText,
		Steps:        steps,
	}, nil
}

func (s *DeployService) Rollback(recordID string) (string, error) {
	return s.manager.Rollback(recordID)
}

func (s *DeployService) ExportTaskLog(recordID string) (string, error) {
	rec, err := s.history.GetByID(recordID)
	if err != nil {
		return "", err
	}
	if rec == nil {
		return "", fmt.Errorf("部署记录不存在")
	}
	text := rec.LogText
	if rec.Status == "running" {
		snap, err := s.manager.GetTaskLogs(recordID)
		if err == nil && snap != nil {
			var sb strings.Builder
			for _, ev := range snap.Logs {
				sb.WriteString(ev.Line)
				sb.WriteByte('\n')
			}
			text = sb.String()
		}
	}
	if text == "" {
		text = "（该任务暂无日志）\n"
	}

	datePart := strings.ReplaceAll(strings.ReplaceAll(rec.StartTime[:minInt(10, len(rec.StartTime))], "-", ""), " ", "")
	baseName := fmt.Sprintf("LocalDeploy-%s-%s-%s.log", sanitizeFilename(rec.ProjectName), rec.Status, datePart)
	savePath, err := application.Get().Dialog.SaveFile().
		SetFilename(baseName).
		SetButtonText("导出").
		AddFilter("日志文件 (*.log)", "*.log").
		PromptForSingleSelection()
	if err != nil {
		if isDialogCancelErr(err) {
			return "", nil
		}
		return "", fmt.Errorf("打开保存对话框失败: %w", err)
	}
	if savePath == "" || savePath == "." {
		return "", nil
	}
	if err := os.WriteFile(savePath, []byte(text), 0644); err != nil {
		return "", fmt.Errorf("写入日志文件失败: %w", err)
	}
	return savePath, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func sanitizeFilename(s string) string {
	r := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	return r.Replace(s)
}
