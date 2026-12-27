// Author: zhangmengchao

package model

// DeployRecord 数据库部署历史实体
type DeployRecord struct {
	ID                string  `json:"id"`
	ProjectID         string  `json:"projectId"`
	ProjectName       string  `json:"projectName"`
	ProjectType       string  `json:"projectType"`
	ServerID          string  `json:"serverId"`
	ServerName        string  `json:"serverName"`
	ServerHost        string  `json:"serverHost"`
	Status            string  `json:"status"`
	CurrentStep       int     `json:"currentStep"`
	TotalSteps        int     `json:"totalSteps"`
	StepsSnapshotJSON string  `json:"-"`
	ErrorMessage      string  `json:"errorMessage"`
	TriggerType       string  `json:"triggerType"`
	BatchID           string  `json:"batchId"`
	BackupPath        string  `json:"backupPath"`
	StartTime         string  `json:"startTime"`
	EndTime           *string `json:"endTime"`
	DurationMs        int64   `json:"durationMs"`
	LogText           string  `json:"-"`
}

// DeployRecordDTO 历史列表项（不含大字段）
type DeployRecordDTO struct {
	ID          string  `json:"id"`
	ProjectID   string  `json:"projectId"`
	ProjectName string  `json:"projectName"`
	ProjectType string  `json:"projectType"`
	ServerID    string  `json:"serverId"`
	ServerName  string  `json:"serverName"`
	ServerHost  string  `json:"serverHost"`
	Status      string  `json:"status"`
	CurrentStep int     `json:"currentStep"`
	TotalSteps  int     `json:"totalSteps"`
	ErrorMessage string `json:"errorMessage"`
	TriggerType string  `json:"triggerType"`
	BatchID     string  `json:"batchId"`
	BackupPath  string  `json:"backupPath"`
	StartTime   string  `json:"startTime"`
	EndTime     *string `json:"endTime"`
	DurationMs  int64   `json:"durationMs"`
}

// DeployRecordDetail 历史详情（显式平铺字段，保证 TS 绑定生成稳定）
type DeployRecordDetail struct {
	ID            string  `json:"id"`
	ProjectID     string  `json:"projectId"`
	ProjectName   string  `json:"projectName"`
	ProjectType   string  `json:"projectType"`
	ServerID      string  `json:"serverId"`
	ServerName    string  `json:"serverName"`
	ServerHost    string  `json:"serverHost"`
	Status        string  `json:"status"`
	CurrentStep   int     `json:"currentStep"`
	TotalSteps    int     `json:"totalSteps"`
	ErrorMessage  string  `json:"errorMessage"`
	TriggerType   string  `json:"triggerType"`
	BatchID       string  `json:"batchId"`
	BackupPath    string  `json:"backupPath"`
	StartTime     string  `json:"startTime"`
	EndTime       *string `json:"endTime"`
	DurationMs    int64   `json:"durationMs"`
	LogText       string  `json:"logText"`
	Steps         []Step  `json:"steps"`
}

// HistoryFilter 历史查询过滤条件
type HistoryFilter struct {
	ProjectID string `json:"projectId"`
	Status    string `json:"status"`
	Keyword   string `json:"keyword"`
	Limit     int    `json:"limit"`
	Offset    int    `json:"offset"`
}

// TaskSummary 运行中任务摘要
type TaskSummary struct {
	TaskID          string `json:"taskId"`
	ProjectID       string `json:"projectId"`
	ProjectName     string `json:"projectName"`
	ProjectType     string `json:"projectType"`
	ServerName      string `json:"serverName"`
	ServerHost      string `json:"serverHost"`
	Status          string `json:"status"`
	CurrentStepName string `json:"currentStepName"`
	CurrentStepIndex int   `json:"currentStepIndex"`
	TotalSteps      int    `json:"totalSteps"`
	StartTime       string `json:"startTime"`
	TriggerType     string `json:"triggerType"`
	BatchID         string `json:"batchId"`
}

// TaskLogsSnapshot 任务日志快照
type TaskLogsSnapshot struct {
	TaskID       string      `json:"taskId"`
	Status       string      `json:"status"`
	Logs         []LogEvent  `json:"logs"`
	LastSeq      int64       `json:"lastSeq"`
	ErrorMessage string      `json:"errorMessage"`
	Steps        []StepEvent `json:"steps"`
}

// LogEvent 部署实时日志事件
type LogEvent struct {
	TaskID    string `json:"taskId"`
	Seq       int64  `json:"seq"`
	Time      string `json:"time"`
	StepID    string `json:"stepId"`
	StepIndex int    `json:"stepIndex"`
	Stream    string `json:"stream"` // stdout | stderr | system | tail
	Line      string `json:"line"`
}

// StepEvent 步骤状态变更事件
type StepEvent struct {
	TaskID     string `json:"taskId"`
	StepID     string `json:"stepId"`
	StepIndex  int    `json:"stepIndex"`
	StepName   string `json:"stepName"`
	Status     string `json:"status"` // pending | running | success | failed | skipped | canceled
	DurationMs int64  `json:"durationMs"`
	Message    string `json:"message"`
}

// ProgressEvent 文件上传进度事件
type ProgressEvent struct {
	TaskID        string  `json:"taskId"`
	StepID        string  `json:"stepId"`
	FileName      string  `json:"fileName"`
	UploadedBytes int64   `json:"uploadedBytes"`
	TotalBytes    int64   `json:"totalBytes"`
	SpeedBps      float64 `json:"speedBps"`
	Percent       float64 `json:"percent"`
}

// TaskStatusEvent 任务整体状态变更事件
type TaskStatusEvent struct {
	TaskID      string `json:"taskId"`
	ProjectID   string `json:"projectId"`
	ProjectName string `json:"projectName"`
	Status      string `json:"status"`
	ErrorMessage string `json:"errorMessage"`
	StartTime   string `json:"startTime"`
	EndTime     string `json:"endTime"`
	DurationMs  int64  `json:"durationMs"`
	TriggerType string `json:"triggerType"`
	BatchID     string `json:"batchId"`
}

// BatchStatusEvent 批量部署进度事件
type BatchStatusEvent struct {
	BatchID            string `json:"batchId"`
	Status             string `json:"status"` // running | success | partial_failed | failed | canceled
	Total              int    `json:"total"`
	Completed          int    `json:"completed"`
	Failed             int    `json:"failed"`
	CurrentProjectID   string `json:"currentProjectId"`
	CurrentProjectName string `json:"currentProjectName"`
	Message            string `json:"message"`
}

// TailLogEvent 独立远程日志会话日志事件
type TailLogEvent struct {
	SessionID string `json:"sessionId"`
	Seq       int64  `json:"seq"`
	Line      string `json:"line"`
	Time      string `json:"time"`
}

// TailStatusEvent 独立远程日志会话状态事件
type TailStatusEvent struct {
	SessionID string `json:"sessionId"`
	Running   bool   `json:"running"`
	Message   string `json:"message"`
}
