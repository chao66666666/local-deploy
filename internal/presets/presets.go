// Author: zhangmengchao

package presets

import (
	"fmt"
	"strings"

	"local-deploy/internal/model"
)

const (
	PresetSpringBoot = "springboot"
	PresetWebDist    = "web_dist"
	PresetWebHTML    = "web_html"
	PresetPython     = "python"
	PresetCustom     = "custom"

	StepIDLocalBuild   = "preset-local-build"
	StepIDPackage      = "preset-package"
	StepIDUpload       = "preset-upload"
	StepIDRemoteScript = "preset-remote-script"
	StepIDTail         = "preset-tail"
)

// DefaultPythonExcludes Python 项目默认排除的本地虚拟环境与缓存目录
var DefaultPythonExcludes = []string{
	".git", ".idea", ".vscode", ".DS_Store",
	"venv", ".venv", "env", ".env",
	"__pycache__", "*.pyc", ".pytest_cache", ".mypy_cache",
}

func ListPresets() []model.PresetInfo {
	return []model.PresetInfo{
		{ID: PresetSpringBoot, Name: "SpringBoot 项目", Description: "Maven 打包 Jar → 上传原子替换 → 自动重启 → tail 观察启动日志", AccentColor: "#6db33f"},
		{ID: PresetWebDist, Name: "前端项目（dist 目录）", Description: "npm run build → dist 打 tar.gz 上传解压 → 旧文件自动备份清理 → 自动完成部署", AccentColor: "#1677ff"},
		{ID: PresetWebHTML, Name: "单文件 / index.html", Description: "直接把本地现成文件（index.html 等）原样上传到服务器目标位置", AccentColor: "#13c2c2"},
		{ID: PresetPython, Name: "Python 项目", Description: "勾选文件/目录打包（自动排除 venv/.git）→ 合并覆盖保护线上 venv → 执行重启命令", AccentColor: "#ca8a04"},
		{ID: PresetCustom, Name: "自定义流水线", Description: "空白流水线，自由组合本地命令、打包、上传、远程 Shell、日志观察", AccentColor: "#8b5cf6"},
	}
}

// BuildSpringBootScript 生成 SpringBoot 标准重启脚本
func BuildSpringBootScript(jvmOpts string, profile string, extraArgs string) string {
	jvmOpts = strings.TrimSpace(jvmOpts)
	if jvmOpts == "" {
		jvmOpts = "-Xms512m -Xmx1024m"
	}
	appOpts := ""
	profile = strings.TrimSpace(profile)
	if profile != "" {
		appOpts = "--spring.profiles.active=" + profile
	}
	if extra := strings.TrimSpace(extraArgs); extra != "" {
		if appOpts != "" {
			appOpts += " " + extra
		} else {
			appOpts = extra
		}
	}

	return fmt.Sprintf(`set -e
APP_JAR="${targetDir}/${artifactName}"
APP_NAME="$(basename "$APP_JAR")"
LOG_FILE="${logFile}"
case "$LOG_FILE" in
  *.log) ;;
  *)
    # 配置的是日志目录：nohup 控制台输出写到应用目录下，业务日志由应用写入该日志目录，后续 tail 自动追目录里最新的 .log
    LOG_FILE="${targetDir}/nohup-console.log"
    ;;
esac
PID_FILE="${targetDir}/${APP_NAME}.pid"
JVM_OPTS="%s"
APP_OPTS="%s"

mkdir -p "$(dirname "$LOG_FILE")"
echo "控制台输出日志文件: $LOG_FILE"

OLD_PID=""
if [ -f "$PID_FILE" ]; then
  OLD_PID="$(cat "$PID_FILE" | tr -d '[:space:]')"
fi
if [ -z "$OLD_PID" ] || ! kill -0 "$OLD_PID" 2>/dev/null; then
  OLD_PID="$(pgrep -f "[j]ava.*${APP_NAME}" || true)"
fi

if [ -n "$OLD_PID" ]; then
  echo "正在停止旧进程: $OLD_PID"
  for pid in $OLD_PID; do kill "$pid" 2>/dev/null || true; done
  for i in $(seq 1 20); do
    alive=0
    for pid in $OLD_PID; do if kill -0 "$pid" 2>/dev/null; then alive=1; fi; done
    if [ "$alive" = "0" ]; then break; fi
    sleep 1
  done
  for pid in $OLD_PID; do kill -0 "$pid" 2>/dev/null && kill -9 "$pid" 2>/dev/null || true; done
fi

echo "启动应用: $APP_JAR"
cd "${targetDir}"
nohup java $JVM_OPTS -jar "$APP_JAR" $APP_OPTS >> "$LOG_FILE" 2>&1 < /dev/null &
NEW_PID=$!
echo "$NEW_PID" > "$PID_FILE"
echo "已启动 PID=$NEW_PID，快速检查进程存活状态..."
for i in 1 2 3 4; do
  if ! kill -0 "$NEW_PID" 2>/dev/null; then
    echo "应用启动后进程退出，请查看下方 tail 日志排查原因"
    exit 1
  fi
  if [ "$i" -lt 4 ]; then
    sleep 1
  fi
done
echo "SpringBoot 进程存活检查通过 (PID=$NEW_PID)，立即进入日志观察"`, jvmOpts, appOpts)
}

