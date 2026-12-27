// Author: zhangmengchao

package model

// Step 流水线的单个原子步骤，StepsJSON 是持久化的唯一事实来源。
type Step struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	Type            string           `json:"type"` // local_cmd | package | upload | remote_cmd | tail_log
	Group           string           `json:"group"` // build | upload | deploy | log | custom
	Enabled         bool             `json:"enabled"`
	ContinueOnError bool             `json:"continueOnError"`
	Local           *LocalCmdParams  `json:"local,omitempty"`
	Pkg             *PackageParams   `json:"pkg,omitempty"`
	Upload          *UploadParams    `json:"upload,omitempty"`
	Remote          *RemoteCmdParams `json:"remote,omitempty"`
	Tail            *TailParams      `json:"tail,omitempty"`
}

// LocalCmdParams 本地命令执行参数
type LocalCmdParams struct {
	Command    string `json:"command"`
	Shell      string `json:"shell"` // cmd | powershell
	TimeoutSec int    `json:"timeoutSec"`
}

// PackageParams 本地收集/打包产物参数
type PackageParams struct {
	Items       []string `json:"items"`
	Excludes    []string `json:"excludes"`
	Mode        string   `json:"mode"` // auto | archive | raw
	ArchiveName string   `json:"archiveName"`
}

// UploadParams 上传到服务器并安全落位参数
type UploadParams struct {
	Source       string `json:"source"`
	RemoteDir    string `json:"remoteDir"`
	RemoteName   string `json:"remoteName"`
	Extract      bool   `json:"extract"`
	Backup       bool   `json:"backup"`
	KeepBackups  int    `json:"keepBackups"`
	CleanTarget  bool   `json:"cleanTarget"`
	UseSudo      bool   `json:"useSudo"`
}

// RemoteCmdParams 远程执行 Shell 参数
type RemoteCmdParams struct {
	Script     string `json:"script"`
	WorkDir    string `json:"workDir"`
	UseSudo    bool   `json:"useSudo"`
	TimeoutSec int    `json:"timeoutSec"`
}

// TailParams 实时日志观察参数
type TailParams struct {
	Command       string `json:"command"`
	DurationSec   int    `json:"durationSec"`
	FailOnPattern string `json:"failOnPattern"`
}
