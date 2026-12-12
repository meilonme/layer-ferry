package main

import (
	"errors"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// Native pickers run a nested Windows message loop. Never open one while
// the current UI event pass is still delivering the button click.
type nativeDialogs struct {
	pending   bool
	save      func(app.SaveFileOptions) (string, error)
	open      func(app.OpenFileOptions) ([]string, error)
	directory func(app.OpenDirectoryOptions) (string, error)
}

func (d *nativeDialogs) after(schedule func(func()), action func()) {
	if d.pending {
		return
	}
	d.pending = true
	schedule(func() {
		defer func() { d.pending = false }()
		action()
	})
}
func (d *nativeDialogs) chooseSave(c ui.C, opts app.SaveFileOptions, path, status *string) {
	opts.Title = L(opts.Title)
	for i := range opts.Filters {
		opts.Filters[i].Name = L(opts.Filters[i].Name)
	}
	d.after(c.After, func() {
		picker := d.save
		if picker == nil {
			picker = app.SaveFile
		}
		p, err := picker(opts)
		if errors.Is(err, app.ErrCanceled) {
			return
		}
		if err != nil {
			*status = err.Error()
			return
		}
		if p != "" {
			*path = p
		}
	})
}
func (d *nativeDialogs) chooseFiles(c ui.C, opts app.OpenFileOptions, done func([]string), status *string) {
	opts.Title = L(opts.Title)
	for i := range opts.Filters {
		opts.Filters[i].Name = L(opts.Filters[i].Name)
	}
	d.after(c.After, func() {
		picker := d.open
		if picker == nil {
			picker = app.OpenFiles
		}
		paths, err := picker(opts)
		if errors.Is(err, app.ErrCanceled) {
			return
		}
		if err != nil {
			*status = err.Error()
			return
		}
		if len(paths) > 0 {
			done(paths)
		}
	})
}
func (d *nativeDialogs) chooseDirectory(c ui.C, opts app.OpenDirectoryOptions, path, status *string) {
	opts.Title = L(opts.Title)
	d.after(c.After, func() {
		picker := d.directory
		if picker == nil {
			picker = app.OpenDirectory
		}
		p, err := picker(opts)
		if errors.Is(err, app.ErrCanceled) {
			return
		}
		if err != nil {
			*status = err.Error()
			return
		}
		if p != "" {
			*path = p
		}
	})
}
