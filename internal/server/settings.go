// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

package server

import (
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Built-in hard ceilings for adversarial numeric settings (from cookies/params).
// These bound resource use regardless of the admin webui_maxperpage cap, which
// defaults to 0 (no cap). They are generous for real use but block abuse such
// as perpage=2000000000 or dirdepth=2000000000 that would overflow paging math
// or trigger a full-tree filesystem walk per request.
const (
	hardMaxPerPage    = 1000
	hardMaxResults    = 100000
	hardMaxContext    = 1000
	hardMaxChars      = 100000
	hardMaxDirDepth   = 20
	hardMaxPageOffset = 1000000 // ceiling on (page-1)*perPage
)

// settings are the user-adjustable options persisted in cookies. They mirror
// the webui.py DEFAULTS/settings that apply to a local md/html wiki.
type settings struct {
	PerPage    int               // results per page (0 = no pagination)
	MaxResults int               // hard cap on results (0 = unlimited)
	Context    int               // snippet context words (advisory; see note in server)
	MaxChars   int               // snippet max characters (advisory)
	DirDepth   int               // folder-dropdown depth levels
	Sort       string            // default sort field
	Desc       bool              // default descending
	NoStem     bool              // disable stem expansion
	Collapse   bool              // collapse duplicates
	TimeFmt    string            // Go time layout for displaying mtime
	CSVFields  string            // space-separated field list for CSV export
	TitleLink  string            // action for clicking a result title: view|preview|download|open
	Mounts     map[string]string // topdir -> URL prefix rewrite (for "Open" links)
}

func defaultSettings(perPage int) settings {
	if perPage <= 0 {
		perPage = 25
	}
	return settings{
		PerPage:    perPage,
		MaxResults: 0,
		Context:    30,
		MaxChars:   500,
		DirDepth:   2,
		Sort:       "relevancyrating",
		Desc:       false,
		NoStem:     false,
		Collapse:   false,
		TimeFmt:    "2006-01-02 15:04",
		CSVFields:  "filename title author size time mtype url",
		TitleLink:  "view",
		Mounts:     map[string]string{},
	}
}

// settingsFromRequest overlays cookie values on the defaults (which already
// incorporate recoll.conf webui_* overrides via s.baseSettings).
func (s *Server) settingsFromRequest(r *http.Request) settings {
	cfg := s.baseSettings()

	if c, err := r.Cookie("perpage"); err == nil {
		if n, err := strconv.Atoi(c.Value); err == nil && n >= 0 {
			cfg.PerPage = n
		}
	}
	if c, err := r.Cookie("maxresults"); err == nil {
		if n, err := strconv.Atoi(c.Value); err == nil && n >= 0 {
			cfg.MaxResults = n
		}
	}
	if c, err := r.Cookie("context"); err == nil {
		if n, err := strconv.Atoi(c.Value); err == nil && n >= 0 {
			cfg.Context = n
		}
	}
	if c, err := r.Cookie("maxchars"); err == nil {
		if n, err := strconv.Atoi(c.Value); err == nil && n >= 0 {
			cfg.MaxChars = n
		}
	}
	if c, err := r.Cookie("dirdepth"); err == nil {
		if n, err := strconv.Atoi(c.Value); err == nil && n >= 0 {
			cfg.DirDepth = n
		}
	}
	if c, err := r.Cookie("sort"); err == nil && c.Value != "" {
		cfg.Sort = c.Value
	}
	if c, err := r.Cookie("desc"); err == nil {
		cfg.Desc = c.Value == "1"
	}
	if c, err := r.Cookie("nostem"); err == nil {
		cfg.NoStem = c.Value == "1"
	}
	if c, err := r.Cookie("collapse"); err == nil {
		cfg.Collapse = c.Value == "1"
	}
	if c, err := r.Cookie("timefmt"); err == nil && c.Value != "" {
		cfg.TimeFmt = c.Value
	}
	if c, err := r.Cookie("csvfields"); err == nil && c.Value != "" {
		cfg.CSVFields = c.Value
	}
	if c, err := r.Cookie("title_link"); err == nil && c.Value != "" {
		cfg.TitleLink = c.Value
	}
	// Per-topdir mount overrides.
	for _, d := range s.rootTopDirs() {
		name := "mount_" + url.QueryEscape(d)
		if c, err := r.Cookie(name); err == nil && c.Value != "" {
			cfg.Mounts[d] = c.Value
		}
	}

	// Admin hard cap: webui_maxperpage.
	if s.maxPerPage > 0 && (cfg.PerPage == 0 || cfg.PerPage > s.maxPerPage) {
		cfg.PerPage = s.maxPerPage
	}

	// Built-in ceilings on adversarial numeric settings (independent of the
	// optional admin cap), to bound paging math and per-request work.
	if cfg.PerPage > hardMaxPerPage {
		cfg.PerPage = hardMaxPerPage
	}
	if cfg.MaxResults > hardMaxResults {
		cfg.MaxResults = hardMaxResults
	}
	if cfg.Context > hardMaxContext {
		cfg.Context = hardMaxContext
	}
	if cfg.MaxChars > hardMaxChars {
		cfg.MaxChars = hardMaxChars
	}
	if cfg.DirDepth > hardMaxDirDepth {
		cfg.DirDepth = hardMaxDirDepth
	}
	return cfg
}

// setCookie writes a long-lived settings cookie.
func setCookie(w http.ResponseWriter, r *http.Request, name, value string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Expires:  time.Now().Add(10 * 365 * 24 * time.Hour),
		MaxAge:   10 * 365 * 24 * 3600,
		HttpOnly: true,                 // no client JS needs these; reduces theft via XSS
		SameSite: http.SameSiteLaxMode, // defense in depth against cross-site setting
		Secure:   r != nil && r.TLS != nil,
	})
}
