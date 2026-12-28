// Author: zhangmengchao

package service

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/application"

	"local-deploy/internal/model"
	"local-deploy/internal/security"
	"local-deploy/internal/store"
)

const (
	settingsKey      = "app_settings"
	defaultThemeMode = "dark"
)

type SettingService struct {
	db       *sql.DB
	dataDir  string
	servers  *store.ServerRepo
	projects *store.ProjectRepo
	settings *store.SettingRepo
}

func NewSettingService(db *sql.DB, dataDir string, servers *store.ServerRepo, projects *store.ProjectRepo, settings *store.SettingRepo) *SettingService {
	return &SettingService{
		db:       db,
		dataDir:  dataDir,
		servers:  servers,
		projects: projects,
		settings: settings,
	}
}

func defaultSettings() model.AppSettings {
	return model.AppSettings{
		MvnArgs:                "-DskipTests",
		DefaultTailDurationSec: 60,
		MaxLogLines:            10000,
		DefaultKeepBackups:     5,
		RecentLogPaths:         make([]string, 0),
		ThemeMode:              defaultThemeMode,
	}
}

func isValidThemeMode(mode string) bool {
	return mode == "light" || mode == "dark" || mode == "system"
}

func normalizeThemeMode(mode string) string {
	mode = strings.TrimSpace(mode)
	if isValidThemeMode(mode) {
		return mode
	}
	return defaultThemeMode
}

func (s *SettingService) GetSettings() (model.AppSettings, error) {
	res := defaultSettings()
	err := s.settings.GetJSON(settingsKey, &res)
	if err != nil {
		return res, err
	}
	if res.RecentLogPaths == nil {
		res.RecentLogPaths = make([]string, 0)
	}
	res.ThemeMode = normalizeThemeMode(res.ThemeMode)
	return res, nil
}

func (s *SettingService) SaveSettings(input model.AppSettings) error {
	if input.DefaultTailDurationSec < 0 {
		return fmt.Errorf("默认日志观察时长不能为负数")
	}
	if input.MaxLogLines < 100 {
		input.MaxLogLines = 100
	}
	if input.MaxLogLines > 100000 {
		input.MaxLogLines = 100000
	}
	if input.DefaultKeepBackups < 0 {
		input.DefaultKeepBackups = 0
	}
	if len(input.RecentLogPaths) > 20 {
		input.RecentLogPaths = input.RecentLogPaths[:20]
	}
	if strings.TrimSpace(input.ThemeMode) == "" || input.RecentLogPaths == nil {
		cur, err := s.GetSettings()
		if err != nil {
			return err
		}
		if strings.TrimSpace(input.ThemeMode) == "" {
			// 全局默认参数表单保存时不携带主题字段，保留数据库中已有的主题设置
			input.ThemeMode = cur.ThemeMode
		}
		if input.RecentLogPaths == nil {
			// 表单未提交最近日志路径时保留原有记录，仅显式传空数组才清空
			input.RecentLogPaths = cur.RecentLogPaths
		}
	} else {
		input.ThemeMode = normalizeThemeMode(input.ThemeMode)
	}
	if input.RecentLogPaths == nil {
		input.RecentLogPaths = make([]string, 0)
	}
	return s.settings.SetJSON(settingsKey, input)
}

// SetThemeMode 单独持久化外观主题到 SQLite，不影响其它全局参数
func (s *SettingService) SetThemeMode(themeMode string) error {
	themeMode = strings.TrimSpace(themeMode)
	if !isValidThemeMode(themeMode) {
		return fmt.Errorf("不支持的主题模式: %s", themeMode)
	}
	cfg, err := s.GetSettings()
	if err != nil {
		return err
	}
	cfg.ThemeMode = themeMode
	return s.settings.SetJSON(settingsKey, cfg)
}

// RememberLogPath 记忆用户在远程日志中心输入过的路径（供 StartTail 或前端保存时调用）
func (s *SettingService) RememberLogPath(p string) {
	p = strings.TrimSpace(p)
	if p == "" {
		return
	}
	cfg, err := s.GetSettings()
	if err != nil {
		return
	}
	next := []string{p}
	for _, item := range cfg.RecentLogPaths {
		if item != p {
			next = append(next, item)
		}
	}
	if len(next) > 20 {
		next = next[:20]
	}
	cfg.RecentLogPaths = next
	_ = s.settings.SetJSON(settingsKey, cfg)
}

