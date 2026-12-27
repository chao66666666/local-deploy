// Author: zhangmengchao

package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"local-deploy/internal/model"
	"local-deploy/internal/remote"
)

func shortID(id string) string {
	if len(id) >= 8 {
		return id[:8]
	}
	return id
}

// ensureRemoteTmpDir 在远端创建普通用户可写的临时上传目录（绝不用 sudo 创建，否则 SFTP 写不进去）
func ensureRemoteTmpDir(ctx context.Context, rt *stepRuntime, execClient RemoteExecutor) (string, error) {
	if existing := rt.vars["remoteTmpDir"]; existing != "" {
		return existing, nil
	}
	script := fmt.Sprintf(`D="/tmp/local-deploy/%s"
if mkdir -p "$D" 2>/dev/null && [ -w "$D" ]; then
  echo "TMPDIR=$D"
else
  H="${HOME:-/tmp}/.local-deploy/tmp/%s"
  mkdir -p "$H" 2>/dev/null && echo "TMPDIR=$H"
fi`, rt.taskID, rt.taskID)

	found := ""
	err := execClient.Exec(ctx, remote.ExecParams{
		Script:     script,
		UseSudo:    false,
		TimeoutSec: 20,
	}, func(stream, line string) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "TMPDIR=") {
			found = strings.TrimPrefix(line, "TMPDIR=")
		}
	})
	if err != nil {
		return "", fmt.Errorf("创建远端临时目录失败: %w", err)
	}
	if found == "" {
		return "", fmt.Errorf("无法在服务器创建临时上传目录（/tmp 与用户 HOME 均不可写），请检查磁盘空间与权限")
	}
	rt.vars["remoteTmpDir"] = found
	return found, nil
}

