// Author: zhangmengchao

package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveDataDirAndPointer(t *testing.T) {
	// 用临时目录隔离 AppData，避免影响真实用户配置
	t.Setenv("AppData", t.TempDir())

	defaultDir, err := DefaultDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(defaultDir) != "LocalDeploy" {
		t.Fatalf("unexpected default dir: %s", defaultDir)
	}

	// 默认没有指针文件 → 使用默认目录
	got, err := ResolveDataDir()
	if err != nil || got != defaultDir {
		t.Fatalf("expected default dir %s, got %s (%v)", defaultDir, got, err)
	}

	// 写入自定义目录指针
	customDir := filepath.Join(t.TempDir(), "custom-data")
	if err := WriteDataDirPointer(customDir); err != nil {
		t.Fatal(err)
	}
	got, err = ResolveDataDir()
	if err != nil || got != customDir {
		t.Fatalf("expected custom dir %s, got %s (%v)", customDir, got, err)
	}

	// 写回默认目录 → 删除指针文件
	if err := WriteDataDirPointer(defaultDir); err != nil {
		t.Fatal(err)
	}
	got, err = ResolveDataDir()
	if err != nil || got != defaultDir {
		t.Fatalf("expected default dir after reset, got %s (%v)", got, err)
	}
	if _, err := os.Stat(filepath.Join(defaultDir, dataDirPointerFile)); !os.IsNotExist(err) {
		t.Fatalf("pointer file should be removed after reset")
	}

	// SamePath 大小写不敏感
	if !SamePath(`D:\Data\LocalDeploy`, `d:\data\localdeploy`) {
		t.Fatalf("SamePath should ignore case on Windows")
	}
}