func (s *SettingService) GetDataInfo() (*model.DataInfo, error) {
	return &model.DataInfo{
		DBPath:  filepath.Join(s.dataDir, "deploy.db"),
		DataDir: s.dataDir,
		Version: "1.0.0",
	}, nil
}

// ChangeDataDir 将当前数据迁移到新的数据目录并写入目录指针（重启后生效）。
// 迁移前会把 WAL 日志刷回主库，再复制 deploy.db 到新目录（覆盖目标目录中的同名数据库文件）。
func (s *SettingService) ChangeDataDir(newDir string) (*model.DataInfo, error) {
	newDir = strings.TrimSpace(newDir)
	if newDir == "" {
		return nil, fmt.Errorf("请选择新的数据目录")
	}
	if !filepath.IsAbs(newDir) {
		return nil, fmt.Errorf("数据目录必须是绝对路径: %s", newDir)
	}
	newDir = filepath.Clean(newDir)
	if store.SamePath(newDir, s.dataDir) {
		return nil, fmt.Errorf("新数据目录与当前数据目录相同，无需更改")
	}
	if err := os.MkdirAll(newDir, 0755); err != nil {
		return nil, fmt.Errorf("创建新数据目录失败: %w", err)
	}

	// 把 WAL 中尚未落盘的数据刷回主库，保证复制的 deploy.db 是完整数据
	if err := s.checkpointWAL(); err != nil {
		return nil, err
	}

	srcDB := filepath.Join(s.dataDir, "deploy.db")
	dstDB := filepath.Join(newDir, "deploy.db")
	// 目标目录可能残留旧的 WAL/SHM 文件，必须先清理，避免干扰新库
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(dstDB + suffix); err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("清理目标目录旧文件失败: %w", err)
		}
	}
	if err := copyFile(srcDB, dstDB); err != nil {
		return nil, fmt.Errorf("复制数据库文件失败: %w", err)
	}
	if err := store.WriteDataDirPointer(newDir); err != nil {
		return nil, err
	}
	return &model.DataInfo{
		DBPath:  dstDB,
		DataDir: newDir,
		Version: "1.0.0",
	}, nil
}

// checkpointWAL 把 WAL 日志完整刷回主库；若数据库正被占用则重试几次后报错
func (s *SettingService) checkpointWAL() error {
	for i := 0; i < 5; i++ {
		var busy, logFrames, checkpointed int
		err := s.db.QueryRow(`PRAGMA wal_checkpoint(TRUNCATE);`).Scan(&busy, &logFrames, &checkpointed)
		if err != nil {
			return fmt.Errorf("刷新数据库 WAL 失败: %w", err)
		}
		if busy == 0 {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("数据库当前正被占用，无法完成数据迁移，请等待正在运行的部署任务结束后重试")
}

// RestartApp 启动新实例并退出当前实例（更改数据目录后让新路径生效）
func (s *SettingService) RestartApp() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取程序路径失败: %w", err)
	}
	cmd := exec.Command(exe)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动新实例失败: %w", err)
	}
	_ = cmd.Process.Release()
	go func() {
		time.Sleep(600 * time.Millisecond)
		if app := application.Get(); app != nil {
			app.Quit()
		}
	}()
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

type exportServer struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Host           string `json:"host"`
	Port           int    `json:"port"`
	Username       string `json:"username"`
	AuthType       string `json:"authType"`
	Password       string `json:"password"`
	PrivateKeyPath string `json:"privateKeyPath"`
	Passphrase     string `json:"passphrase"`
	SudoPassword   string `json:"sudoPassword"`
	Remark         string `json:"remark"`
}

type exportProject struct {
	Name        string       `json:"name"`
	Type        string       `json:"type"`
	Tag         string       `json:"tag"`
	LocalPath   string       `json:"localPath"`
	ServerID    string       `json:"serverId"`
	TargetDir   string       `json:"targetDir"`
	LogFile     string       `json:"logFile"`
	AutoGitPull bool         `json:"autoGitPull"`
	Steps       []model.Step `json:"steps"`
}

