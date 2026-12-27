// Author: zhangmengchao

package pipeline

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"local-deploy/internal/model"
)

// PackageResult 打包/收集产物结果
type PackageResult struct {
	Path      string // 最终产物绝对路径（单文件直通时即为原文件路径）
	Name      string // 最终产物文件名
	IsArchive bool   // 是否为 .tar.gz 压缩包
	TempDir   string // 生成的临时目录（引擎结束时统一清理；直通时为空）
}

// isExcluded 判断路径是否命中排除规则：
// - 无通配符且不含 '/' 的规则（如 venv、.git、node_modules）匹配任意层级的同名文件/目录
// - 含通配符的规则（如 *.pyc、original-*）匹配文件名本身或相对路径
// - 含 '/' 的规则匹配相对路径前缀或路径匹配
func isExcluded(name string, relSlash string, patterns []string) bool {
	relSlash = strings.TrimPrefix(filepath.ToSlash(relSlash), "./")
	segments := strings.Split(relSlash, "/")

	for _, raw := range patterns {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		pSlash := filepath.ToSlash(p)
		pSlash = strings.TrimPrefix(pSlash, "./")
		pSlash = strings.TrimSuffix(pSlash, "/")

		hasMeta := strings.ContainsAny(pSlash, "*?[")
		hasSlash := strings.Contains(pSlash, "/")

		if !hasMeta && !hasSlash {
			// 路径段相等匹配（匹配任意层级目录或文件名）
			for _, seg := range segments {
				if seg == pSlash {
					return true
				}
			}
			continue
		}

		if hasSlash {
			if ok, _ := path.Match(pSlash, relSlash); ok {
				return true
			}
			if strings.HasPrefix(relSlash, pSlash+"/") {
				return true
			}
			continue
		}

		// 仅含通配符、无斜杠：匹配文件名本身
		if ok, _ := path.Match(pSlash, name); ok {
			return true
		}
	}
	return false
}

func sanitizeFileName(s string) string {
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	s = strings.TrimSpace(s)
	s = replacer.Replace(s)
	if s == "" {
		return "artifact"
	}
	return s
}

// resolveItem 把用户填写的一个打包项解析为本地存在的绝对路径列表
func resolveItem(localRoot string, item string) ([]string, error) {
	trimmed := strings.TrimSpace(item)
	if trimmed == "" {
		return nil, nil
	}

	var pattern string
	if filepath.IsAbs(trimmed) {
		pattern = trimmed
	} else if trimmed == "." {
		abs, err := filepath.Abs(localRoot)
		if err != nil {
			return nil, err
		}
		return []string{abs}, nil
	} else {
		pattern = filepath.Join(localRoot, filepath.FromSlash(trimmed))
	}

	if strings.ContainsAny(pattern, "*?[") {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, fmt.Errorf("打包匹配规则格式错误 (%s): %w", item, err)
		}
		result := make([]string, 0, len(matches))
		for _, m := range matches {
			abs, err := filepath.Abs(m)
			if err == nil {
				result = append(result, abs)
			}
		}
		return result, nil
	}

	abs, err := filepath.Abs(pattern)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, fmt.Errorf("打包项不存在: %s", trimmed)
	}
	return []string{abs}, nil
}

func relForExclude(localRoot string, absPath string, fallback string) string {
	rel, err := filepath.Rel(localRoot, absPath)
	if err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return fallback
}

