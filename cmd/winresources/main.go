// Command winresources adds the app's icon and version metadata to a freshly linked Windows EXE.
package main

import (
	"flag"
	"fmt"
	"github.com/vivaui/viva/tools/winres"
	"layerferry/internal/brand"
	"log"
	"os"
	"path/filepath"
)

func main() {
	exe := flag.String("exe", "", "freshly linked Windows executable")
	version := flag.String("version", "", "application version")
	icon := flag.String("icon", "", "optional multi-size ICO output")
	flag.Parse()
	if err := patch(*exe, *version, *icon); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Windows icon and version resources added:", *version)
}
func patch(exe, version, icon string) error {
	if exe == "" || version == "" {
		return fmt.Errorf("exe and version required")
	}
	ico, err := brand.ICO()
	if err != nil {
		return err
	}
	original, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	patched, err := winres.Patch(original, ico, winres.Info{Name: brand.Name, Description: brand.Description, Version: version, File: brand.Executable})
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(exe), ".resource-*.exe")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	defer f.Close()
	if _, err = f.Write(patched); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(name, exe); err != nil {
		return err
	}
	if icon != "" {
		if err = os.WriteFile(icon, ico, 0644); err != nil {
			return err
		}
	}
	return nil
}