// BuildSteps 根据预设类型生成默认有序步骤列表
func BuildSteps(projectType string, input model.PresetInput) []model.Step {
	keepBackups := input.KeepBackups
	if keepBackups <= 0 {
		keepBackups = 5
	}
	tailSec := input.TailDurationSec
	if tailSec <= 0 {
		tailSec = 60
	}

	switch projectType {
	case PresetSpringBoot:
		buildCmd := strings.TrimSpace(input.BuildCommand)
		if buildCmd == "" {
			buildCmd = "mvn clean package -DskipTests"
		}
		artifact := strings.TrimSpace(input.ArtifactPattern)
		if artifact == "" {
			artifact = "target/*.jar"
		}
		script := strings.TrimSpace(input.RemoteScript)
		if script == "" {
			script = BuildSpringBootScript("", "prod", "")
		}
		return []model.Step{
			{
				ID: StepIDLocalBuild, Name: "Maven 打包", Type: "local_cmd", Group: "build", Enabled: true,
				Local: &model.LocalCmdParams{Command: buildCmd, Shell: "cmd", TimeoutSec: 1800},
			},
			{
				ID: StepIDPackage, Name: "收集 Jar 产物", Type: "package", Group: "upload", Enabled: true,
				Pkg: &model.PackageParams{
					Items:       []string{artifact},
					Excludes:    []string{"original-*", "*-sources.jar", "*-javadoc.jar", "*-plain.jar"},
					Mode:        "auto",
					ArchiveName: "",
				},
			},
			{
				ID: StepIDUpload, Name: "上传 Jar 到服务器", Type: "upload", Group: "upload", Enabled: true,
				Upload: &model.UploadParams{
					Source: "${artifactPath}", RemoteDir: "${targetDir}", RemoteName: "",
					Extract: false, Backup: true, KeepBackups: keepBackups, CleanTarget: false, UseSudo: input.UseSudo,
				},
			},
			{
				ID: StepIDRemoteScript, Name: "执行重启脚本", Type: "remote_cmd", Group: "deploy", Enabled: true,
				Remote: &model.RemoteCmdParams{
					Script: script, WorkDir: "", UseSudo: input.UseSudo, TimeoutSec: 300,
				},
			},
			{
				ID: StepIDTail, Name: "观察启动日志", Type: "tail_log", Group: "log", Enabled: true,
				Tail: &model.TailParams{
					Command: `tail -F -n 100 "${logFile}"`, DurationSec: tailSec, FailOnPattern: "APPLICATION FAILED TO START",
				},
			},
		}

	case PresetWebDist:
		buildCmd := strings.TrimSpace(input.BuildCommand)
		if buildCmd == "" {
			buildCmd = "npm run build"
		}
		distDir := strings.TrimSpace(input.ArtifactPattern)
		if distDir == "" {
			distDir = "dist"
		}
		script := strings.TrimSpace(input.RemoteScript)
		if script == "" {
			script = "# 如需刷新 nginx 或重启服务，取消右侧启用开关并取消下行注释\n# nginx -s reload"
		}
		return []model.Step{
			{
				ID: StepIDLocalBuild, Name: "前端构建", Type: "local_cmd", Group: "build", Enabled: true,
				Local: &model.LocalCmdParams{Command: buildCmd, Shell: "cmd", TimeoutSec: 1800},
			},
			{
				ID: StepIDPackage, Name: "打包 dist 产物", Type: "package", Group: "upload", Enabled: true,
				Pkg: &model.PackageParams{
					Items: []string{distDir}, Excludes: []string{"node_modules", ".DS_Store"}, Mode: "archive", ArchiveName: "",
				},
			},
			{
				ID: StepIDUpload, Name: "上传并解压到服务器", Type: "upload", Group: "upload", Enabled: true,
				Upload: &model.UploadParams{
					Source: "${artifactPath}", RemoteDir: "${targetDir}", RemoteName: "",
					Extract: true, Backup: true, KeepBackups: keepBackups, CleanTarget: true, UseSudo: input.UseSudo,
				},
			},
			{
				ID: StepIDRemoteScript, Name: "执行部署后命令（可选）", Type: "remote_cmd", Group: "deploy", Enabled: false,
				Remote: &model.RemoteCmdParams{Script: script, WorkDir: "${targetDir}", UseSudo: input.UseSudo, TimeoutSec: 120},
			},
		}

	case PresetWebHTML:
		artifact := strings.TrimSpace(input.ArtifactPattern)
		if artifact == "" {
			artifact = "index.html"
		}
		return []model.Step{
			{
				ID: StepIDLocalBuild, Name: "本地构建（默认关闭）", Type: "local_cmd", Group: "build", Enabled: false,
				Local: &model.LocalCmdParams{Command: "npm run build", Shell: "cmd", TimeoutSec: 1800},
			},
			{
				ID: StepIDPackage, Name: "选择待上传文件", Type: "package", Group: "upload", Enabled: true,
				Pkg: &model.PackageParams{
					Items: []string{artifact}, Excludes: []string{}, Mode: "auto", ArchiveName: "",
				},
			},
			{
				ID: StepIDUpload, Name: "上传文件到服务器", Type: "upload", Group: "upload", Enabled: true,
				Upload: &model.UploadParams{
					Source: "${artifactPath}", RemoteDir: "${targetDir}", RemoteName: "index.html",
					Extract: false, Backup: true, KeepBackups: keepBackups, CleanTarget: false, UseSudo: input.UseSudo,
				},
			},
			{
				ID: StepIDRemoteScript, Name: "执行后置命令（可选）", Type: "remote_cmd", Group: "deploy", Enabled: false,
				Remote: &model.RemoteCmdParams{Script: "# nginx -s reload", WorkDir: "", UseSudo: input.UseSudo, TimeoutSec: 60},
			},
		}

	case PresetPython:
		artifact := strings.TrimSpace(input.ArtifactPattern)
		if artifact == "" {
			artifact = "."
		}
		items := []string{artifact}
		// 若用户通过逗号或换行分隔多个路径则拆分
		if strings.Contains(artifact, "\n") || strings.Contains(artifact, ",") {
			items = make([]string, 0)
			norm := strings.ReplaceAll(artifact, "\n", ",")
			for _, part := range strings.Split(norm, ",") {
				p := strings.TrimSpace(part)
				if p != "" {
					items = append(items, p)
				}
			}
		}
		script := input.RemoteScript
		if strings.TrimSpace(script) == "" {
			script = "# 在这里编写服务器上要执行的命令（写好直接生效，无需再打开开关）：\n# source venv/bin/activate && pip install -r requirements.txt\n# supervisorctl restart myapp"
		}
		return []model.Step{
			{
				ID: StepIDLocalBuild, Name: "本地准备（可选）", Type: "local_cmd", Group: "build", Enabled: false,
				Local: &model.LocalCmdParams{Command: "", Shell: "cmd", TimeoutSec: 1800},
			},
			{
				ID: StepIDPackage, Name: "打包指定文件/目录", Type: "package", Group: "upload", Enabled: true,
				Pkg: &model.PackageParams{
					Items: items, Excludes: append([]string(nil), DefaultPythonExcludes...), Mode: "archive", ArchiveName: "",
				},
			},
			{
				ID: StepIDUpload, Name: "上传并解压到服务器", Type: "upload", Group: "upload", Enabled: true,
				Upload: &model.UploadParams{
					Source: "${artifactPath}", RemoteDir: "${targetDir}", RemoteName: "",
					Extract: true, Backup: true, KeepBackups: keepBackups, CleanTarget: false, UseSudo: input.UseSudo,
				},
			},
			{
				ID: StepIDRemoteScript, Name: "执行远程部署命令", Type: "remote_cmd", Group: "deploy", Enabled: true,
				Remote: &model.RemoteCmdParams{Script: script, WorkDir: "${targetDir}", UseSudo: input.UseSudo, TimeoutSec: 600},
			},
			{
				ID: StepIDTail, Name: "观察运行日志（可选）", Type: "tail_log", Group: "log", Enabled: false,
				Tail: &model.TailParams{Command: `tail -F -n 100 "${logFile}"`, DurationSec: tailSec, FailOnPattern: ""},
			},
		}

	default:
		// custom 或未知类型返回空白流水线
		return make([]model.Step, 0)
	}
}
