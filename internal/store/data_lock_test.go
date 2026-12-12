package store

import "testing"

func TestDataLock(t *testing.T) {
	dir := t.TempDir()
	lock, err := LockDataDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	if l, err := LockDataDirectory(dir); err == nil {
		l.Close()
		lock.Close()
		t.Fatal("duplicate data lock accepted")
	}
	if err = lock.Close(); err != nil {
		t.Fatal(err)
	}
	lock, err = LockDataDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
}
