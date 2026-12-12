package main

import (
	"layerferry/internal/database"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func TestThemePersistence(t *testing.T) {
	dir := t.TempDir()
	db, err := database.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	mode, err := loadTheme(db)
	if err != nil || mode != themeDark {
		t.Fatalf("default %v %v", mode, err)
	}
	palette := darkAppearance()
	m := model{store: db, themeMode: mode, themePalette: &palette}
	if err = m.setAppearance(themeLight); err != nil {
		t.Fatal(err)
	}
	if palette != lightAppearance() {
		t.Fatal("theme did not update")
	}
	if err = m.setAppearance("invalid"); err == nil {
		t.Fatal("invalid mode accepted")
	}
	db.Close()
	db, err = database.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	got, err := loadTheme(db)
	if err != nil || got != themeLight {
		t.Fatalf("persisted %v %v", got, err)
	}
}
func TestThemeSystemAndLivePaint(t *testing.T) {
	db, err := database.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var inv app.Invalidator
	palette := darkAppearance()
	m := model{store: db, themeMode: themeDark, themePalette: &palette, invalidator: &inv}
	var rendered ui.Theme
	page := ui.NewPage(ui.PageConfig{Theme: &palette, View: func(c ui.C) { rendered = *c.Theme(); ui.Text(c, "Theme test") }})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 640, Height: 480, Invalidator: &inv}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	stop := app.WatchSystemAppearance(func() {
		if m.themeMode == themeSystem {
			m.applyAppearance()
		}
	})
	defer stop()
	check := func(want ui.Theme) {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if rendered != want {
			t.Fatal("painted palette differs")
		}
	}
	driver.SetSystemAppearance(app.AppearanceLight)
	check(darkAppearance())
	if err = m.setAppearance(themeLight); err != nil {
		t.Fatal(err)
	}
	check(lightAppearance())
	driver.SetSystemAppearance(app.AppearanceDark)
	check(lightAppearance())
	if err = m.setAppearance(themeSystem); err != nil {
		t.Fatal(err)
	}
	check(darkAppearance())
	driver.SetSystemAppearance(app.AppearanceLight)
	check(lightAppearance())
	driver.SetSystemAppearance(app.AppearanceDark)
	check(darkAppearance())
	if resolveTheme(themeSystem, app.AppearanceUnknown) != darkAppearance() {
		t.Fatal("unknown appearance fallback")
	}
}
