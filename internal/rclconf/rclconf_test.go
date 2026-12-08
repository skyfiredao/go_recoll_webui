// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

package rclconf

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	conf := `# comment
topdirs = /a/b "/c d/e"
webui_maxperpage = 50
webui_nojsoncsv = 1
webui_defaultsort = mtime
webui_mount_/a/b = https://x/docs

[/a/b]
someSectionKey = ignored
`
	if err := os.WriteFile(filepath.Join(dir, "recoll.conf"), []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	c := Load(dir)

	if len(c.TopDirs) != 2 || c.TopDirs[0] != "/a/b" || c.TopDirs[1] != "/c d/e" {
		t.Errorf("TopDirs = %v, want [/a/b, /c d/e]", c.TopDirs)
	}
	if c.Int("webui_maxperpage", 0) != 50 {
		t.Errorf("maxperpage = %d", c.Int("webui_maxperpage", 0))
	}
	if !c.Bool("webui_nojsoncsv") {
		t.Errorf("nojsoncsv should be true")
	}
	if c.Str("webui_defaultsort", "") != "mtime" {
		t.Errorf("defaultsort = %q", c.Str("webui_defaultsort", ""))
	}
	if c.Str("webui_mount_/a/b", "") != "https://x/docs" {
		t.Errorf("mount = %q", c.Str("webui_mount_/a/b", ""))
	}
	// Keys after the [section] line must NOT be parsed.
	if _, ok := c.Params["someSectionKey"]; ok {
		t.Errorf("section key leaked into params")
	}
}

func TestLoadMissingFile(t *testing.T) {
	c := Load(t.TempDir()) // no recoll.conf present
	if len(c.TopDirs) != 0 || len(c.Params) != 0 {
		t.Errorf("missing file should yield empty conf, got %+v", c)
	}
	// Accessors return defaults.
	if c.Int("x", 7) != 7 || c.Str("y", "z") != "z" || c.Bool("w") {
		t.Errorf("accessor defaults wrong")
	}
}
