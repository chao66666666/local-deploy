// Author: zhangmengchao

package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// dataDirPointerFile 自定义数据目录指针文件名，固定存放在默认配置目录下
const dataDirPointerFile = "data-dir.txt"

// DefaultDataDir 返回默认数据目录 %APPDATA%\LocalDeploy
func DefaultDataDir() (string, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("获取用户配置目录失败: %w", err)
	}
	return filepath.Join(cfgDir, "LocalDeploy"), nil
}

// ResolveDataDir 解析实际数据目录：默认配置目录下存在 data-dir.txt 指针文件且内容有效时
// 使用其中记录的自定义目录，否则回退默认目录
func ResolveDataDir() (string, error) {
	defaultDir, err := DefaultDataDir()
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(filepath.Join(defaultDir, dataDirPointerFile))
	if err != nil {
		return defaultDir, nil
	}
	custom := strings.TrimSpace(string(raw))
	if custom == "" {
		return defaultDir, nil
	}
	return custom, nil
}

// WriteDataDirPointer 将自定义数据目录写入指针文件（位于默认配置目录下）；
// 传空或与默认目录相同时删除指针文件，恢复使用默认目录
func WriteDataDirPointer(dir string) error {
	defaultDir, err := DefaultDataDir()
	if err != nil {
		return err
	}
	pointerPath := filepath.Join(defaultDir, dataDirPointerFile)
	dir = strings.TrimSpace(dir)
	if dir == "" || SamePath(dir, defaultDir) {
		if err := os.Remove(pointerPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("删除数据目录指针文件失败: %w", err)
		}
		return nil
	}
	if err := os.MkdirAll(defaultDir, 0755); err != nil {
		return fmt.Errorf("创建默认配置目录失败: %w", err)
	}
	if err := os.WriteFile(pointerPath, []byte(dir), 0644); err != nil {
		return fmt.Errorf("写入数据目录指针文件失败: %w", err)
	}
	return nil
}

// SamePath 判断两个本地路径是否指向同一位置（Windows 下忽略大小写）
func SamePath(a, b string) bool {
	ca := filepath.Clean(strings.TrimSpace(a))
	cb := filepath.Clean(strings.TrimSpace(b))
	return strings.EqualFold(ca, cb)
}

// Open 打开 SQLite 数据库并执行 PRAGMA、迁移与僵尸任务恢复
func Open(dataDir string) (*sql.DB, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	dbPath := filepath.Join(dataDir, "deploy.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("打开 SQLite 失败: %w", err)
	}

	db.SetMaxOpenConns(1)

	pragmas := []string{
		`PRAGMA journal_mode = WAL;`,
		`PRAGMA busy_timeout = 5000;`,
		`PRAGMA foreign_keys = ON;`,
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("执行 PRAGMA 失败 (%s): %w", p, err)
		}
	}

	if err := RunMigrations(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := RecoverInterruptedTasks(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("恢复中断任务状态失败: %w", err)
	}
	return db, nil
}
