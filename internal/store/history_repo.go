// Author: zhangmengchao

package store

import (
	"database/sql"
	"errors"
	"strings"

	"local-deploy/internal/model"
)

type HistoryRepo struct {
	db *sql.DB
}

func NewHistoryRepo(db *sql.DB) *HistoryRepo {
	return &HistoryRepo{db: db}
}

func (r *HistoryRepo) Insert(rec *model.DeployRecord) error {
	_, err := r.db.Exec(`
		INSERT INTO deploy_records (
			id, project_id, project_name, project_type, server_id, server_name, server_host,
			status, current_step, total_steps, steps_snapshot_json, error_message,
			trigger_type, batch_id, backup_path, start_time, end_time, duration_ms, log_text
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, rec.ID, rec.ProjectID, rec.ProjectName, rec.ProjectType, rec.ServerID, rec.ServerName, rec.ServerHost,
		rec.Status, rec.CurrentStep, rec.TotalSteps, rec.StepsSnapshotJSON, rec.ErrorMessage,
		rec.TriggerType, rec.BatchID, rec.BackupPath, rec.StartTime, rec.EndTime, rec.DurationMs, rec.LogText)
	return err
}

func (r *HistoryRepo) UpdateProgress(id string, currentStep int) error {
	_, err := r.db.Exec(`UPDATE deploy_records SET current_step = ? WHERE id = ?`, currentStep, id)
	return err
}

func (r *HistoryRepo) UpdateLogText(id string, logText string) error {
	_, err := r.db.Exec(`UPDATE deploy_records SET log_text = ? WHERE id = ?`, logText, id)
	return err
}

func (r *HistoryRepo) UpdateStepsSnapshot(id string, snapshotJSON string) error {
	_, err := r.db.Exec(`UPDATE deploy_records SET steps_snapshot_json = ? WHERE id = ?`, snapshotJSON, id)
	return err
}

func (r *HistoryRepo) UpdateBackupPath(id string, backupPath string) error {
	_, err := r.db.Exec(`UPDATE deploy_records SET backup_path = ? WHERE id = ?`, backupPath, id)
	return err
}

func (r *HistoryRepo) Finish(id string, status string, errorMessage string, endTime string, durationMs int64, backupPath string) error {
	_, err := r.db.Exec(`
		UPDATE deploy_records
		SET status = ?, error_message = ?, end_time = ?, duration_ms = ?,
		    backup_path = CASE WHEN ? != '' THEN ? ELSE backup_path END
		WHERE id = ?
	`, status, errorMessage, endTime, durationMs, backupPath, backupPath, id)
	return err
}

func (r *HistoryRepo) MarkRolledBack(id string) error {
	_, err := r.db.Exec(`UPDATE deploy_records SET status = 'rolled_back' WHERE id = ?`, id)
	return err
}

func (r *HistoryRepo) GetByID(id string) (*model.DeployRecord, error) {
	row := r.db.QueryRow(`
		SELECT id, project_id, project_name, project_type, server_id, server_name, server_host,
		       status, current_step, total_steps, steps_snapshot_json, error_message,
		       trigger_type, batch_id, backup_path, start_time, end_time, duration_ms, log_text
		FROM deploy_records WHERE id = ?
	`, id)
	return scanRecord(row)
}

func scanRecord(scanner interface{ Scan(dest ...any) error }) (*model.DeployRecord, error) {
	rec := &model.DeployRecord{}
	err := scanner.Scan(
		&rec.ID, &rec.ProjectID, &rec.ProjectName, &rec.ProjectType, &rec.ServerID, &rec.ServerName, &rec.ServerHost,
		&rec.Status, &rec.CurrentStep, &rec.TotalSteps, &rec.StepsSnapshotJSON, &rec.ErrorMessage,
		&rec.TriggerType, &rec.BatchID, &rec.BackupPath, &rec.StartTime, &rec.EndTime, &rec.DurationMs, &rec.LogText,
	)
	if err != nil {
		return nil, err
	}
	return rec, nil
}

func (r *HistoryRepo) List(filter model.HistoryFilter) ([]model.DeployRecordDTO, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	conds := make([]string, 0)
	args := make([]any, 0)
	if filter.ProjectID != "" {
		conds = append(conds, "project_id = ?")
		args = append(args, filter.ProjectID)
	}
	if filter.Status != "" {
		conds = append(conds, "status = ?")
		args = append(args, filter.Status)
	}
	if strings.TrimSpace(filter.Keyword) != "" {
		like := "%" + strings.TrimSpace(filter.Keyword) + "%"
		conds = append(conds, "(project_name LIKE ? OR server_name LIKE ? OR server_host LIKE ? OR error_message LIKE ?)")
		args = append(args, like, like, like, like)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	args = append(args, limit, offset)

	query := `
		SELECT id, project_id, project_name, project_type, server_id, server_name, server_host,
		       status, current_step, total_steps, error_message,
		       trigger_type, batch_id, backup_path, start_time, end_time, duration_ms
		FROM deploy_records` + where + ` ORDER BY start_time DESC LIMIT ? OFFSET ?`

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]model.DeployRecordDTO, 0)
	for rows.Next() {
		var d model.DeployRecordDTO
		if err := rows.Scan(
			&d.ID, &d.ProjectID, &d.ProjectName, &d.ProjectType, &d.ServerID, &d.ServerName, &d.ServerHost,
			&d.Status, &d.CurrentStep, &d.TotalSteps, &d.ErrorMessage,
			&d.TriggerType, &d.BatchID, &d.BackupPath, &d.StartTime, &d.EndTime, &d.DurationMs,
		); err != nil {
			return nil, err
		}
		result = append(result, d)
	}
	return result, rows.Err()
}

func (r *HistoryRepo) CountToday(today string) (int, int, error) {
	var total, success int
	err := r.db.QueryRow(`
		SELECT COUNT(1), COALESCE(SUM(CASE WHEN status = 'success' THEN 1 ELSE 0 END), 0)
		FROM deploy_records WHERE substr(start_time, 1, 10) = ?
	`, today).Scan(&total, &success)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, 0, err
	}
	return success, total, nil
}