type exportFile struct {
	Version    int             `json:"version"`
	ExportedAt string          `json:"exportedAt"`
	Servers    []exportServer  `json:"servers"`
	Projects   []exportProject `json:"projects"`
}

func (s *SettingService) ExportConfig(includePasswords bool) (string, error) {
	srvs, err := s.servers.List()
	if err != nil {
		return "", err
	}
	projs, err := s.projects.List()
	if err != nil {
		return "", err
	}

	out := exportFile{
		Version:    1,
		ExportedAt: time.Now().Format(time.RFC3339),
		Servers:    make([]exportServer, 0, len(srvs)),
		Projects:   make([]exportProject, 0, len(projs)),
	}
	for _, srv := range srvs {
		es := exportServer{
			ID:             srv.ID,
			Name:           srv.Name,
			Host:           srv.Host,
			Port:           srv.Port,
			Username:       srv.Username,
			AuthType:       srv.AuthType,
			PrivateKeyPath: srv.PrivateKeyPath,
			Remark:         srv.Remark,
		}
		if includePasswords {
			if es.Password, err = security.DecryptString(srv.PasswordEnc); err != nil {
				return "", fmt.Errorf("解密服务器 %s 密码失败: %w", srv.Name, err)
			}
			if es.Passphrase, err = security.DecryptString(srv.PassphraseEnc); err != nil {
				return "", fmt.Errorf("解密服务器 %s 密钥口令失败: %w", srv.Name, err)
			}
			if es.SudoPassword, err = security.DecryptString(srv.SudoPasswordEnc); err != nil {
				return "", fmt.Errorf("解密服务器 %s sudo 密码失败: %w", srv.Name, err)
			}
		}
		out.Servers = append(out.Servers, es)
	}
	for _, p := range projs {
		steps := p.Steps
		if steps == nil {
			steps = make([]model.Step, 0)
		}
		out.Projects = append(out.Projects, exportProject{
			Name:        p.Name,
			Type:        p.Type,
			Tag:         p.Tag,
			LocalPath:   p.LocalPath,
			ServerID:    p.ServerID,
			TargetDir:   p.TargetDir,
			LogFile:     p.LogFile,
			AutoGitPull: p.AutoGitPull,
			Steps:       steps,
		})
	}

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", err
	}
	defaultName := "local-deploy-config-" + time.Now().Format("20060102-150405") + ".json"
	savePath, err := application.Get().Dialog.SaveFile().
		SetFilename(defaultName).
		SetButtonText("导出").
		AddFilter("JSON 配置文件 (*.json)", "*.json").
		PromptForSingleSelection()
	if err != nil {
		if isDialogCancelErr(err) {
			return "", nil
		}
		return "", err
	}
	if savePath == "" || savePath == "." {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(savePath), ".json") {
		savePath += ".json"
	}
	if err := os.WriteFile(savePath, data, 0600); err != nil {
		return "", fmt.Errorf("写入配置文件失败: %w", err)
	}
	return savePath, nil
}