func runUploadStep(ctx context.Context, rt *stepRuntime, srv model.Server, step model.Step, index int) error {
	p := step.Upload
	if p == nil {
		return fmt.Errorf("上传步骤参数为空")
	}

	localSrc := strings.TrimSpace(ExpandVars(p.Source, rt.vars))
	if localSrc == "" {
		localSrc = rt.vars["artifactPath"]
	}
	if localSrc == "" {
		return fmt.Errorf("待上传文件路径为空（若跳过了打包步骤，请直接填写上传源文件路径）")
	}
	info, err := os.Stat(localSrc)
	if err != nil {
		return fmt.Errorf("待上传文件不存在 (%s): %w", localSrc, err)
	}
	if info.IsDir() {
		return fmt.Errorf("待上传路径是目录 (%s)，请先通过打包步骤打成压缩包再上传", localSrc)
	}

	remoteDir := TrimTrailingSlash(ExpandVars(p.RemoteDir, rt.vars))
	if remoteDir == "" {
		remoteDir = TrimTrailingSlash(rt.vars["targetDir"])
	}
	if remoteDir == "" || !strings.HasPrefix(remoteDir, "/") {
		return fmt.Errorf("远程目标目录必须是以 / 开头的 Linux 绝对路径，当前为: %q", remoteDir)
	}

	remoteName := strings.TrimSpace(ExpandVars(p.RemoteName, rt.vars))
	if remoteName == "" {
		remoteName = filepath.Base(localSrc)
	}
	if strings.ContainsAny(remoteName, "/\\") {
		return fmt.Errorf("重命名目标文件名不能包含路径分隔符: %s", remoteName)
	}

	isArchiveFile := strings.HasSuffix(strings.ToLower(localSrc), ".tar.gz") || strings.HasSuffix(strings.ToLower(localSrc), ".tgz")
	if isArchiveFile && !p.Extract {
		rt.systemLog(step.ID, index, "提示：当前产物是压缩包 (%s)，但未开启「自动解压」，将按原样单文件上传。", filepath.Base(localSrc))
	}

	execClient, err := rt.ensureRemote(ctx, srv)
	if err != nil {
		return err
	}

	tmpDir, err := ensureRemoteTmpDir(ctx, rt, execClient)
	if err != nil {
		return err
	}
	stagedFile := path.Join(tmpDir, fmt.Sprintf("step%d-%s", index, remoteName))

	rt.systemLog(step.ID, index, "开始上传 %s（%.2f MB）到远端暂存目录 ...", remoteName, float64(info.Size())/(1024*1024))
	uploadStart := time.Now()
	lastEmit := time.Time{}
	err = execClient.Upload(ctx, localSrc, stagedFile, func(uploaded, total int64) {
		now := time.Now()
		if now.Sub(lastEmit) < 200*time.Millisecond && uploaded < total {
			return
		}
		lastEmit = now
		elapsed := now.Sub(uploadStart).Seconds()
		if elapsed < 0.001 {
			elapsed = 0.001
		}
		speed := float64(uploaded) / elapsed
		percent := float64(0)
		if total > 0 {
			percent = float64(uploaded) / float64(total) * 100
		}
		rt.emit("deploy:progress", model.ProgressEvent{
			TaskID:        rt.taskID,
			StepID:        step.ID,
			FileName:      remoteName,
			UploadedBytes: uploaded,
			TotalBytes:    total,
			SpeedBps:      speed,
			Percent:       percent,
		})
	})
	if err != nil {
		return err
	}
	rt.systemLog(step.ID, index, "上传完成（用时 %s），开始在服务器落位 ...", formatDuration(time.Since(uploadStart).Milliseconds()))

	script := buildDeployScript(remoteDir, remoteName, stagedFile, tmpDir, rt.project.ID, stepIndexSuffix(index), step, p)

	backupFound := ""
	err = execClient.Exec(ctx, remote.ExecParams{
		Script:     script,
		UseSudo:    p.UseSudo,
		TimeoutSec: 900,
	}, func(stream, line string) {
		if strings.HasPrefix(line, "__BACKUP_PATH__=") {
			bp := strings.TrimSpace(strings.TrimPrefix(line, "__BACKUP_PATH__="))
			if bp != "" {
				backupFound = bp
			}
			return
		}
		rt.log(stream, step.ID, index, line)
	})
	if err != nil {
		return fmt.Errorf("远端文件落位失败: %w", err)
	}

	if backupFound != "" {
		rt.backupPath = backupFound
		rt.systemLog(step.ID, index, "本次备份已保存：%s（可在部署历史中一键回滚）", backupFound)
	}
	// 回填解析后的真实参数到快照（供历史详情与一键回滚使用）
	if index >= 0 && index < len(rt.snapshot) && rt.snapshot[index].Upload != nil {
		rt.snapshot[index].Upload.Source = localSrc
		rt.snapshot[index].Upload.RemoteDir = remoteDir
		rt.snapshot[index].Upload.RemoteName = remoteName
	}
	return nil
}

func stepIndexSuffix(index int) string {
	return strconv.Itoa(index)
}

func appendPruneBackups(sb *strings.Builder, keepBackups int) {
	if keepBackups <= 0 {
		return
	}
	sb.WriteString("case \"$BACKUP_ROOT\" in\n")
	sb.WriteString("  *\".local-deploy-backups/\"*)\n")
	sb.WriteString("    ls -1dt \"$BACKUP_ROOT\"/* 2>/dev/null | tail -n +")
	sb.WriteString(strconv.Itoa(keepBackups + 1))
	sb.WriteString(" | while IFS= read -r d; do\n")
	sb.WriteString("      if [ -n \"$d\" ]; then rm -rf \"$d\"; fi\n")
	sb.WriteString("    done\n")
	sb.WriteString("    ;;\n")
	sb.WriteString("esac\n")
}

