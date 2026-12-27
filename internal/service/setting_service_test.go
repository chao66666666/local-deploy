// Author: zhangmengchao

package service

import (
	"os"
	"path/filepath"
	"testing"

	"local-deploy/internal/store"
)

func TestChangeDataDirMigratesDatabase(t *testing.T) {
	// 用临时目录隔离 AppData，避免影响真实用户配置
	t.Setenv("AppData", t.TempDir())

	oldDir := t.TempDir()
	db, err := store.Open(oldDir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	serverRepo := store.NewServerRepo(db)
	projectRepo := store.NewProjectRepo(db)
	settingRepo := store.NewSettingRepo(db)
	if err := settingRepo.Set("k", "v-before-migrate"); err != nil {
		t.Fatal(err)
	}

	svc := NewSettingService(db, oldDir, serverRepo, projectRepo, settingRepo)

	// 参数校验
	if _, err := svc.ChangeDataDir(""); err == nil {
		t.Fatalf("expected error for empty dir")
	}
	if _, err := svc.ChangeDataDir("relative/dir"); err == nil {
		t.Fatalf("expected error for relative dir")
	}
	if _, err := svc.ChangeDataDir(oldDir); err == nil {
		t.Fatalf("expected error for same dir")
	}

	// 迁移到新目录
	newDir := filepath.Join(t.TempDir(), "custom-data")
	info, err := svc.ChangeDataDir(newDir)
	if err != nil {
		t.Fatalf("ChangeDataDir failed: %v", err)
	}
	if info.DataDir != newDir || info.DBPath != filepath.Join(newDir, "deploy.db") {
		t.Fatalf("unexpected data info: %+v", info)
	}
	if _, err := os.Stat(filepath.Join(newDir, "deploy.db")); err != nil {
		t.Fatalf("migrated db missing: %v", err)
	}

	// 指针文件应指向新目录
	resolved, err := store.ResolveDataDir()
	if err != nil || resolved != newDir {
		t.Fatalf("expected resolved dir %s, got %s (%v)", newDir, resolved, err)
	}

	// 打开新目录的数据库，验证 WAL 中的数据已完整迁移
	db2, err := store.Open(newDir)
	if err != nil {
		t.Fatalf("open migrated db failed: %v", err)
	}
	defer db2.Close()
	v, err := store.NewSettingRepo(db2).Get("k")
	if err != nil || v != "v-before-migrate" {
		t.Fatalf("migrated data mismatch: %q (%v)", v, err)
	}

	// 恢复到默认目录：指针文件被删除
	defaultDir, err := store.DefaultDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ChangeDataDir(defaultDir); err != nil {
		t.Fatalf("restore default dir failed: %v", err)
	}
	resolved, err = store.ResolveDataDir()
	if err != nil || resolved != defaultDir {
		t.Fatalf("expected default dir %s after restore, got %s (%v)", defaultDir, resolved, err)
	}
	if _, err := os.Stat(filepath.Join(defaultDir, "deploy.db")); err != nil {
		t.Fatalf("default dir db missing after restore: %v", err)
	}
}
