package main

import (
	"github.com/vivaui/viva/headless"
	"os"
	"path/filepath"
	"time"
)

// Render the same real UI state in both languages. Do not persist the
// temporary language override or change the test's underlying data.
func bilingualScreenshot(sess *headless.Session, m *model, path string) (err error) {
	original := m.language
	defer func() {
		m.language = original
		if e := sess.Frame(); err == nil {
			err = e
		}
		if e := sess.Advance(350 * time.Millisecond); err == nil {
			err = e
		}
	}()
	for _, lang := range []languageMode{languageEnglish, languageChinese} {
		m.language = lang
		if err = sess.Frame(); err != nil {
			return err
		}
		if err = sess.Advance(350 * time.Millisecond); err != nil {
			return err
		}
		dest := filepath.Join(filepath.Dir(path), string(lang))
		if err = os.MkdirAll(dest, 0700); err != nil {
			return err
		}
		if err = sess.Screenshot(filepath.Join(dest, filepath.Base(path))); err != nil {
			return err
		}
	}
	return nil
}