// buildDeployScript 生成远端安全落位脚本（备份在站点目录外的 .local-deploy-backups 下）
func buildDeployScript(remoteDir string, remoteName string, stagedFile string, tmpDir string, projectID string, stepSuffix string, step model.Step, p *model.UploadParams) string {
	backupRoot := path.Join(PosixParent(remoteDir), ".local-deploy-backups", projectID)
	backupDirExpr := fmt.Sprintf("\"$BACKUP_ROOT/$(date +%%Y%%m%%d-%%H%%M%%S)-%s-$$\"", stepSuffix)

	var sb strings.Builder
	sb.WriteString("set -e\n")
	sb.WriteString("REMOTE_DIR=" + ShellQuote(remoteDir) + "\n")
	sb.WriteString("BACKUP_ROOT=" + ShellQuote(backupRoot) + "\n")
	sb.WriteString("BACKUP_DIR=" + backupDirExpr + "\n")
	sb.WriteString("STAGED=" + ShellQuote(stagedFile) + "\n")

	if !p.Extract {
		// 单文件：同目录原子替换
		sb.WriteString("REMOTE_NAME=" + ShellQuote(remoteName) + "\n")
		sb.WriteString("TARGET_FILE=\"$REMOTE_DIR/$REMOTE_NAME\"\n")
		sb.WriteString("TMP_NEW=\"$REMOTE_DIR/.${REMOTE_NAME}.new-" + shortID(step.ID) + "\"\n")
		sb.WriteString("mkdir -p \"$REMOTE_DIR\"\n")

		if p.Backup {
			sb.WriteString("if [ -f \"$TARGET_FILE\" ]; then\n")
			sb.WriteString("  mkdir -p \"$BACKUP_DIR\"\n")
			sb.WriteString("  cp -p \"$TARGET_FILE\" \"$BACKUP_DIR/$REMOTE_NAME\"\n")
			sb.WriteString("  echo \"__BACKUP_PATH__=$BACKUP_DIR\"\n")
			sb.WriteString("  echo \"已备份原文件到: $BACKUP_DIR/$REMOTE_NAME\"\n")
			sb.WriteString("else\n")
			sb.WriteString("  echo \"目标文件原本不存在（首次部署），无历史文件需要备份\"\n")
			sb.WriteString("fi\n")
		}

		sb.WriteString("cp \"$STAGED\" \"$TMP_NEW\"\n")
		sb.WriteString("chmod 755 \"$TMP_NEW\"\n")
		sb.WriteString("mv -f \"$TMP_NEW\" \"$TARGET_FILE\"\n")
		sb.WriteString("echo \"已原子替换目标文件: $TARGET_FILE\"\n")
		sb.WriteString("rm -f \"$STAGED\" 2>/dev/null || true\n")

		if p.Backup {
			appendPruneBackups(&sb, p.KeepBackups)
		}
		return sb.String()
	}

	// 压缩包：先暂存预解压验证，再落位
	sb.WriteString("UNPACK_DIR=" + ShellQuote(path.Join(tmpDir, "unpacked-"+stepSuffix)) + "\n")
	sb.WriteString("rm -rf \"$UNPACK_DIR\"\n")
	sb.WriteString("mkdir -p \"$UNPACK_DIR\"\n")
	sb.WriteString("echo \"正在远端暂存区预解压验证压缩包（尚未触碰目标目录）...\"\n")
	sb.WriteString("tar -xzf \"$STAGED\" -C \"$UNPACK_DIR\"\n")
	sb.WriteString("echo \"预解压验证通过，开始安全落位\"\n")
	sb.WriteString("if [ -z \"$REMOTE_DIR\" ] || [ \"$REMOTE_DIR\" = \"/\" ]; then\n")
	sb.WriteString("  echo \"拒绝部署到根目录 /，请检查目标目录配置\" >&2\n")
	sb.WriteString("  exit 1\n")
	sb.WriteString("fi\n")

	needMoveBackup := p.CleanTarget
	if p.CleanTarget {
		// 整体移走旧目录（强制保留到备份目录，绝不无备份 rm -rf）
		sb.WriteString("if [ -d \"$REMOTE_DIR\" ]; then\n")
		sb.WriteString("  mkdir -p \"$BACKUP_ROOT\"\n")
		sb.WriteString("  mv \"$REMOTE_DIR\" \"$BACKUP_DIR\"\n")
		sb.WriteString("  echo \"__BACKUP_PATH__=$BACKUP_DIR\"\n")
		sb.WriteString("  echo \"已将原目录整体安全移入备份: $BACKUP_DIR\"\n")
		sb.WriteString("  mkdir -p \"$REMOTE_DIR\"\n")
		sb.WriteString("else\n")
		sb.WriteString("  mkdir -p \"$REMOTE_DIR\"\n")
		sb.WriteString("  echo \"目标目录原本不存在，已自动创建: $REMOTE_DIR\"\n")
		sb.WriteString("fi\n")
	} else if p.Backup {
		// 合并覆盖模式：备份现有内容后覆盖（保护线上 venv 等额外文件）
		sb.WriteString("if [ -d \"$REMOTE_DIR\" ]; then\n")
		sb.WriteString("  mkdir -p \"$BACKUP_DIR\"\n")
		sb.WriteString("  cp -a \"$REMOTE_DIR/.\" \"$BACKUP_DIR/\" 2>/dev/null || cp -r \"$REMOTE_DIR/.\" \"$BACKUP_DIR/\"\n")
		sb.WriteString("  if [ -n \"$(ls -A \"$BACKUP_DIR\" 2>/dev/null)\" ]; then\n")
		sb.WriteString("    echo \"__BACKUP_PATH__=$BACKUP_DIR\"\n")
		sb.WriteString("    echo \"已备份原目录内容到: $BACKUP_DIR\"\n")
		sb.WriteString("  fi\n")
		sb.WriteString("else\n")
		sb.WriteString("  mkdir -p \"$REMOTE_DIR\"\n")
		sb.WriteString("  echo \"目标目录原本不存在，已自动创建: $REMOTE_DIR\"\n")
		sb.WriteString("fi\n")
	} else {
		sb.WriteString("mkdir -p \"$REMOTE_DIR\"\n")
	}
	_ = needMoveBackup

	sb.WriteString("echo \"正在写入新文件...\"\n")
	sb.WriteString("cp -a \"$UNPACK_DIR/.\" \"$REMOTE_DIR/\" 2>/dev/null || cp -r \"$UNPACK_DIR/.\" \"$REMOTE_DIR/\"\n")
	sb.WriteString("echo \"文件已更新到: $REMOTE_DIR\"\n")
	sb.WriteString("rm -rf \"$UNPACK_DIR\" \"$STAGED\" 2>/dev/null || true\n")

	if p.Backup {
		appendPruneBackups(&sb, p.KeepBackups)
	}
	return sb.String()
}

