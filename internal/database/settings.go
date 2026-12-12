package database

import (
	"database/sql"
	"errors"
)

func (s *Store) Setting(name string) (string, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM settings WHERE name=?", name).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}
func (s *Store) SetSetting(name, value string) error {
	_, err := s.db.Exec("INSERT INTO settings(name,value) VALUES(?,?) ON CONFLICT(name) DO UPDATE SET value=excluded.value", name, value)
	return err
}
