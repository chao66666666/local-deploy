// Author: zhangmengchao

package store

import (
	"database/sql"
	"errors"
	"fmt"

	"local-deploy/internal/model"
)

type ServerRepo struct {
	db *sql.DB
}

func NewServerRepo(db *sql.DB) *ServerRepo {
	return &ServerRepo{db: db}
}

func scanServer(scanner interface{ Scan(dest ...any) error }) (*model.Server, error) {
	s := &model.Server{}
	err := scanner.Scan(
		&s.ID, &s.Name, &s.Host, &s.Port, &s.Username, &s.AuthType,
		&s.PasswordEnc, &s.PrivateKeyPath, &s.PassphraseEnc, &s.SudoPasswordEnc,
		&s.Remark, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return s, nil
}

const serverSelectCols = `id, name, host, port, username, auth_type, password_enc, private_key_path, passphrase_enc, sudo_password_enc, remark, created_at, updated_at`

func (r *ServerRepo) List() ([]model.Server, error) {
	rows, err := r.db.Query(`SELECT ` + serverSelectCols + ` FROM servers ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]model.Server, 0)
	for rows.Next() {
		s, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, *s)
	}
	return result, rows.Err()
}

func (r *ServerRepo) ListDTOs() ([]model.ServerDTO, error) {
	rows, err := r.db.Query(`
		SELECT s.id, s.name, s.host, s.port, s.username, s.auth_type,
		       s.password_enc, s.private_key_path, s.passphrase_enc, s.sudo_password_enc,
		       s.remark, s.created_at, s.updated_at, COUNT(p.id) AS project_count
		FROM servers s
		LEFT JOIN projects p ON p.server_id = s.id
		GROUP BY s.id
		ORDER BY s.created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]model.ServerDTO, 0)
	for rows.Next() {
		var s model.Server
		var dto model.ServerDTO
		var projectCount int
		err := rows.Scan(
			&s.ID, &s.Name, &s.Host, &s.Port, &s.Username, &s.AuthType,
			&s.PasswordEnc, &s.PrivateKeyPath, &s.PassphraseEnc, &s.SudoPasswordEnc,
			&s.Remark, &s.CreatedAt, &s.UpdatedAt, &projectCount,
		)
		if err != nil {
			return nil, err
		}
		dto = ToServerDTO(&s)
		dto.ProjectCount = projectCount
		result = append(result, dto)
	}
	return result, rows.Err()
}

// ToServerDTO 转换为不含密文的安全视图
func ToServerDTO(s *model.Server) model.ServerDTO {
	return model.ServerDTO{
		ID:              s.ID,
		Name:            s.Name,
		Host:            s.Host,
		Port:            s.Port,
		Username:        s.Username,
		AuthType:        s.AuthType,
		HasPassword:     s.PasswordEnc != "",
		PrivateKeyPath:  s.PrivateKeyPath,
		HasPassphrase:   s.PassphraseEnc != "",
		HasSudoPassword: s.SudoPasswordEnc != "",
		Remark:          s.Remark,
		CreatedAt:       s.CreatedAt,
		UpdatedAt:       s.UpdatedAt,
	}
}

func (r *ServerRepo) GetByID(id string) (*model.Server, error) {
	row := r.db.QueryRow(`SELECT `+serverSelectCols+` FROM servers WHERE id = ?`, id)
	s, err := scanServer(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (r *ServerRepo) FindByHostPortUser(host string, port int, username string) (*model.Server, error) {
	row := r.db.QueryRow(`SELECT `+serverSelectCols+` FROM servers WHERE host = ? AND port = ? AND username = ? LIMIT 1`, host, port, username)
	s, err := scanServer(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (r *ServerRepo) Create(s *model.Server) error {
	_, err := r.db.Exec(`
		INSERT INTO servers (id, name, host, port, username, auth_type, password_enc, private_key_path, passphrase_enc, sudo_password_enc, remark, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, s.ID, s.Name, s.Host, s.Port, s.Username, s.AuthType, s.PasswordEnc, s.PrivateKeyPath, s.PassphraseEnc, s.SudoPasswordEnc, s.Remark, s.CreatedAt, s.UpdatedAt)
	return err
}

func (r *ServerRepo) Update(s *model.Server) error {
	res, err := r.db.Exec(`
		UPDATE servers
		SET name=?, host=?, port=?, username=?, auth_type=?, password_enc=?, private_key_path=?, passphrase_enc=?, sudo_password_enc=?, remark=?, updated_at=?
		WHERE id=?
	`, s.Name, s.Host, s.Port, s.Username, s.AuthType, s.PasswordEnc, s.PrivateKeyPath, s.PassphraseEnc, s.SudoPasswordEnc, s.Remark, s.UpdatedAt, s.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("服务器不存在: %s", s.ID)
	}
	return nil
}

func (r *ServerRepo) Delete(id string) error {
	_, err := r.db.Exec(`DELETE FROM servers WHERE id = ?`, id)
	return err
}

func (r *ServerRepo) GetProjectNamesByServer(serverID string) ([]string, error) {
	rows, err := r.db.Query(`SELECT name FROM projects WHERE server_id = ? ORDER BY name ASC`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}