// CollectAndPackage 收集产物并按规则直通单文件或打 tar.gz 压缩包
func CollectAndPackage(ctx context.Context, localRoot string, p model.PackageParams, archiveBaseName string, onLog func(string)) (*PackageResult, error) {
	logf := func(msg string) {
		if onLog != nil {
			onLog(msg)
		}
	}

	localRootAbs, err := filepath.Abs(localRoot)
	if err != nil {
		return nil, fmt.Errorf("本地项目目录无效: %w", err)
	}
	if info, err := os.Stat(localRootAbs); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("本地项目目录不存在或不是目录: %s", localRoot)
	}

	items := p.Items
	if len(items) == 0 {
		items = []string{"."}
	}

	// 记录压缩包内相对路径 -> 本地绝对路径，并检测同名冲突
	fileMap := make(map[string]string)
	conflictOrigin := make(map[string]string)
	sources := make([]string, 0)

	for _, item := range items {
		resolved, err := resolveItem(localRootAbs, item)
		if err != nil {
			return nil, err
		}
		sources = append(sources, resolved...)
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf("未匹配到任何待上传的文件或目录，请检查打包路径配置")
	}

	// 排序保证结果确定性
	sort.Strings(sources)
	seenSource := make(map[string]bool)
	uniqueSources := make([]string, 0, len(sources))
	for _, s := range sources {
		if !seenSource[s] {
			seenSource[s] = true
			uniqueSources = append(uniqueSources, s)
		}
	}

	for _, srcPath := range uniqueSources {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		info, err := os.Lstat(srcPath)
		if err != nil {
			return nil, fmt.Errorf("读取文件信息失败 (%s): %w", srcPath, err)
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			logf(fmt.Sprintf("跳过符号链接: %s", srcPath))
			continue
		}

		if info.Mode().IsRegular() {
			name := info.Name()
			relEx := relForExclude(localRootAbs, srcPath, name)
			if isExcluded(name, relEx, p.Excludes) {
				continue
			}
			key := filepath.ToSlash(name)
			if prev, exists := fileMap[key]; exists {
				return nil, fmt.Errorf("打包文件冲突：压缩包内路径 '%s' 同时来自 [%s] 和 [%s]，请调整打包项", key, prev, srcPath)
			}
			fileMap[key] = srcPath
			conflictOrigin[key] = srcPath
			continue
		}

		if info.IsDir() {
			err = filepath.WalkDir(srcPath, func(childPath string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if err := ctx.Err(); err != nil {
					return err
				}
				relInDir, err := filepath.Rel(srcPath, childPath)
				if err != nil {
					return err
				}
				if relInDir == "." {
					return nil
				}
				name := d.Name()
				relEx := relForExclude(localRootAbs, childPath, filepath.ToSlash(relInDir))

				// 符号链接直接跳过，避免死循环与跨目录大文件误传
				if d.Type()&fs.ModeSymlink != 0 {
					logf(fmt.Sprintf("跳过符号链接: %s", childPath))
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}

				if isExcluded(name, relEx, p.Excludes) {
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}

				if d.IsDir() {
					return nil
				}
				info, err := d.Info()
				if err != nil {
					return err
				}
				if !info.Mode().IsRegular() {
					return nil
				}

				key := filepath.ToSlash(relInDir)
				if prev, exists := fileMap[key]; exists {
					return fmt.Errorf("打包文件冲突：压缩包内路径 '%s' 同时来自 [%s] 和 [%s]，请调整打包项", key, prev, childPath)
				}
				fileMap[key] = childPath
				conflictOrigin[key] = childPath
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
	}

	if len(fileMap) == 0 {
		return nil, fmt.Errorf("匹配到的文件全部被排除规则过滤掉了，请检查排除规则")
	}

	mode := strings.ToLower(strings.TrimSpace(p.Mode))
	if mode == "" {
		mode = "auto"
	}

	if mode == "raw" && len(fileMap) != 1 {
		return nil, fmt.Errorf("打包模式为 raw（不打包原样上传），但匹配到了 %d 个文件，请调整打包项或改用 auto 模式", len(fileMap))
	}

	if (mode == "auto" || mode == "raw") && len(fileMap) == 1 {
		for key, srcPath := range fileMap {
			_ = key
			logf(fmt.Sprintf("单文件直通（免压缩）：%s", srcPath))
			return &PackageResult{
				Path:      srcPath,
				Name:      filepath.Base(srcPath),
				IsArchive: false,
				TempDir:   "",
			}, nil
		}
	}

	// 生成 .tar.gz
	archiveName := strings.TrimSpace(p.ArchiveName)
	if archiveName == "" {
		archiveName = fmt.Sprintf("%s-%s.tar.gz", archiveBaseName, time.Now().Format("20060102-150405"))
	}
	archiveName = sanitizeFileName(archiveName)
	if !strings.HasSuffix(strings.ToLower(archiveName), ".tar.gz") && !strings.HasSuffix(strings.ToLower(archiveName), ".tgz") {
		archiveName += ".tar.gz"
	}

	tempDir, err := os.MkdirTemp("", "local-deploy-pkg-*")
	if err != nil {
		return nil, fmt.Errorf("创建临时打包目录失败: %w", err)
	}
	outPath := filepath.Join(tempDir, archiveName)
	outFile, err := os.Create(outPath)
	if err != nil {
		_ = os.RemoveAll(tempDir)
		return nil, fmt.Errorf("创建压缩包文件失败: %w", err)
	}

	gzWriter := gzip.NewWriter(outFile)
	tarWriter := tar.NewWriter(gzWriter)

	keys := make([]string, 0, len(fileMap))
	for k := range fileMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	logf(fmt.Sprintf("正在打包 %d 个文件到 %s ...", len(keys), archiveName))
	var writeErr error
	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			writeErr = err
			break
		}
		srcPath := fileMap[key]
		info, err := os.Stat(srcPath)
		if err != nil {
			writeErr = err
			break
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			writeErr = err
			break
		}
		// 压缩包内统一使用正斜杠路径（Linux 解压兼容）
		hdr.Name = path.Clean(filepath.ToSlash(key))
		hdr.Mode = 0644
		if strings.HasSuffix(strings.ToLower(key), ".sh") || info.Mode()&0111 != 0 {
			hdr.Mode = 0755
		}
		hdr.Format = tar.FormatPAX

		if err := tarWriter.WriteHeader(hdr); err != nil {
			writeErr = err
			break
		}
		f, err := os.Open(srcPath)
		if err != nil {
			writeErr = err
			break
		}
		_, copyErr := io.Copy(tarWriter, f)
		_ = f.Close()
		if copyErr != nil {
			writeErr = copyErr
			break
		}
	}

	if closeErr := tarWriter.Close(); writeErr == nil && closeErr != nil {
		writeErr = closeErr
	}
	if closeErr := gzWriter.Close(); writeErr == nil && closeErr != nil {
		writeErr = closeErr
	}
	if closeErr := outFile.Close(); writeErr == nil && closeErr != nil {
		writeErr = closeErr
	}
	if writeErr != nil {
		_ = os.RemoveAll(tempDir)
		return nil, fmt.Errorf("写入压缩包失败: %w", writeErr)
	}

	logf(fmt.Sprintf("打包完成：%s", outPath))
	return &PackageResult{
		Path:      outPath,
		Name:      archiveName,
		IsArchive: true,
		TempDir:   tempDir,
	}, nil
}