// BuildRollbackPlan 根据历史记录快照构建一键回滚的项目与步骤列表
func BuildRollbackPlan(rec *model.DeployRecord) (model.Project, []model.Step, string, error) {
	if strings.TrimSpace(rec.BackupPath) == "" {
		return model.Project{}, nil, "", fmt.Errorf("该次部署没有可恢复的历史备份（可能是首次部署或未开启备份），无法回滚")
	}
	origSteps := make([]model.Step, 0)
	if err := json.Unmarshal([]byte(rec.StepsSnapshotJSON), &origSteps); err != nil {
		return model.Project{}, nil, "", fmt.Errorf("解析历史步骤快照失败: %w", err)
	}

	// 找到最后一次启用的上传步骤
	var lastUp *model.Step
	for i := range origSteps {
		s := &origSteps[i]
		if s.Type == "upload" && s.Enabled && s.Upload != nil {
			lastUp = s
		}
	}
	if lastUp == nil {
		return model.Project{}, nil, "", fmt.Errorf("该次部署未包含上传步骤，无可回滚的文件")
	}
	up := lastUp.Upload
	remoteDir := TrimTrailingSlash(up.RemoteDir)
	if !strings.HasPrefix(remoteDir, "/") {
		return model.Project{}, nil, "", fmt.Errorf("历史快照中的远程目录无效 (%s)，无法回滚", remoteDir)
	}

	// 回滚脚本中的路径使用快照已回填的真实值
	var restoreScript string
	if !up.Extract {
		remoteName := up.RemoteName
		if remoteName == "" {
			return model.Project{}, nil, "", fmt.Errorf("历史快照缺少目标文件名，无法回滚单文件")
		}
		targetFile := path.Join(remoteDir, remoteName)
		backupFile := path.Join(rec.BackupPath, remoteName)
		tmpFile := path.Join(remoteDir, ".rollback-restore.tmp")
		restoreScript = strings.Join([]string{
			"set -e",
			"BK=" + ShellQuote(backupFile),
			"TARGET=" + ShellQuote(targetFile),
			"TMP=" + ShellQuote(tmpFile),
			"if [ ! -f \"$BK\" ]; then echo \"备份文件不存在: $BK\" >&2; exit 1; fi",
			"mkdir -p " + ShellQuote(remoteDir),
			"cp \"$BK\" \"$TMP\"",
			"chmod 755 \"$TMP\"",
			"mv -f \"$TMP\" \"$TARGET\"",
			"echo \"已从备份恢复文件: $TARGET\"",
		}, "\n")
	} else if up.CleanTarget {
		// 完全还原：把当前目录临时移入暂存区，再把备份原样拷回
		saveDir := path.Join("/tmp/local-deploy", "rollback-save-"+time.Now().Format("20060102-150405"))
		restoreScript = strings.Join([]string{
			"set -e",
			"BK=" + ShellQuote(rec.BackupPath),
			"REMOTE_DIR=" + ShellQuote(remoteDir),
			"SAVE_DIR=" + ShellQuote(saveDir),
			"if [ ! -d \"$BK\" ]; then echo \"备份目录不存在: $BK\" >&2; exit 1; fi",
			"mkdir -p \"$SAVE_DIR\"",
			"if [ -d \"$REMOTE_DIR\" ]; then",
			"  mv \"$REMOTE_DIR\" \"$SAVE_DIR/current\"",
			"  echo \"已将回滚前的当前版本移入: $SAVE_DIR/current\"",
			"fi",
			"mkdir -p \"$REMOTE_DIR\"",
			"cp -a \"$BK/.\" \"$REMOTE_DIR/\" 2>/dev/null || cp -r \"$BK/.\" \"$REMOTE_DIR/\"",
			"echo \"已从备份完全还原目录: $REMOTE_DIR\"",
		}, "\n")
	} else {
		// 合并模式回滚：把备份的旧文件覆盖回去
		restoreScript = strings.Join([]string{
			"set -e",
			"BK=" + ShellQuote(rec.BackupPath),
			"REMOTE_DIR=" + ShellQuote(remoteDir),
			"if [ ! -d \"$BK\" ]; then echo \"备份目录不存在: $BK\" >&2; exit 1; fi",
			"mkdir -p \"$REMOTE_DIR\"",
			"cp -a \"$BK/.\" \"$REMOTE_DIR/\" 2>/dev/null || cp -r \"$BK/.\" \"$REMOTE_DIR/\"",
			"echo \"已从备份恢复覆盖前的文件到: $REMOTE_DIR（合并模式仅还原旧文件）\"",
		}, "\n")
	}

	rollbackSteps := []model.Step{
		{
			ID: "rollback-restore", Name: "从备份恢复原文件", Type: "remote_cmd", Group: "deploy", Enabled: true,
			Remote: &model.RemoteCmdParams{
				Script: restoreScript, WorkDir: "", UseSudo: up.UseSudo, TimeoutSec: 300,
			},
		},
	}

	// 原流水线若启用了部署后远程命令（如重启脚本），回滚后追加执行
	artifactName := up.RemoteName
	for _, s := range origSteps {
		if s.Type == "remote_cmd" && s.Enabled && s.Remote != nil {
			cp := s
			if cp.Remote != nil {
				rc := *cp.Remote
				cp.Remote = &rc
			}
			rollbackSteps = append(rollbackSteps, cp)
		}
	}

	// 原流水线启用了 tail 时，回滚观察 30 秒
	for _, s := range origSteps {
		if s.Type == "tail_log" && s.Enabled && s.Tail != nil {
			t := *s.Tail
			t.DurationSec = 30
			rollbackSteps = append(rollbackSteps, model.Step{
				ID: "rollback-tail", Name: "观察回滚后日志（30秒）", Type: "tail_log", Group: "log", Enabled: true, Tail: &t,
			})
			break
		}
	}

	proj := model.Project{
		ID:        rec.ProjectID,
		Name:      rec.ProjectName + "（回滚）",
		Type:      rec.ProjectType,
		TargetDir: remoteDir,
		Steps:     rollbackSteps,
	}
	return proj, rollbackSteps, artifactName, nil
}
