package database

import (
	"encoding/json"
	"fmt"
	"layerferry/internal/task"
)

func (s *Store) LoadTasks() ([]task.Record, error) {
	rows, err := s.db.Query("SELECT id,record FROM task_history ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []task.Record
	for rows.Next() {
		var id uint64
		var raw string
		var r task.Record
		if err = rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &r); err != nil {
			return nil, err
		}
		if r.ID != id {
			return nil, fmt.Errorf("task history ID mismatch")
		}
		records = append(records, r)
	}
	return records, rows.Err()
}

// ReplaceTasks records the bounded snapshot as one transaction.
func (s *Store) ReplaceTasks(records []task.Record) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM task_history"); err != nil {
		return err
	}
	for _, r := range records {
		raw, err := json.Marshal(r)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT INTO task_history(id,record) VALUES(?,?)", r.ID, string(raw)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
