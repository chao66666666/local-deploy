// Author: zhangmengchao

package service

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"local-deploy/internal/model"
	"local-deploy/internal/presets"
	"local-deploy/internal/store"
)

type ProjectService struct {
	projects *store.ProjectRepo
	servers  *store.ServerRepo
	settings *store.SettingRepo
}

func NewProjectService(projects *store.ProjectRepo, servers *store.ServerRepo, settings *store.SettingRepo) *ProjectService {
	return &ProjectService{projects: projects, servers: servers, settings: settings}
}

func (s *ProjectService) ListProjects() ([]model.ProjectDTO, error) {
	return s.projects.ListDTOs()
}

func (s *ProjectService) GetProject(id string) (*model.ProjectDTO, error) {
	p, err := s.projects.GetByID(id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fmt.Errorf("项目不存在: %s", id)
	}
	dto := toProjectDTO(p)
	if srv, err := s.servers.GetByID(p.ServerID); err == nil && srv != nil {
		dto.ServerName = srv.Name
		dto.ServerHost = srv.Host
		dto.ServerUsername = srv.Username
	}
	return &dto, nil
}

func toProjectDTO(p *model.Project) model.ProjectDTO {
	steps := p.Steps
	if steps == nil {
		steps = make([]model.Step, 0)
	}
	return model.ProjectDTO{
		ID:               p.ID,
		Name:             p.Name,
		Type:             p.Type,
		Tag:              p.Tag,
		LocalPath:        p.LocalPath,
		ServerID:         p.ServerID,
		TargetDir:        p.TargetDir,
		LogFile:          p.LogFile,
		AutoGitPull:      p.AutoGitPull,
		Steps:            steps,
		SortOrder:        p.SortOrder,
		LastDeployStatus: p.LastDeployStatus,
		LastDeployAt:     p.LastDeployAt,
		CreatedAt:        p.CreatedAt,
		UpdatedAt:        p.UpdatedAt,
	}
}

func (s *ProjectService) validateProjectInput(input model.ProjectInput) (string, string, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return "", "", fmt.Errorf("请填写项目名称")
	}
	localPath := strings.TrimSpace(input.LocalPath)
	if localPath == "" {
		return "", "", fmt.Errorf("请选择本地项目目录")
	}
	if info, err := os.Stat(localPath); err != nil || !info.IsDir() {
		return "", "", fmt.Errorf("本地项目目录不存在或不是文件夹: %s", localPath)
	}
	if input.ServerID == "" {
		return "", "", fmt.Errorf("请选择目标服务器（可点击右侧「新建服务器」立即添加）")
	}
	srv, err := s.servers.GetByID(input.ServerID)
	if err != nil || srv == nil {
		return "", "", fmt.Errorf("所选服务器不存在，请重新选择")
	}
	targetDir := strings.TrimRight(strings.TrimSpace(input.TargetDir), "/")
	if targetDir == "" || !strings.HasPrefix(targetDir, "/") {
		return "", "", fmt.Errorf("远程目标目录必须是以 / 开头的 Linux 绝对路径（例如 /opt/myapp）")
	}
	if targetDir == "" {
		return "", "", fmt.Errorf("远程目标目录不能是根目录 /，请填写具体子目录")
	}
	return name, targetDir, nil
}

