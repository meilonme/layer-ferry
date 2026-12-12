package database

import "testing"

func TestSyncProfiles(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveSyncProfile("sample", `{"Selection":"demo:v1"}`); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveSyncProfile("sample", `{"Selection":"demo:v2"}`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.SyncProfiles()
	if err != nil || len(list) != 1 || list[0].Config != `{"Selection":"demo:v2"}` {
		t.Fatalf("%+v %v", list, err)
	}
	if err = s.RemoveSyncProfile("sample"); err != nil {
		t.Fatal(err)
	}
	list, err = s.SyncProfiles()
	if err != nil || len(list) != 0 {
		t.Fatalf("%+v %v", list, err)
	}
}
