// Author: zhangmengchao

package store

import (
	"database/sql"
	"fmt"
	"time"
)

type migration struct {
	version int
	sql     string
}

var migrations = []migration{
	{version: 1, sql: migration001Init},
	{version: 2, sql: migration002AddAutoGitPull},
}

// RunMigrations 按版本升序在事务内执行数据库迁移
func RunMigrations(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`)
	if err != nil {
		return fmt.Errorf("创建迁移记录表失败: %w", err)
	}

	for _, m := range migrations {
		var count int
		err = db.QueryRow(`SELECT COUNT(1) FROM schema_migrations WHERE version = ?`, m.version).Scan(&count)
		if err != nil {
			return fmt.Errorf("查询迁移版本失败: %w", err)
		}
		if count > 0 {
			continue
		}

		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("开启迁移事务失败: %w", err)
		}
		if _, err = tx.Exec(m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("执行迁移 v%d 失败: %w", m.version, err)
		}
		now := time.Now().Format(time.RFC3339Nano)
		if _, err = tx.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, m.version, now); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("记录迁移版本失败: %w", err)
		}
		if err = tx.Commit(); err != nil {
			return fmt.Errorf("提交迁移事务失败: %w", err)
		}
	}
	return nil
}

// RecoverInterruptedTasks 清理应用上次退出遗留的 running 僵尸记录
func RecoverInterruptedTasks(db *sql.DB) error {
	now := time.Now().Format(time.RFC3339Nano)
	_, err := db.Exec(`
		UPDATE deploy_records
		SET status = 'canceled', error_message = '上次应用退出导致任务中断', end_time = ?
		WHERE status = 'running'
	`, now)
	if err != nil {
		return err
	}
	_, err = db.Exec(`
		UPDATE projects
		SET last_deploy_status = 'canceled'
		WHERE last_deploy_status = 'running'
	`)
	return err
}