func (s *ProjectService) SaveProject(input model.ProjectInput) (*model.ProjectDTO, error) {
	name, targetDir, err := s.validateProjectInput(input)
	if err != nil {
		return nil, err
	}
	steps := input.Steps
	if steps == nil {
		steps = make([]model.Step, 0)
	}
	stepsJSON, err := json.Marshal(steps)
	if err != nil {
		return nil, fmt.Errorf("流水线步骤数据格式错误: %w", err)
	}
	// 反向确认可解析
	var check []model.Step
	if err := json.Unmarshal(stepsJSON, &check); err != nil {
		return nil, fmt.Errorf("流水线步骤序列化校验失败: %w", err)
	}

	now := time.Now().Format(time.RFC3339Nano)
	if input.ID != "" {
		existing, err := s.projects.GetByID(input.ID)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			return nil, fmt.Errorf("要编辑的项目不存在或已被删除")
		}
		p := &model.Project{
			ID:          existing.ID,
			Name:        name,
			Type:        input.Type,
			Tag:         strings.TrimSpace(input.Tag),
			LocalPath:   strings.TrimSpace(input.LocalPath),
			ServerID:    input.ServerID,
			TargetDir:   targetDir,
			LogFile:     strings.TrimSpace(input.LogFile),
			AutoGitPull: input.AutoGitPull,
			Steps:       steps,
			SortOrder:   existing.SortOrder,
			CreatedAt:   existing.CreatedAt,
			UpdatedAt:   now,
		}
		if err := s.projects.Update(p); err != nil {
			return nil, fmt.Errorf("更新项目失败: %w", err)
		}
		return s.GetProject(p.ID)
	}

	p := &model.Project{
		ID:          uuid.NewString(),
		Name:        name,
		Type:        input.Type,
		Tag:         strings.TrimSpace(input.Tag),
		LocalPath:   strings.TrimSpace(input.LocalPath),
		ServerID:    input.ServerID,
		TargetDir:   targetDir,
		LogFile:     strings.TrimSpace(input.LogFile),
		AutoGitPull: input.AutoGitPull,
		Steps:       steps,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.projects.Create(p); err != nil {
		return nil, fmt.Errorf("创建项目失败: %w", err)
	}
	return s.GetProject(p.ID)
}

func (s *ProjectService) DeleteProject(id string) error {
	return s.projects.Delete(id)
}

func (s *ProjectService) DuplicateProject(id string) (*model.ProjectDTO, error) {
	p, err := s.projects.GetByID(id)
	if err != nil || p == nil {
		return nil, fmt.Errorf("原项目不存在")
	}
	now := time.Now().Format(time.RFC3339Nano)
	cp := *p
	cp.ID = uuid.NewString()
	cp.Name = p.Name + "-副本"
	cp.Steps = append([]model.Step(nil), p.Steps...)
	cp.LastDeployStatus = ""
	cp.LastDeployAt = nil
	cp.CreatedAt = now
	cp.UpdatedAt = now
	cp.StepsJSON = ""
	if err := s.projects.Create(&cp); err != nil {
		return nil, fmt.Errorf("复制项目失败: %w", err)
	}
	return s.GetProject(cp.ID)
}

