// Author: zhangmengchao

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"local-deploy/internal/model"
)

type ProjectRepo struct {
	db *sql.DB
}

func NewProjectRepo(db *sql.DB) *ProjectRepo {
	return &ProjectRepo{db: db}
}

const projectSelectCols = `p.id, p.name, p.type, p.tag, p.local_path, p.server_id, p.target_dir, p.log_file, p.auto_git_pull, p.steps_json, p.sort_order, p.last_deploy_status, p.last_deploy_at, p.created_at, p.updated_at`

func scanProject(scanner interface{ Scan(dest ...any) error }) (*model.Project, error) {
	p := &model.Project{}
	var stepsJSON string
	err := scanner.Scan(
		&p.ID, &p.Name, &p.Type, &p.Tag, &p.LocalPath, &p.ServerID,
		&p.TargetDir, &p.LogFile, &p.AutoGitPull, &stepsJSON, &p.SortOrder,
		&p.LastDeployStatus, &p.LastDeployAt, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	p.StepsJSON = stepsJSON
	p.Steps = make([]model.Step, 0)
	if stepsJSON != "" {
		_ = json.Unmarshal([]byte(stepsJSON), &p.Steps)
	}
	return p, nil
}

func (r *ProjectRepo) List() ([]model.Project, error) {
	rows, err := r.db.Query(`SELECT ` + projectSelectCols + ` FROM projects p ORDER BY p.sort_order ASC, p.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]model.Project, 0)
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, *p)
	}
	return result, rows.Err()
}

func (r *ProjectRepo) ListDTOs() ([]model.ProjectDTO, error) {
	rows, err := r.db.Query(`
		SELECT ` + projectSelectCols + `, s.name, s.host, s.username
		FROM projects p
		LEFT JOIN servers s ON s.id = p.server_id
		ORDER BY p.sort_order ASC, p.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]model.ProjectDTO, 0)
	for rows.Next() {
		var p model.Project
		var stepsJSON string
		var srvName, srvHost, srvUser sql.NullString
		err := rows.Scan(
			&p.ID, &p.Name, &p.Type, &p.Tag, &p.LocalPath, &p.ServerID,
			&p.TargetDir, &p.LogFile, &p.AutoGitPull, &stepsJSON, &p.SortOrder,
			&p.LastDeployStatus, &p.LastDeployAt, &p.CreatedAt, &p.UpdatedAt,
			&srvName, &srvHost, &srvUser,
		)
		if err != nil {
			return nil, err
		}
		steps := make([]model.Step, 0)
		if stepsJSON != "" {
			_ = json.Unmarshal([]byte(stepsJSON), &steps)
		}
		result = append(result, model.ProjectDTO{
			ID:               p.ID,
			Name:             p.Name,
			Type:             p.Type,
			Tag:              p.Tag,
			LocalPath:        p.LocalPath,
			ServerID:         p.ServerID,
			ServerName:       srvName.String,
			ServerHost:       srvHost.String,
			ServerUsername:   srvUser.String,
			TargetDir:        p.TargetDir,
			LogFile:          p.LogFile,
			AutoGitPull:      p.AutoGitPull,
			Steps:            steps,
			SortOrder:        p.SortOrder,
			LastDeployStatus: p.LastDeployStatus,
			LastDeployAt:     p.LastDeployAt,
			CreatedAt:        p.CreatedAt,
			UpdatedAt:        p.UpdatedAt,
		})
	}
	return result, rows.Err()
}

func (r *ProjectRepo) GetByID(id string) (*model.Project, error) {
	row := r.db.QueryRow(`SELECT `+projectSelectCols+` FROM projects p WHERE p.id = ?`, id)
	p, err := scanProject(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (r *ProjectRepo) Create(p *model.Project) error {
	stepsJSON := p.StepsJSON
	if stepsJSON == "" {
		b, err := json.Marshal(p.Steps)
		if err != nil {
			return err
		}
		stepsJSON = string(b)
	}
	_, err := r.db.Exec(`
		INSERT INTO projects (id, name, type, tag, local_path, server_id, target_dir, log_file, auto_git_pull, steps_json, sort_order, last_deploy_status, last_deploy_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, COALESCE((SELECT MAX(sort_order) + 1 FROM projects), 1), ?, ?, ?, ?)
	`, p.ID, p.Name, p.Type, p.Tag, p.LocalPath, p.ServerID, p.TargetDir, p.LogFile, p.AutoGitPull, stepsJSON, p.LastDeployStatus, p.LastDeployAt, p.CreatedAt, p.UpdatedAt)
	return err
}

func (r *ProjectRepo) Update(p *model.Project) error {
	b, err := json.Marshal(p.Steps)
	if err != nil {
		return err
	}
	res, err := r.db.Exec(`
		UPDATE projects
		SET name=?, type=?, tag=?, local_path=?, server_id=?, target_dir=?, log_file=?, auto_git_pull=?, steps_json=?, updated_at=?
		WHERE id=?
	`, p.Name, p.Type, p.Tag, p.LocalPath, p.ServerID, p.TargetDir, p.LogFile, p.AutoGitPull, string(b), p.UpdatedAt, p.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("项目不存在: %s", p.ID)
	}
	return nil
}

func (r *ProjectRepo) UpdateDeployStatus(id string, status string, deployAt string) error {
	_, err := r.db.Exec(`UPDATE projects SET last_deploy_status = ?, last_deploy_at = ? WHERE id = ?`, status, deployAt, id)
	return err
}

func (r *ProjectRepo) Delete(id string) error {
	_, err := r.db.Exec(`DELETE FROM projects WHERE id = ?`, id)
	return err
}
