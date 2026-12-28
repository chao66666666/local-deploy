// Author: zhangmengchao

package model

// AppSettings 应用全局设置
type AppSettings struct {
	MvnArgs                string   `json:"mvnArgs"`
	DefaultTailDurationSec int      `json:"defaultTailDurationSec"`
	MaxLogLines            int      `json:"maxLogLines"`
	DefaultKeepBackups     int      `json:"defaultKeepBackups"`
	RecentLogPaths         []string `json:"recentLogPaths"`
	ThemeMode              string   `json:"themeMode"`
}

// DataInfo 数据目录与版本信息
type DataInfo struct {
	DBPath  string `json:"dbPath"`
	DataDir string `json:"dataDir"`
	Version string `json:"version"`
}

// ImportResult 配置导入结果
type ImportResult struct {
	ServersAdded  int    `json:"serversAdded"`
	ServersReused int    `json:"serversReused"`
	ProjectsAdded int    `json:"projectsAdded"`
	Message       string `json:"message"`
}
