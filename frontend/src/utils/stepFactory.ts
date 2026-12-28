// Author: zhangmengchao

import type { Step } from "../../bindings/local-deploy/internal/model";
import { genId } from "./format";

export interface StepTypeMeta {
  label: string;
  group: string;
  groupLabel: string;
  color: string;
  bg: string;
  shortDesc: string;
}

export const STEP_TYPE_META: Record<string, StepTypeMeta> = {
  local_cmd: { label: "本地命令", group: "build", groupLabel: "本地构建", color: "#0071e3", bg: "rgba(0,113,227,0.1)", shortDesc: "在本地电脑执行 mvn / npm / 任意 Shell 命令" },
  package: { label: "收集/打包产物", group: "upload", groupLabel: "产物与上传", color: "#7c3aed", bg: "rgba(124,58,237,0.1)", shortDesc: "收集 Jar/dist/文件目录，按需打成 tar.gz 或单文件直通" },
  upload: { label: "上传服务器", group: "upload", groupLabel: "产物与上传", color: "#0891b2", bg: "rgba(8,145,178,0.1)", shortDesc: "SFTP 暂存上传 + 安全备份 + 原子替换/解压落位" },
  remote_cmd: { label: "远程 Shell", group: "deploy", groupLabel: "远程部署", color: "#ea580c", bg: "rgba(234,88,12,0.1)", shortDesc: "在 Linux 服务器执行脚本（如重启服务、nginx reload）" },
  tail_log: { label: "观察日志", group: "log", groupLabel: "日志观察", color: "#248a3d", bg: "rgba(52,199,89,0.12)", shortDesc: "tail -F 实时追踪启动日志，可设观察时长与失败关键字" },
};

export const GROUP_LABELS: Record<string, string> = {
  build: "本地构建",
  upload: "上传落位",
  deploy: "远程执行",
  log: "日志观察",
  custom: "自定义",
};

export const PRESET_META: Record<string, { name: string; color: string; bg: string; iconKey: string; tagline: string }> = {
  springboot: { name: "SpringBoot 项目", color: "#4f8f2b", bg: "rgba(109,179,63,0.12)", iconKey: "java", tagline: "Maven 打包 · 原子替换 Jar · 自动重启 · tail 日志" },
  web_dist: { name: "前端项目（dist）", color: "#0071e3", bg: "rgba(0,113,227,0.11)", iconKey: "web", tagline: "npm 构建 · dist 压缩包上传 · 清旧备份 · 自动部署" },
  web_html: { name: "单文件 / HTML", color: "#0891b2", bg: "rgba(8,145,178,0.11)", iconKey: "html", tagline: "本地现成文件（index.html 等）原样上传覆盖" },
  python: { name: "Python 项目", color: "#b45309", bg: "rgba(217,119,6,0.12)", iconKey: "python", tagline: "指定文件目录打包 · 排除 venv · 合并覆盖保护线上环境" },
  custom: { name: "自定义流水线", color: "#7c3aed", bg: "rgba(124,58,237,0.11)", iconKey: "custom", tagline: "自由组合 5 类原子步骤，满足任意部署场景" },
};

export function createStep(type: string): Step {
  switch (type) {
    case "local_cmd":
      return {
        id: genId(), name: "本地命令", type: "local_cmd", group: "build", enabled: true, continueOnError: false,
        local: { command: "", shell: "cmd", timeoutSec: 1800 },
      };
    case "package":
      return {
        id: genId(), name: "打包产物", type: "package", group: "upload", enabled: true, continueOnError: false,
        pkg: { items: ["dist"], excludes: [], mode: "auto", archiveName: "" },
      };
    case "upload":
      return {
        id: genId(), name: "上传到服务器", type: "upload", group: "upload", enabled: true, continueOnError: false,
        upload: { source: "${artifactPath}", remoteDir: "${targetDir}", remoteName: "", extract: false, backup: true, keepBackups: 5, cleanTarget: false, useSudo: false },
      };
    case "remote_cmd":
      return {
        id: genId(), name: "执行远程脚本", type: "remote_cmd", group: "deploy", enabled: true, continueOnError: false,
        remote: { script: "", workDir: "${targetDir}", useSudo: false, timeoutSec: 600 },
      };
    case "tail_log":
      return {
        id: genId(), name: "观察日志", type: "tail_log", group: "log", enabled: true, continueOnError: false,
        tail: { command: 'tail -F -n 100 "${logFile}"', durationSec: 60, failOnPattern: "" },
      };
    default:
      return {
        id: genId(), name: "自定义步骤", type: "local_cmd", group: "custom", enabled: true, continueOnError: false,
        local: { command: "", shell: "cmd", timeoutSec: 1800 },
      };
  }
}

export function cloneStepWithNewId(step: Step): Step {
  const copy: Step = JSON.parse(JSON.stringify(step));
  copy.id = genId();
  return copy;
}

export function buildSpringBootScript(jvmOpts: string, profile: string, extraArgs: string): string {
  const jvm = jvmOpts.trim() || "-Xms512m -Xmx1024m";
  const p = profile.trim();
  let appOpts = p ? `--spring.profiles.active=${p}` : "";
  const extra = extraArgs.trim();
  if (extra) appOpts = appOpts ? `${appOpts} ${extra}` : extra;

  return `set -e
APP_JAR="\${targetDir}/\${artifactName}"
APP_NAME="$(basename "$APP_JAR")"
LOG_FILE="\${logFile}"
case "$LOG_FILE" in
  *.log) ;;
  *)
    LOG_FILE="\${targetDir}/nohup-console.log"
    ;;
esac
PID_FILE="\${targetDir}/\${APP_NAME}.pid"
JVM_OPTS="${jvm}"
APP_OPTS="${appOpts}"

mkdir -p "$(dirname "$LOG_FILE")"
echo "控制台输出日志文件: $LOG_FILE"

OLD_PID=""
if [ -f "$PID_FILE" ]; then
  OLD_PID="$(cat "$PID_FILE" | tr -d '[:space:]')"
fi
if [ -z "$OLD_PID" ] || ! kill -0 "$OLD_PID" 2>/dev/null; then
  OLD_PID="$(pgrep -f "[j]ava.*\${APP_NAME}" || true)"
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
cd "\${targetDir}"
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
echo "SpringBoot 进程存活检查通过 (PID=$NEW_PID)，立即进入日志观察"`;
}

export const TEMPLATE_VARS = [
  { key: "localPath", desc: "本地项目目录" },
  { key: "projectName", desc: "项目名称" },
  { key: "targetDir", desc: "远程目标目录" },
  { key: "artifactPath", desc: "上一步打包产物完整路径" },
  { key: "artifactName", desc: "上传产物文件名（如 xxx.jar）" },
  { key: "logFile", desc: "远程日志文件路径" },
  { key: "remoteTmpDir", desc: "远端临时上传目录" },
  { key: "timestamp", desc: "时间戳 yyyyMMdd-HHmmss" },
];