func (s *SettingService) ImportConfig() (*model.ImportResult, error) {
	openPath, err := application.Get().Dialog.OpenFile().
		SetTitle("选择要导入的配置 JSON 文件").
		AddFilter("JSON 配置文件 (*.json)", "*.json").
		CanChooseFiles(true).CanChooseDirectories(false).
		PromptForSingleSelection()
	if err != nil {
		if isDialogCancelErr(err) {
			return nil, nil
		}
		return nil, err
	}
	if openPath == "" || openPath == "." {
		return nil, nil
	}
	raw, err := os.ReadFile(openPath)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}
	var in exportFile
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("配置文件 JSON 格式不正确: %w", err)
	}

	now := time.Now().Format(time.RFC3339Nano)
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	idMap := make(map[string]string)
	serversAdded, serversReused := 0, 0
	emptyPasswordCount := 0

	// 预读已有服务器用于 (host, port, username) 匹配
	existingServers, err := s.servers.List()
	if err != nil {
		return nil, err
	}
	type srvKey struct {
		host string
		port int
		user string
	}
	keyMap := make(map[srvKey]string)
	for _, es := range existingServers {
		keyMap[srvKey{es.Host, es.Port, es.Username}] = es.ID
	}

	for _, es := range in.Servers {
		port := es.Port
		if port <= 0 {
			port = 22
		}
		authType := es.AuthType
		if authType == "" {
			authType = "password"
		}
		name := es.Name
		if name == "" {
			name = es.Host
		}
		k := srvKey{strings.TrimSpace(es.Host), port, strings.TrimSpace(es.Username)}
		if existID, ok := keyMap[k]; ok {
			if es.ID != "" {
				idMap[es.ID] = existID
			}
			serversReused++
			continue
		}

		newID := uuid.NewString()
		var pwdEnc, passEnc, sudoEnc string
		if es.Password != "" {
			if pwdEnc, err = security.EncryptString(es.Password); err != nil {
				return nil, err
			}
		} else if authType == "password" {
			emptyPasswordCount++
		}
		if es.Passphrase != "" {
			if passEnc, err = security.EncryptString(es.Passphrase); err != nil {
				return nil, err
			}
		}
		if es.SudoPassword != "" {
			if sudoEnc, err = security.EncryptString(es.SudoPassword); err != nil {
				return nil, err
			}
		}
		_, err = tx.Exec(`
			INSERT INTO servers (id, name, host, port, username, auth_type, password_enc, private_key_path, passphrase_enc, sudo_password_enc, remark, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, newID, name, es.Host, port, es.Username, authType, pwdEnc, es.PrivateKeyPath, passEnc, sudoEnc, es.Remark, now, now)
		if err != nil {
			return nil, fmt.Errorf("导入服务器 %s 失败: %w", name, err)
		}
		keyMap[k] = newID
		if es.ID != "" {
			idMap[es.ID] = newID
		}
		serversAdded++
	}

	existingProjects, err := s.projects.List()
	if err != nil {
		return nil, err
	}
	nameSet := make(map[string]bool)
	for _, p := range existingProjects {
		nameSet[p.Name] = true
	}

	projectsAdded := 0
	skippedProjects := make([]string, 0)
	for _, ep := range in.Projects {
		newSrvID := idMap[ep.ServerID]
		if newSrvID == "" {
			skippedProjects = append(skippedProjects, ep.Name)
			continue
		}
		name := ep.Name
		if nameSet[name] {
			name = ep.Name + "(导入)"
			idx := 2
			for nameSet[name] {
				name = fmt.Sprintf("%s(导入%d)", ep.Name, idx)
				idx++
			}
		}
		nameSet[name] = true
		steps := ep.Steps
		if steps == nil {
			steps = make([]model.Step, 0)
		}
		stepsJSON, _ := json.Marshal(steps)
		_, err := tx.Exec(`
			INSERT INTO projects (id, name, type, tag, local_path, server_id, target_dir, log_file, auto_git_pull, steps_json, sort_order, last_deploy_status, last_deploy_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(sort_order),0)+1 FROM projects), '', NULL, ?, ?)
		`, uuid.NewString(), name, ep.Type, ep.Tag, ep.LocalPath, newSrvID, ep.TargetDir, ep.LogFile, ep.AutoGitPull, string(stepsJSON), now, now)
		if err != nil {
			return nil, fmt.Errorf("导入项目 %s 失败: %w", ep.Name, err)
		}
		projectsAdded++
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "成功新增服务器 %d 台、复用已有服务器 %d 台、新增项目 %d 个。", serversAdded, serversReused, projectsAdded)
	if emptyPasswordCount > 0 {
		fmt.Fprintf(&b, "\n注意：有 %d 台新导入的服务器未包含密码，请到「服务器管理」中补充密码。", emptyPasswordCount)
	}
	if len(skippedProjects) > 0 {
		fmt.Fprintf(&b, "\n以下 %d 个项目因未找到对应的目标服务器被跳过：%s", len(skippedProjects), strings.Join(skippedProjects, "、"))
	}

	return &model.ImportResult{
		ServersAdded:  serversAdded,
		ServersReused: serversReused,
		ProjectsAdded: projectsAdded,
		Message:       b.String(),
	}, nil
}