// AnalyzeLocalDir 扫描本地目录特征文件，智能识别项目类型与可用构建命令
func (s *ProjectService) AnalyzeLocalDir(dir string) (*model.AnalyzeResult, error) {
	dir = strings.TrimSpace(dir)
	res := &model.AnalyzeResult{
		PackageScripts: make([]string, 0),
	}
	if dir == "" {
		res.HintMessage = "请选择本地项目目录，软件会自动识别 SpringBoot / 前端 / Python 项目"
		return res, nil
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		res.Exists = false
		res.SuggestedName = filepath.Base(dir)
		res.HintMessage = "目录不存在，请检查路径是否正确"
		return res, nil
	}
	res.Exists = true
	res.SuggestedName = filepath.Base(filepath.Clean(dir))

	existsFile := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))
		return err == nil
	}

	res.HasDist = existsFile("dist")
	res.HasRootIndexHTML = existsFile("index.html")
	res.HasRequirements = existsFile("requirements.txt")

	hasPom := existsFile("pom.xml")
	hasGradle := existsFile("build.gradle") || existsFile("build.gradle.kts")
	hasPkg := existsFile("package.json")
	hasPyProject := existsFile("pyproject.toml")

	if hasPom || hasGradle {
		res.DetectedType = "springboot"
		res.DefaultArtifact = "target/*.jar"
		if hasGradle {
			res.HintMessage = "检测到 Gradle 构建文件，已识别为 Java/SpringBoot 项目，请将构建命令改为 gradlew 或指定对应打包命令"
		} else {
			res.HintMessage = "检测到 pom.xml，已识别为 SpringBoot / Maven 项目，默认执行 mvn clean package -DskipTests 并自动重启与观察日志"
		}
	} else if hasPkg {
		res.DetectedType = "web_dist"
		res.DefaultArtifact = "dist"
		scripts := readPackageScripts(filepath.Join(dir, "package.json"))
		res.PackageScripts = scripts
		res.HintMessage = "检测到 package.json，已识别为前端项目，可下拉选择 npm 脚本；若只需发布单个 HTML 文件，可切换上方类型为「单文件 / index.html」"
	} else if res.HasRequirements || hasPyProject || existsFile("main.py") || existsFile("app.py") || existsFile("run.py") || existsFile("manage.py") {
		res.DetectedType = "python"
		res.DefaultArtifact = "."
		res.HintMessage = "检测到 Python 项目特征文件，默认打包整个目录并自动排除 venv/.venv/.git 等，合并覆盖以保护服务器已有虚拟环境"
	} else if res.HasRootIndexHTML {
		res.DetectedType = "web_html"
		res.DefaultArtifact = "index.html"
		res.HintMessage = "检测到 index.html 静态文件，可切换「单文件 / index.html」直接原样上传"
	} else {
		res.DetectedType = ""
		res.HintMessage = "未识别出常见项目特征文件（pom.xml / package.json / requirements.txt），可选择「自定义流水线」手动编排步骤"
	}
	return res, nil
}

func readPackageScripts(pkgPath string) []string {
	data, err := os.ReadFile(pkgPath)
	if err != nil {
		return []string{"npm run build"}
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil || len(pkg.Scripts) == 0 {
		return []string{"npm run build"}
	}
	keys := make([]string, 0, len(pkg.Scripts))
	for k := range pkg.Scripts {
		keys = append(keys, k)
	}
	// build 排最前，build:dev 等随后，其余按字母排序
	sort.Slice(keys, func(i, j int) bool {
		prio := func(k string) int {
			if k == "build" {
				return 0
			}
			if strings.HasPrefix(k, "build") {
				return 1
			}
			return 2
		}
		pi, pj := prio(keys[i]), prio(keys[j])
		if pi != pj {
			return pi < pj
		}
		return keys[i] < keys[j]
	})
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, "npm run "+k)
	}
	return out
}

func (s *ProjectService) GetPresets() ([]model.PresetInfo, error) {
	return presets.ListPresets(), nil
}

func (s *ProjectService) BuildPresetSteps(projectType string, presetInput model.PresetInput) ([]model.Step, error) {
	if presetInput.KeepBackups <= 0 {
		presetInput.KeepBackups = 5
		var cfg struct {
			DefaultKeepBackups int `json:"defaultKeepBackups"`
		}
		if err := s.settings.GetJSON("app_settings", &cfg); err == nil && cfg.DefaultKeepBackups > 0 {
			presetInput.KeepBackups = cfg.DefaultKeepBackups
		}
	}
	if presetInput.TailDurationSec <= 0 {
		presetInput.TailDurationSec = 60
	}
	if presetInput.BuildCommand == "" && projectType == presets.PresetSpringBoot {
		mvnArgs := "-DskipTests"
		var cfg struct {
			MvnArgs string `json:"mvnArgs"`
		}
		if err := s.settings.GetJSON("app_settings", &cfg); err == nil && strings.TrimSpace(cfg.MvnArgs) != "" {
			mvnArgs = strings.TrimSpace(cfg.MvnArgs)
		}
		presetInput.BuildCommand = "mvn clean package " + mvnArgs
	}
	return presets.BuildSteps(projectType, presetInput), nil
}
