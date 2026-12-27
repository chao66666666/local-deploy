// Author: zhangmengchao

package store

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"local-deploy/internal/model"
	"local-deploy/internal/security"
)

func TestStoreCRUDAndMigration(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(dir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer db.Close()

	// 重复打开幂等
	if err := RunMigrations(db); err != nil {
		t.Fatalf("second RunMigrations failed: %v", err)
	}
	db2, err := Open(filepath.Join(dir, "sub"))
	if err != nil {
		t.Fatalf("second Open different dir failed: %v", err)
	}
	_ = db2.Close()

	encPwd, err := security.EncryptString("secret-pass-中文")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Format(time.RFC3339Nano)
	srvRepo := NewServerRepo(db)
	srv := &model.Server{
		ID: "srv-1", Name: "测试服务器", Host: "192.168.1.10", Port: 22,
		Username: "root", AuthType: "password", PasswordEnc: encPwd,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := srvRepo.Create(srv); err != nil {
		t.Fatal(err)
	}

	// 验证数据库中直接查询 password_enc 为密文
	rawPwd, err := security.DecryptString(encPwd)
	if err != nil || rawPwd != "secret-pass-中文" {
		t.Fatalf("decrypt failed: %q %v", rawPwd, err)
	}
	var storedEnc string
	if err := db.QueryRow(`SELECT password_enc FROM servers WHERE id='srv-1'`).Scan(&storedEnc); err != nil {
		t.Fatal(err)
	}
	if storedEnc == "secret-pass-中文" || strings.Contains(storedEnc, "secret") {
		t.Fatalf("database stored plaintext password!")
	}

	dtos, err := srvRepo.ListDTOs()
	if err != nil {
		t.Fatal(err)
	}
	if len(dtos) != 1 || !dtos[0].HasPassword || dtos[0].ProjectCount != 0 {
		t.Fatalf("unexpected server DTOs: %+v", dtos)
	}

	projRepo := NewProjectRepo(db)
	p := &model.Project{
		ID: "p-1", Name: "订单服务", Type: "springboot", LocalPath: `D:\proj\order`,
		ServerID: "srv-1", TargetDir: "/opt/order", LogFile: "/opt/order/app.log",
		AutoGitPull: true,
		Steps: []model.Step{{ID: "s1", Name: "构建", Type: "local_cmd", Group: "build", Enabled: true}},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := projRepo.Create(p); err != nil {
		t.Fatal(err)
	}
	_ = projRepo.Create(&model.Project{
		ID: "p-2", Name: "管理后台前端", Type: "web_dist", LocalPath: `D:\proj\web`,
		ServerID: "srv-1", TargetDir: "/www/html", CreatedAt: now, UpdatedAt: now,
	})

	names, err := srvRepo.GetProjectNamesByServer("srv-1")
	if err != nil || len(names) != 2 {
		t.Fatalf("expected 2 project names, got %v (%v)", names, err)
	}

	projDTOs, err := projRepo.ListDTOs()
	if err != nil || len(projDTOs) != 2 {
		t.Fatalf("ListDTOs failed: %v", err)
	}
	if projDTOs[0].ServerName != "测试服务器" || projDTOs[0].ServerHost != "192.168.1.10" {
		t.Fatalf("server join fields missing: %+v", projDTOs[0])
	}
	// autoGitPull 持久化与更新
	if !projDTOs[0].AutoGitPull || projDTOs[1].AutoGitPull {
		t.Fatalf("unexpected autoGitPull values: %+v / %+v", projDTOs[0], projDTOs[1])
	}
	p.AutoGitPull = false
	p.UpdatedAt = now
	if err := projRepo.Update(p); err != nil {
		t.Fatal(err)
	}
	updatedP, err := projRepo.GetByID("p-1")
	if err != nil || updatedP == nil || updatedP.AutoGitPull {
		t.Fatalf("expected autoGitPull updated to false, got %+v (%v)", updatedP, err)
	}

	// 删除被引用的服务器应触发外键约束
	if err := srvRepo.Delete("srv-1"); err == nil {
		t.Fatalf("expected FK restrict when deleting referenced server")
	}

	// 历史记录测试
	histRepo := NewHistoryRepo(db)
	start := time.Now().Format(time.RFC3339Nano)
	for i := 0; i < 5; i++ {
		status := "success"
		if i%2 == 1 {
			status = "failed"
		}
		err := histRepo.Insert(&model.DeployRecord{
			ID: "rec-" + string(rune('a'+i)), ProjectID: "p-1", ProjectName: "订单服务",
			ProjectType: "springboot", ServerID: "srv-1", ServerName: "测试服务器", ServerHost: "192.168.1.10",
			Status: status, StartTime: start, StepsSnapshotJSON: "[]",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	failedList, err := histRepo.List(model.HistoryFilter{Status: "failed", Limit: 10})
	if err != nil || len(failedList) != 2 {
		t.Fatalf("expected 2 failed records, got %d (%v)", len(failedList), err)
	}
	limited, err := histRepo.List(model.HistoryFilter{ProjectID: "p-1", Limit: 2, Offset: 0})
	if err != nil || len(limited) != 2 {
		t.Fatalf("pagination failed: %v", err)
	}
	_ = histRepo.UpdateLogText("rec-a", "hello log line 1\nhello log line 2\n")
	rec, err := histRepo.GetByID("rec-a")
	if err != nil || rec.LogText == "" {
		t.Fatalf("log text not updated: %v", err)
	}
	end := time.Now().Format(time.RFC3339Nano)
	_ = histRepo.Finish("rec-b", "success", "", end, 1234, "/opt/.local-deploy-backups/p-1/bk1")
	_ = histRepo.MarkRolledBack("rec-b")
	recB, _ := histRepo.GetByID("rec-b")
	if recB.Status != "rolled_back" || recB.BackupPath == "" || recB.DurationMs != 1234 {
		t.Fatalf("Finish/MarkRolledBack failed: %+v", recB)
	}

	// 僵尸 running 恢复
	_ = histRepo.Insert(&model.DeployRecord{
		ID: "rec-stuck", ProjectID: "p-1", ProjectName: "订单服务", Status: "running", StartTime: start, StepsSnapshotJSON: "[]",
	})
	_ = projRepo.UpdateDeployStatus("p-1", "running", start)
	if err := RecoverInterruptedTasks(db); err != nil {
		t.Fatal(err)
	}
	stuck, _ := histRepo.GetByID("rec-stuck")
	if stuck.Status != "canceled" || stuck.ErrorMessage == "" {
		t.Fatalf("stuck record not recovered: %+v", stuck)
	}

	// Settings 读写
	setRepo := NewSettingRepo(db)
	if err := setRepo.Set("k1", "v1"); err != nil {
		t.Fatal(err)
	}
	if err := setRepo.Set("k1", "v2"); err != nil {
		t.Fatal(err)
	}
	v, err := setRepo.Get("k1")
	if err != nil || v != "v2" {
		t.Fatalf("settings upsert failed: %q %v", v, err)
	}
}
