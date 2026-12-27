// Author: zhangmengchao

package model

// Project 数据库实体
type Project struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Type             string   `json:"type"`
	Tag              string   `json:"tag"`
	LocalPath        string   `json:"localPath"`
	ServerID         string   `json:"serverId"`
	TargetDir        string   `json:"targetDir"`
	LogFile          string   `json:"logFile"`
	AutoGitPull      bool     `json:"autoGitPull"`
	Steps            []Step   `json:"steps"`
	StepsJSON        string   `json:"-"`
	SortOrder        int      `json:"sortOrder"`
	LastDeployStatus string   `json:"lastDeployStatus"`
	LastDeployAt     *string  `json:"lastDeployAt"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        string   `json:"updatedAt"`
}

// ProjectInput 前端保存项目入参
type ProjectInput struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Tag         string `json:"tag"`
	LocalPath   string `json:"localPath"`
	ServerID    string `json:"serverId"`
	TargetDir   string `json:"targetDir"`
	LogFile     string `json:"logFile"`
	AutoGitPull bool   `json:"autoGitPull"`
	Steps       []Step `json:"steps"`
	SortOrder   int    `json:"sortOrder"`
}

// ProjectDTO 列表/详情返回给前端的项目视图
type ProjectDTO struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Type             string  `json:"type"`
	Tag              string  `json:"tag"`
	LocalPath        string  `json:"localPath"`
	ServerID         string  `json:"serverId"`
	ServerName       string  `json:"serverName"`
	ServerHost       string  `json:"serverHost"`
	ServerUsername   string  `json:"serverUsername"`
	TargetDir        string  `json:"targetDir"`
	LogFile          string  `json:"logFile"`
	AutoGitPull      bool    `json:"autoGitPull"`
	Steps            []Step  `json:"steps"`
	SortOrder        int     `json:"sortOrder"`
	LastDeployStatus string  `json:"lastDeployStatus"`
	LastDeployAt     *string `json:"lastDeployAt"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`
}

// PresetInfo 模板元数据
type PresetInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	AccentColor string `json:"accentColor"`
}

// PresetInput 生成预设步骤的可选参数
type PresetInput struct {
	LocalPath        string `json:"localPath"`
	TargetDir        string `json:"targetDir"`
	LogFile          string `json:"logFile"`
	BuildCommand     string `json:"buildCommand"`
	ArtifactPattern  string `json:"artifactPattern"`
	RemoteScript     string `json:"remoteScript"`
	TailDurationSec  int    `json:"tailDurationSec"`
	KeepBackups      int    `json:"keepBackups"`
	UseSudo          bool   `json:"useSudo"`
}

// AnalyzeResult 本地目录自动识别结果
type AnalyzeResult struct {
	Exists            bool     `json:"exists"`
	DetectedType      string   `json:"detectedType"` // springboot | web_dist | web_html | python | ""
	SuggestedName     string   `json:"suggestedName"`
	PackageScripts    []string `json:"packageScripts"`
	DefaultArtifact   string   `json:"defaultArtifact"`
	HasDist           bool     `json:"hasDist"`
	HasRootIndexHTML  bool     `json:"hasRootIndexHTML"`
	HasRequirements   bool     `json:"hasRequirements"`
	HintMessage       string   `json:"hintMessage"`
}
