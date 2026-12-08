// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

// Package rclconf reads the subset of recoll.conf that the web UI needs:
// topdirs and the webui_* administrator parameters. It parses the top-level
// (unsectioned) "key = value" lines only, which is where these settings live.
package rclconf

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Conf holds the parsed recoll.conf values relevant to the web UI.
type Conf struct {
	TopDirs []string          // topdirs entries (expanded)
	Params  map[string]string // all top-level key=value pairs (raw)
}

// Load reads recoll.conf from confDir. If confDir is empty it falls back to
// $RECOLL_CONFDIR then ~/.recoll. A missing file yields an empty Conf, not an
// error (the UI still works with defaults).
func Load(confDir string) *Conf {
	if confDir == "" {
		confDir = os.Getenv("RECOLL_CONFDIR")
	}
	if confDir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			confDir = filepath.Join(home, ".recoll")
		}
	}
	c := &Conf{Params: map[string]string{}}
	if confDir == "" {
		return c
	}
	f, err := os.Open(filepath.Join(confDir, "recoll.conf"))
	if err != nil {
		return c
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Stop at the first [section]: webui_* and topdirs are top-level.
		if strings.HasPrefix(line, "[") {
			break
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		c.Params[key] = val
	}

	c.TopDirs = expandTopdirs(c.Params["topdirs"])
	return c
}

// expandTopdirs splits a topdirs value (whitespace-separated, may be quoted)
// and expands leading ~.
func expandTopdirs(v string) []string {
	if v == "" {
		return nil
	}
	var out []string
	for _, d := range splitFields(v) {
		out = append(out, expandHome(d))
	}
	return out
}

// splitFields splits on whitespace, honoring double quotes so paths with
// spaces stay intact (mirrors recoll's shell-like parsing).
func splitFields(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
		case (r == ' ' || r == '\t') && !inQuote:
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

// Str returns the string value of a webui_ param, or def if unset.
func (c *Conf) Str(key, def string) string {
	if v, ok := c.Params[key]; ok && v != "" {
		return v
	}
	return def
}

// Int returns the integer value of a webui_ param, or def if unset/invalid.
func (c *Conf) Int(key string, def int) int {
	if v, ok := c.Params[key]; ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return def
}

// Bool returns true if the param is a non-zero integer.
func (c *Conf) Bool(key string) bool {
	return c.Int(key, 0) != 0
}
