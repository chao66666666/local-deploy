// Author: zhangmengchao

package pipeline

import (
	"path"
	"sort"
	"strings"
)

// ExpandVars 仅替换 vars 中定义的 ${key} 变量，未定义的 ${VAR}（如 bash 自身变量）原样保留
func ExpandVars(s string, vars map[string]string) string {
	if s == "" || len(vars) == 0 || !strings.Contains(s, "${") {
		return s
	}
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	// 长 key 排前面，避免短前缀先匹配
	sort.Slice(keys, func(i, j int) bool {
		return len(keys[i]) > len(keys[j])
	})

	pairs := make([]string, 0, len(keys)*2)
	for _, k := range keys {
		pairs = append(pairs, "${"+k+"}", vars[k])
	}
	replacer := strings.NewReplacer(pairs...)
	return replacer.Replace(s)
}

// ShellQuote 安全的 shell 单引号转义
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

// PosixParent 获取 Linux 路径的父目录（始终以 / 分隔）
func PosixParent(p string) string {
	trimmed := strings.TrimRight(p, "/")
	if trimmed == "" {
		return "/"
	}
	return path.Dir(trimmed)
}

// TrimTrailingSlash 去掉尾部多余斜杠（根目录 "/" 保留）
func TrimTrailingSlash(p string) string {
	p = strings.TrimSpace(p)
	for len(p) > 1 && strings.HasSuffix(p, "/") {
		p = strings.TrimSuffix(p, "/")
	}
	return p
}
