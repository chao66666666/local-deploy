// Author: zhangmengchao

package pipeline

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// TailHeartbeatToken 远端心跳标记：用于检测 SSH 管道断开（管道关闭时写心跳触发 SIGPIPE 让脚本和后台 tail 立即退出，不留孤儿进程）。
// 该标记行在引擎日志回调中会被过滤，不会展示给用户。
const TailHeartbeatToken = "__LD_TAIL_HB_7f3a__"

var tailLinesRe = regexp.MustCompile(`-n\s+(\d+)`)

// parseTailLineCount 从用户填写的 tail 命令里提取 -n 行数（如 tail -F -n 100 -> 100），默认 100
func parseTailLineCount(command string) int {
	m := tailLinesRe.FindStringSubmatch(command)
	if len(m) >= 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 100000 {
			return n
		}
	}
	return 100
}

// ShouldUseSmartTail 判断是否为基于 ${logFile} 变量的 tail 命令（启用目录自动追踪最新 .log 增强）。
// 若用户完全改成了 journalctl 或自定义复杂命令（不含 ${logFile}），则保持原命令原样执行。
func ShouldUseSmartTail(rawCommand string) bool {
	return strings.Contains(rawCommand, "${logFile}") && strings.Contains(rawCommand, "tail")
}

// SmartTailScript 生成兼容 bash/sh 的智能日志追踪脚本：
// 1. 目标为目录（或不存在且不以 .log 结尾的路径）时：自动追踪目录下修改时间最新的 .log 文件，滚动产生新文件时自动切换；
// 2. 目标为文件时：追踪该具体文件（尚未生成则循环等待其生成，不写死文件句柄）；
// 3. 内置心跳与 trap 清理，任务取消/停止/超时后服务端零进程残留。
func SmartTailScript(target string, nLines int) string {
	if nLines <= 0 {
		nLines = 100
	}
	return fmt.Sprintf(`TARGET=%s
LINES=%d
IS_DIR=0
if [ -d "$TARGET" ]; then
  IS_DIR=1
elif [ -f "$TARGET" ]; then
  IS_DIR=0
else
  case "$TARGET" in
    *.log) IS_DIR=0 ;;
    *) IS_DIR=1 ;;
  esac
fi

TPID=""
LAST_TRACKED=""

cleanup() {
  trap - EXIT INT TERM
  if [ -n "$TPID" ]; then
    kill "$TPID" 2>/dev/null || true
  fi
  exit 0
}
trap cleanup INT TERM EXIT

if [ "$IS_DIR" = "1" ]; then
  echo "[LocalDeploy] 目录模式：自动追踪目录下最新修改的 .log 文件（日志滚动出新文件自动切换）：$TARGET"
else
  echo "[LocalDeploy] 文件模式：追踪日志文件：$TARGET"
fi

while true; do
  if [ "$IS_DIR" = "1" ]; then
    NEW_FILE="$(ls -t "$TARGET"/*.log 2>/dev/null | head -n 1)"
  else
    if [ -f "$TARGET" ]; then
      NEW_FILE="$TARGET"
    else
      NEW_FILE=""
    fi
  fi

  if [ -z "$NEW_FILE" ]; then
    if [ "$LAST_TRACKED" != "__LD_WAITING__" ]; then
      echo "[LocalDeploy] 暂未发现日志文件，等待生成：$TARGET"
      LAST_TRACKED="__LD_WAITING__"
    fi
  elif [ "$NEW_FILE" != "$LAST_TRACKED" ] || [ -z "$TPID" ] || ! kill -0 "$TPID" 2>/dev/null; then
    if [ -n "$TPID" ]; then
      kill "$TPID" 2>/dev/null || true
      wait "$TPID" 2>/dev/null || true
      TPID=""
    fi
    START_N="$LINES"
    if [ "$LAST_TRACKED" != "__LD_WAITING__" ] && [ -n "$LAST_TRACKED" ] && [ "$NEW_FILE" != "$LAST_TRACKED" ]; then
      START_N=30
    fi
    echo "[LocalDeploy] 正在追踪最新日志: $NEW_FILE"
    tail -F -n "$START_N" "$NEW_FILE" 2>&1 &
    TPID=$!
    LAST_TRACKED="$NEW_FILE"
  fi

  echo "%s"
  sleep 2
done
`, ShellQuote(target), nLines, TailHeartbeatToken)
}
