package database

import (
	"encoding/json"
	"errors"
	"strings"
)

type SyncProfile struct{ Name, Config string }

func (s *Store) SaveSyncProfile(name, config string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 128 || len(config) > 1<<20 || !json.Valid([]byte(config)) {
		return errors.New("同步模板名称或内容无效")
	}
	_, err := s.db.Exec("INSERT INTO sync_profiles(name,config) VALUES(?,?) ON CONFLICT(name) DO UPDATE SET config=excluded.config", name, config)
	return err
}
func (s *Store) CreateSyncProfile(name, config string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 128 || len(config) > 1<<20 || !json.Valid([]byte(config)) {
		return errors.New("同步模板名称或内容无效")
	}
	result, err := s.db.Exec("INSERT INTO sync_profiles(name,config) VALUES(?,?) ON CONFLICT(name) DO NOTHING", name, config)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("模板名称重复")
	}
	return nil
}
func (s *Store) SyncProfiles() ([]SyncProfile, error) {
	rows, err := s.db.Query("SELECT name,config FROM sync_profiles ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []SyncProfile
	for rows.Next() {
		var p SyncProfile
		if err = rows.Scan(&p.Name, &p.Config); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}
func (s *Store) RemoveSyncProfile(name string) error {
	_, err := s.db.Exec("DELETE FROM sync_profiles WHERE name=?", name)
	return err
}
