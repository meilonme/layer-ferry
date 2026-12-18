package main

import (
	"encoding/json"
	"layerferry/internal/database"
	"testing"
)

func TestResourceSettings(t *testing.T) {
	db, err := database.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	defaults, err := loadResourceSettings(db)
	if err != nil || defaults != defaultResourceSettings() {
		t.Fatalf("%+v %v", defaults, err)
	}
	legacy, _ := json.Marshal(map[string]any{"Storage": defaults.Storage, "IdleSeconds": int64(90)})
	if err = db.SetSetting(resourceSettingsKey, string(legacy)); err != nil {
		t.Fatal(err)
	}
	loadedLegacy, err := loadResourceSettings(db)
	if err != nil || loadedLegacy.QuerySeconds != defaults.QuerySeconds || loadedLegacy.IdleSeconds != 90 {
		t.Fatalf("legacy settings: %+v %v", loadedLegacy, err)
	}
	var e resourceEditor
	e.load(defaults)
	e.storage = "250"
	e.pull = "40"
	e.free = "3"
	e.idle = "90"
	r, err := e.parse()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(r)
	if err = db.SetSetting(resourceSettingsKey, string(raw)); err != nil {
		t.Fatal(err)
	}
	got, err := loadResourceSettings(db)
	if err != nil || got != r {
		t.Fatalf("%+v %v", got, err)
	}
	e.storage = "-1"
	if _, err = e.parse(); err == nil {
		t.Fatal("negative limit accepted")
	}
	e.storage = "250"
	e.idle = "3601"
	if _, err = e.parse(); err == nil {
		t.Fatal("bad timeout accepted")
	}
}
