package database

import (
	"database/sql"
	"errors"
	"fmt"
	"layerferry/internal/registry"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"strings"
)

type Registry struct {
	ID                                      int64
	Name, Address                           string
	Provider, APIAddress, Namespace, CAFile string
	TrustedOrigins                          string
}
type Store struct{ db *sql.DB }

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "metadata.db"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err = migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}
func (s *Store) Close() error { return s.db.Close() }
func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > 5 {
		return fmt.Errorf("不支持数据库版本 %d", version)
	}
	if version == 0 {
		if _, err = tx.Exec("CREATE TABLE IF NOT EXISTS registries (id INTEGER PRIMARY KEY, name TEXT NOT NULL, address TEXT NOT NULL UNIQUE)"); err != nil {
			return err
		}
	}
	if version < 2 {
		for _, col := range []string{"provider", "api_address", "namespace", "ca_file"} {
			if _, err = tx.Exec("ALTER TABLE registries ADD COLUMN " + col + " TEXT NOT NULL DEFAULT ''"); err != nil {
				return err
			}
		}
		if _, err = tx.Exec("PRAGMA user_version=2"); err != nil {
			return err
		}
	}
	if version < 3 {
		if _, err = tx.Exec("CREATE TABLE IF NOT EXISTS sync_profiles (name TEXT PRIMARY KEY, config TEXT NOT NULL); PRAGMA user_version=3"); err != nil {
			return err
		}
	}
	if version < 4 {
		if _, err = tx.Exec("CREATE TABLE IF NOT EXISTS task_history (id INTEGER PRIMARY KEY, record TEXT NOT NULL); CREATE TABLE IF NOT EXISTS settings (name TEXT PRIMARY KEY, value TEXT NOT NULL); PRAGMA user_version=4"); err != nil {
			return err
		}
	}
	if version < 5 {
		if _, err = tx.Exec("ALTER TABLE registries ADD COLUMN trusted_origins TEXT NOT NULL DEFAULT ''; PRAGMA user_version=5"); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) Add(name, address string) error {
	return s.AddConfig(Registry{Name: name, Address: address})
}
func (s *Store) AddConfig(r Registry) error {
	name, address := strings.TrimSpace(r.Name), r.Address
	if err := (registry.CatalogOptions{Provider: r.Provider, APIAddress: r.APIAddress, Namespace: r.Namespace}).Validate(); err != nil {
		return err
	}
	if name == "" {
		return fmt.Errorf("请输入仓库名称")
	}
	u, err := registry.Endpoint(address)
	if err != nil {
		return err
	}
	u.Path = ""
	canonical := u.String()
	r.TrustedOrigins, err = registry.NormalizeTrustedOrigins(r.TrustedOrigins)
	if err != nil {
		return err
	}
	if u.Scheme != "https" && r.TrustedOrigins != "" {
		return fmt.Errorf("HTTP 仓库不能配置可信认证服务")
	}
	if r.ID != 0 {
		res, err := s.db.Exec("UPDATE registries SET name=?,address=?,provider=?,api_address=?,namespace=?,ca_file=?,trusted_origins=? WHERE id=? AND LOWER(address)=LOWER(?)", name, canonical, r.Provider, r.APIAddress, r.Namespace, r.CAFile, r.TrustedOrigins, r.ID, canonical)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("配置不存在或仓库地址已改变；请新建仓库")
		}
		return nil
	}
	var existing int
	if err := s.db.QueryRow("SELECT 1 FROM registries WHERE LOWER(address)=LOWER(?) LIMIT 1", canonical).Scan(&existing); err == nil {
		return fmt.Errorf("仓库地址已存在: %s", canonical)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, err = s.db.Exec("INSERT INTO registries(name,address,provider,api_address,namespace,ca_file,trusted_origins) VALUES(?,?,?,?,?,?,?)", name, canonical, r.Provider, r.APIAddress, r.Namespace, r.CAFile, r.TrustedOrigins)
	return err
}
func (s *Store) List() ([]Registry, error) {
	rows, err := s.db.Query("SELECT id,name,address,provider,api_address,namespace,ca_file,trusted_origins FROM registries ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Registry
	for rows.Next() {
		var r Registry
		if err := rows.Scan(&r.ID, &r.Name, &r.Address, &r.Provider, &r.APIAddress, &r.Namespace, &r.CAFile, &r.TrustedOrigins); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}
func (s *Store) Remove(id int64) error {
	_, err := s.db.Exec("DELETE FROM registries WHERE id=?", id)
	return err
}
