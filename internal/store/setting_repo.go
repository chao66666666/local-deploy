// Author: zhangmengchao

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
)

type SettingRepo struct {
	db *sql.DB
}

func NewSettingRepo(db *sql.DB) *SettingRepo {
	return &SettingRepo{db: db}
}

func (r *SettingRepo) Get(key string) (string, error) {
	var v string
	err := r.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return v, nil
}

func (r *SettingRepo) Set(key string, value string) error {
	_, err := r.db.Exec(`
		INSERT INTO settings(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, key, value)
	return err
}

func (r *SettingRepo) GetJSON(key string, dest any) error {
	s, err := r.Get(key)
	if err != nil || s == "" {
		return err
	}
	return json.Unmarshal([]byte(s), dest)
}

func (r *SettingRepo) SetJSON(key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return r.Set(key, string(b))
}
