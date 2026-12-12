package applog

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Log struct {
	file   *os.File
	Path   string
	Logger *slog.Logger
}

func Open(dir string, now time.Time) (*Log, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if f.Type().IsRegular() && strings.HasSuffix(f.Name(), ".jsonl") {
			prefix := "layerferry-"
			if strings.HasPrefix(f.Name(), "docker-ui-") {
				prefix = "docker-ui-"
			}
			if !strings.HasPrefix(f.Name(), prefix) {
				continue
			}
			day, err := time.ParseInLocation("2006-01-02", strings.TrimSuffix(strings.TrimPrefix(f.Name(), prefix), ".jsonl"), now.Location())
			if err == nil && day.Format("2006-01-02") < now.AddDate(0, 0, -30).Format("2006-01-02") {
				_ = os.Remove(filepath.Join(dir, f.Name()))
			}
		}
	}
	path := filepath.Join(dir, "layerferry-"+now.Format("2006-01-02")+".jsonl")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	return &Log{file: file, Path: path, Logger: slog.New(slog.NewJSONHandler(file, nil))}, nil
}
func (l *Log) Close() error { return l.file.Close() }
func (l *Log) Tail() (string, error) {
	f, err := os.Open(l.Path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	start := max(info.Size()-16384, 0)
	if _, err = f.Seek(start, io.SeekStart); err != nil {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(f, 16384))
	if err != nil {
		return "", err
	}
	if start > 0 {
		_, rest, ok := strings.Cut(string(data), "\n")
		if ok {
			return rest, nil
		}
		return fmt.Sprintf("日志片段过长（%d bytes）", len(data)), nil
	}
	return string(data), nil
}
