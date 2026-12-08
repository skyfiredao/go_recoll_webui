// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

// Package server wires recoll search, document rendering and preview
// highlighting into an HTTP interface. It reimplements the feature set of the
// Python recoll-webui (search, sort, dir/date filters, preview, download, CSV
// and JSON export, settings, OpenSearch) using the recollq subprocess.
package server

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go_recoll_webui/internal/browse"
	"go_recoll_webui/internal/draftnote"
	"go_recoll_webui/internal/joplin"
	"go_recoll_webui/internal/lexicon"
	"go_recoll_webui/internal/preview"
	"go_recoll_webui/internal/rclconf"
	"go_recoll_webui/internal/recoll"
	"go_recoll_webui/internal/render"
	"go_recoll_webui/internal/transfer"
	"go_recoll_webui/internal/wikilink"
)

// Config controls the server.
type Config struct {
	DataDir            string
	CatalogInterval    time.Duration
	DisableFileCatalog bool
	TransferIndex      func(context.Context, string) error
	// TopDir is the wiki root; only files under it may be browsed/previewed.
	TopDir string
	// Recoll is the search client.
	Recoll *recoll.Client
	// PerPage is the default result page size.
	PerPage int
	// ConfDir is the recoll config dir (for reading recoll.conf webui_* params).
	ConfDir string
	// Joplin, if non-nil, enables serving note bodies straight from a Joplin
	// SQLite database (search results with joplin:// URLs resolve to it).
	Joplin *joplin.DB
}

// sortOption is one selectable sort field (value + human label).
type sortOption struct {
	Value string
	Label string
}

// sortOptions mirrors webui.py SORTS.
var sortOptions = []sortOption{
	{"relevancyrating", "相关度"},
	{"mtime", "日期"},
	{"url", "路径"},
	{"filename", "文件名"},
	{"fbytes", "大小"},
	{"author", "作者"},
}

// Server is the HTTP handler set.
type Server struct {
	lexicon        *lexicon.Store
	lexiconError   string
	linkMu         sync.Mutex
	linkVersion    uint64
	linkMatcher    *wikilink.Matcher
	closeOnce      sync.Once
	closeErr       error
	draftnote      *draftnote.Manager
	draftnoteError string
	transfers      *transfer.Service
	cfg            Config
	topDir         string // cleaned absolute TopDir
	realTopDir     string // TopDir with symlinks resolved (for containment checks)
	tmpl           *template.Template
	perPage        int

	// recoll.conf-derived state (webui_* admin params).
	rc            *rclconf.Conf
	confMounts    map[string]string // topdir -> URL prefix from webui_mount_*
	commonPrefix  string            // common prefix of topdirs (for shortenpaths)
	maxPerPage    int               // webui_maxperpage (0 = no cap)
	noJSONCSV     bool              // webui_nojsoncsv
	noSettings    bool              // webui_nosettings
	noResultLinks bool              // noresultlinks
	logQuery      bool              // logquery
	defaultSort   string            // webui_defaultsort
	shortenPaths  bool              // shortenpaths (default on)
}

// New builds a Server. TopDir must exist.
func New(cfg Config) (*Server, error) {
	abs, err := filepath.Abs(cfg.TopDir)
	if err != nil {
		return nil, err
	}
	if cfg.PerPage <= 0 {
		cfg.PerPage = 25
	}
	rc := rclconf.Load(cfg.ConfDir)
	topDir := filepath.Clean(abs)
	realTop, err := filepath.EvalSymlinks(topDir)
	if err != nil {
		realTop = topDir // TopDir may not exist yet (e.g. pure Joplin mode)
	}
	s := &Server{
		cfg:           cfg,
		topDir:        topDir,
		realTopDir:    realTop,
		perPage:       cfg.PerPage,
		rc:            rc,
		confMounts:    map[string]string{},
		maxPerPage:    rc.Int("webui_maxperpage", 0),
		noJSONCSV:     rc.Bool("webui_nojsoncsv"),
		noSettings:    rc.Bool("webui_nosettings"),
		noResultLinks: rc.Bool("noresultlinks"),
		logQuery:      rc.Bool("logquery"),
		defaultSort:   rc.Str("webui_defaultsort", ""),
		shortenPaths:  rc.Int("shortenpaths", 1) != 0,
	}
	if cfg.DataDir != "" {
		dataRoot, pathErr := filepath.Abs(cfg.DataDir)
		err = pathErr
		if err == nil {
			if canonical, resolveErr := filepath.EvalSymlinks(dataRoot); resolveErr == nil {
				dataRoot = canonical
			}
			rel, relErr := filepath.Rel(s.realTopDir, dataRoot)
			if relErr != nil {
				err = relErr
			} else if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				err = errors.New("application data root must be outside the published document tree")
			}
		}
		if err == nil {
			if cfg.DisableFileCatalog {
				s.lexiconError = "未指定正式文档目录，未启用文件词典。请通过 -topdir 明确指定文档目录。"
			} else {
				s.lexicon, pathErr = lexicon.Open(dataRoot, topDir)
				if pathErr != nil {
					log.Printf("Dictionary initialization failed: %v", pathErr)
					s.lexiconError = "词典初始化失败，请检查数据目录权限及 wiki.db。正式文档仍可阅读。"
				}
			}
			s.draftnote, err = draftnote.New(dataRoot)
			if err == nil && !cfg.DisableFileCatalog {
				s.transfers, pathErr = transfer.Open(transfer.Config{DataDir: dataRoot, DocumentsDir: s.realTopDir, ConfDir: cfg.ConfDir, Backend: s.draftnote, Index: cfg.TransferIndex, Refresh: func(ctx context.Context) error {
					if s.lexicon == nil {
						return errors.New("文档目录不可用")
					}
					return s.lexicon.Refresh(ctx)
				}})
				if pathErr != nil {
					log.Printf("Document transfer initialization failed: %v", pathErr)
				}
			}
		}
		if err != nil {
			log.Printf("Draftnote initialization failed: %v", err)
			s.draftnoteError = "Draftnote 初始化失败，请检查数据目录与配置。正式文档仍可使用。"
			if s.lexicon == nil && s.lexiconError == "" {
				s.lexiconError = "应用数据根目录不能位于正式文档目录内，请检查数据目录配置。"
			}
		}
	}
	// webui_mount_<dir> server-configured rewrites.
	for _, d := range rc.TopDirs {
		if v := rc.Str("webui_mount_"+d, ""); v != "" {
			s.confMounts[d] = v
		}
	}
	s.commonPrefix = commonPathPrefix(rc.TopDirs)
	if len(rc.TopDirs) == 0 {
		// Fall back to the served TopDir for prefix shortening.
		s.commonPrefix = commonPathPrefix([]string{s.topDir})
	}
	s.tmpl = template.Must(template.New("").Option("missingkey=error").Funcs(template.FuncMap{
		"settingsEnabled":        func() bool { return !s.noSettings },
		"draftnoteConfigured":    func() bool { return s.draftnoteSettings().RepoURL != "" },
		"draftnoteAssetsEnabled": draftnoteAssetsEnabled,
		"formalTree":          s.tree,
		"add":                 func(a, b int) int { return a + b },
		"sub":                 func(a, b int) int { return a - b },
		"mul":                 func(a, b int) int { return a * b },
		"indent": func(depth int) template.HTML {
			var b strings.Builder
			for i := 0; i < depth; i++ {
				b.WriteString("&nbsp;&nbsp;&nbsp;&nbsp;")
			}
			return template.HTML(b.String()) //nolint:gosec // fixed non-breaking spaces
		},
		"dict": func(kv ...any) map[string]any {
			m := make(map[string]any, len(kv)/2)
			for i := 0; i+1 < len(kv); i += 2 {
				k, _ := kv[i].(string)
				m[k] = kv[i+1]
			}
			return m
		},
	}).Parse(templates + draftnoteTemplates + lexiconTemplates + navigationTemplates + transferTemplates))
	return s, nil
}

// Routes returns the configured mux.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/search", s.handleSearch)
	mux.HandleFunc("/browse", s.handleBrowse)
	mux.HandleFunc("/view", s.handleView)
	mux.HandleFunc("/preview", s.handlePreview)
	mux.HandleFunc("/download", s.handleDownload)
	mux.HandleFunc("/raw", s.handleRaw)
	mux.HandleFunc("/documents/navigation", s.handleDocumentNavigation)
	mux.HandleFunc("/documents/children", s.handleDocumentChildren)
	mux.HandleFunc("/csv", s.handleCSV)
	mux.HandleFunc("/json", s.handleJSON)
	mux.HandleFunc("/settings", s.handleSettings)
	mux.HandleFunc("/set", s.handleSet)
	mux.HandleFunc("/osd.xml", s.handleOSD)
	mux.HandleFunc("/dictionary", s.handleDictionary)
	mux.HandleFunc("/dictionary/save", s.handleDictionarySave)
	mux.HandleFunc("/dictionary/import", s.handleDictionaryImport)
	mux.HandleFunc("/dictionary/delete", s.handleDictionaryDelete)
	mux.HandleFunc("/dictionary/refresh", s.handleDictionaryRefresh)
	mux.HandleFunc("/links/targets", s.handleLinkTargets)
	mux.HandleFunc("/draftnote", s.handleDraftnote)
	mux.HandleFunc("/draftnote/config", s.handleDraftnoteConfig)
	mux.HandleFunc("/draftnote/sync", s.handleDraftnoteSync)
	mux.HandleFunc("/draftnote/note", s.handleDraftnoteNote)
	mux.HandleFunc("/draftnote/navigation", s.handleDraftnoteNavigation)
	mux.HandleFunc("/draftnote/edit", s.handleDraftnoteEdit)
	mux.HandleFunc("/draftnote/save", s.handleDraftnoteSave)
	mux.HandleFunc("/draftnote/tags", s.handleDraftnoteTags)
	mux.HandleFunc("/draftnote/delete", s.handleDraftnoteDelete)
	mux.Handle("/draftnote/assets/", http.StripPrefix("/draftnote/assets/", draftnoteAssets()))
	mux.Handle("/assets/", http.StripPrefix("/assets/", draftnoteAssets()))
	mux.HandleFunc("/transfer/options", s.handleTransferOptions)
	mux.HandleFunc("/transfer/prepare", s.handleTransferPrepare)
	mux.HandleFunc("/transfer/execute", s.handleTransferExecute)
	mux.HandleFunc("/draftnote/history", s.handleDraftnoteHistory)
	mux.HandleFunc("/draftnote/revision-diff", s.handleDraftnoteRevisionDiff)
	mux.HandleFunc("/draftnote/compare", s.handleDraftnoteCompare)
	if s.cfg.Joplin != nil {
		mux.HandleFunc("/jnote", s.handleJNote)
		mux.HandleFunc("/jpreview", s.handleJPreview)
		mux.HandleFunc("/jbrowse", s.handleJBrowse)
	}
	return mux
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	s.renderIndex(w, r)
}

func (s *Server) renderIndex(w http.ResponseWriter, r *http.Request) {
	s.renderIndexDir(w, r, "")
}

func (s *Server) renderIndexDir(w http.ResponseWriter, r *http.Request, activeDir string) {
	cfg := s.settingsFromRequest(r)
	var tree *browse.Node
	if r.Header.Get("X-Wiki-Fragment") != "1" {
		tree = s.treeFor(activeDir)
	}
	s.execTmpl(w, "index", map[string]any{
		"Dirs":       s.dirOptions(cfg.DirDepth),
		"Sorts":      sortOptions,
		"Tree":       tree,
		"NoSettings": s.noSettings,
		"Joplin":     s.cfg.Joplin != nil,
	})
}

// handleBrowse keeps old URLs usable without restoring directory listing pages.
func (s *Server) handleBrowse(w http.ResponseWriter, r *http.Request) {
	rel := strings.Trim(r.URL.Query().Get("d"), "/")
	_, ok := s.resolveDir(rel)
	if !ok {
		http.Error(w, "invalid directory", http.StatusBadRequest)
		return
	}
	s.renderIndexDir(w, r, rel)
}

// queryParams collects the search parameters from the request.
type queryParams struct {
	Q      string
	Dir    string
	After  string
	Before string
	Sort   string
	Desc   bool
	Page   int
}

func (s *Server) parseQuery(r *http.Request, cfg settings) queryParams {
	qv := r.URL.Query()
	page, _ := strconv.Atoi(qv.Get("page"))
	if page < 1 {
		page = 1
	}
	sortField := qv.Get("sort")
	if sortField == "" {
		sortField = cfg.Sort
	}
	desc := cfg.Desc
	if qv.Get("desc") != "" {
		desc = qv.Get("desc") == "1"
	}
	return queryParams{
		Q:      strings.TrimSpace(qv.Get("q")),
		Dir:    qv.Get("dir"),
		After:  qv.Get("after"),
		Before: qv.Get("before"),
		Sort:   sortField,
		Desc:   desc,
		Page:   page,
	}
}

func (p queryParams) toOptions(cfg settings, first, count int) recoll.Options {
	return recoll.Options{
		First:    first,
		Count:    count,
		Sort:     p.Sort,
		Desc:     p.Desc,
		Dir:      p.Dir,
		After:    p.After,
		Before:   p.Before,
		NoStem:   cfg.NoStem,
		Collapse: cfg.Collapse,
	}
}

type searchView struct {
	Tree       *browse.Node
	Query      string
	Dir        string
	After      string
	Before     string
	Sort       string
	Desc       bool
	Total      int
	Page       int
	Pages      int
	PerPage    int
	First      int
	Results    []resultView
	HasPrev    bool
	HasNext    bool
	Dirs       []dirOption
	Sorts      []sortOption
	Elapsed    string
	NoJSONCSV  bool   // hide JSON/CSV links
	NoSettings bool   // hide settings link
	ShowLinks  bool   // show per-result Open/Download/Preview links
	QueryStr   string // raw query string for links
}

type resultView struct {
	Number      int // 1-based absolute result number
	Title       string
	Summary     string
	RelPath     string
	Size        int64
	Index       int
	Collapse    int    // duplicates collapsed into this result
	DirRel      string // parent directory rel path (for the folder link)
	DirLabel    string // shortened parent directory label
	OpenURL     string // mount-rewritten URL for the "Open" link
	TitleHref   string // href for clicking the title (per title_link setting)
	TitleNewTab bool
	Ipath       string // embedded-doc path, if any
	JNoteID     string // Joplin note id (non-empty => joplin-mode result)
	Unavailable bool   // joplin note whose DB is not mounted (no working link)
}

// resultLinks toggles the Open/Download/Preview link row.
func (s *Server) showResultLinks() bool { return !s.noResultLinks }

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	cfg := s.settingsFromRequest(r)
	p := s.parseQuery(r, cfg)
	if p.Q == "" {
		s.renderIndex(w, r)
		return
	}
	perPage := cfg.PerPage
	if perPage <= 0 {
		perPage = 25
	}
	// Bound the page offset so a huge ?page= cannot overflow the multiplication
	// into a negative offset or pass an absurd first-index to recollq.
	maxPage := hardMaxPageOffset/perPage + 1
	if p.Page > maxPage {
		p.Page = maxPage
	}
	first := (p.Page - 1) * perPage

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	if s.logQuery {
		log.Printf("query: %q dir=%q sort=%q after=%q before=%q",
			p.Q, p.Dir, p.Sort, p.After, p.Before)
	}

	start := time.Now()
	resp, err := s.cfg.Recoll.Search(ctx, p.Q, p.toOptions(cfg, first, perPage))
	if err != nil {
		s.clientError(w, r, "search failed", http.StatusBadGateway, err)
		return
	}
	elapsed := time.Since(start)

	total := resp.Total
	if cfg.MaxResults > 0 && total > cfg.MaxResults {
		total = cfg.MaxResults
	}
	pages := (total + perPage - 1) / perPage
	var tree *browse.Node
	if r.Header.Get("X-Wiki-Fragment") != "1" {
		tree = s.tree()
	}
	view := searchView{
		Tree:       tree,
		Query:      p.Q,
		Dir:        p.Dir,
		After:      p.After,
		Before:     p.Before,
		Sort:       p.Sort,
		Desc:       p.Desc,
		Total:      total,
		Page:       p.Page,
		Pages:      pages,
		PerPage:    perPage,
		First:      first,
		HasPrev:    p.Page > 1,
		HasNext:    first+perPage < total,
		Dirs:       s.dirOptions(cfg.DirDepth),
		Sorts:      sortOptions,
		Elapsed:    elapsed.Round(time.Millisecond).String(),
		NoJSONCSV:  s.noJSONCSV,
		NoSettings: s.noSettings,
		ShowLinks:  s.showResultLinks(),
		QueryStr:   r.URL.RawQuery,
	}
	for i, res := range resp.Results {
		// Honor the MaxResults cap: never render a result whose absolute index
		// reaches the cap, even if recoll returned a full page slice past it.
		if cfg.MaxResults > 0 && first+i >= cfg.MaxResults {
			break
		}
		// Joplin note result (joplin:// URL). If a Joplin DB is mounted, serve
		// from SQLite; otherwise the note body is not reachable — render a clear
		// placeholder row rather than silently dropping it (which would make the
		// visible result count disagree with the reported total).
		if noteID := joplinNoteID(res.URL); noteID != "" {
			rv := resultView{
				Number:   first + i + 1,
				Title:    displayTitle(res),
				Index:    first + i,
				Collapse: res.Collapse,
			}
			if s.cfg.Joplin != nil {
				if note, err := s.cfg.Joplin.Note(noteID); err == nil {
					if doc, err := render.RenderMarkdownString(note.Body, note.Title); err == nil {
						rv.Summary = doc.Summary()
					}
				}
				titleHref := "/jnote?id=" + url.QueryEscape(noteID)
				if cfg.TitleLink == "preview" {
					titleHref = "/jpreview?id=" + url.QueryEscape(noteID) + "&q=" + url.QueryEscape(p.Q) + "#hit-0"
				}
				rv.JNoteID = noteID
				rv.TitleHref = titleHref
				rv.TitleNewTab = cfg.TitleLink == "preview"
				rv.OpenURL = titleHref
			} else {
				// No Joplin DB mounted: show the note title but no working link.
				rv.JNoteID = noteID
				rv.TitleHref = ""
				rv.Unavailable = true
			}
			view.Results = append(view.Results, rv)
			continue
		}

		rel := s.relPath(res.Path())
		if rel == "" {
			continue
		}
		// Parent directory link + shortened label.
		dirRel := ""
		if idx := strings.LastIndex(rel, "/"); idx >= 0 {
			dirRel = rel[:idx]
		}
		localPath := strings.TrimPrefix(res.URL, "file://")
		dirLabel := s.shortPath(filepathDir(localPath))
		openURL := rewriteURL(res.URL, cfg.Mounts)
		parsedURL, parseErr := url.Parse(openURL)
		if parseErr != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
			openURL = ""
		}
		titleHref := "/view?p=" + url.QueryEscape(rel)
		switch cfg.TitleLink {
		case "preview":
			titleHref = "/preview?p=" + url.QueryEscape(rel) + "&q=" + url.QueryEscape(p.Q) + "#hit-0"
		case "download":
			titleHref = "/download?p=" + url.QueryEscape(rel)
		case "open":
			if openURL != "" {
				titleHref = openURL
			}
		}
		summary := ""
		ext := strings.ToLower(filepath.Ext(rel))
		if res.Ipath == "" && (strings.HasPrefix(res.Mtype, "text/") || ext == ".md" || ext == ".markdown" || ext == ".html" || ext == ".htm") {
			if full, ok := s.resolve(rel); ok {
				if sum, err := render.SummarizeFile(full); err == nil {
					summary = sum
				}
			}
		}
		view.Results = append(view.Results, resultView{
			Number:      first + i + 1,
			Title:       displayTitle(res),
			Summary:     summary,
			RelPath:     rel,
			Size:        res.Size,
			Index:       first + i,
			Collapse:    res.Collapse,
			DirRel:      dirRel,
			DirLabel:    dirLabel,
			OpenURL:     openURL,
			TitleHref:   titleHref,
			TitleNewTab: cfg.TitleLink == "preview" || (cfg.TitleLink == "open" && openURL != ""),
			Ipath:       res.Ipath,
		})
	}
	s.execTmpl(w, "results", view)
}

// handleView renders a wiki page (from search result or direct browse).
func (s *Server) handleView(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("p")
	full, ok := s.resolve(rel)
	if !ok {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	doc, err := render.RenderFile(full)
	if err != nil {
		s.clientError(w, r, "render failed", http.StatusInternalServerError, err)
		return
	}
	docRel := s.relPath(full)
	doc.HTML = render.RewriteLocalImages(doc.HTML, docRel)
	doc.HTML, err = s.linkHTML(doc.HTML, docRel, false)
	if err != nil {
		s.clientError(w, r, "link rendering failed", http.StatusInternalServerError, err)
		return
	}
	// Parent directory for the "back to folder" link.
	parent := ""
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		parent = rel[:i]
	}
	var tree *browse.Node
	if r.Header.Get("X-Wiki-Fragment") != "1" {
		tree = s.treeFor(parent)
	}
	s.execTmpl(w, "view", map[string]any{
		"DocumentPath": s.relPath(full),
		"CanDelete":    s.transfers != nil && !s.noSettings,
		"CanTransfer":  s.transfers != nil && !s.noSettings && (strings.EqualFold(filepath.Ext(full), ".html") || strings.EqualFold(filepath.Ext(full), ".htm") || strings.EqualFold(filepath.Ext(full), ".md") || strings.EqualFold(filepath.Ext(full), ".markdown")),
		"Title":        doc.Title,
		"Body":         template.HTML(doc.HTML), //nolint:gosec // rendered from trusted local wiki files
		"TOC":          doc.TOC,
		"FontSize":     s.settingsFromRequest(r).FontSize,
		"Tree":         tree,
		"Parent":       parent,
		"Breadcrumbs":  browse.Breadcrumbs(parent),
	})
}

// handlePreview highlights text nodes in the rendered document.
func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("p")
	q := r.URL.Query().Get("q")
	full, ok := s.resolve(rel)
	if !ok {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	doc, err := render.RenderFile(full)
	if err != nil {
		s.clientError(w, r, "read failed", http.StatusInternalServerError, err)
		return
	}
	docRel := s.relPath(full)
	doc.HTML = render.RewriteLocalImages(doc.HTML, docRel)
	linked, err := s.linkHTML(doc.HTML, docRel, true)
	if err != nil {
		s.clientError(w, r, "link rendering failed", http.StatusInternalServerError, err)
		return
	}
	res, err := preview.HighlightHTML(linked, queryTerms(q))
	if err != nil {
		s.clientError(w, r, "highlight failed", http.StatusInternalServerError, err)
		return
	}
	s.execTmpl(w, "preview", map[string]any{
		"Title":    doc.Title,
		"Query":    q,
		"RelPath":  rel,
		"HitCount": res.HitCount,
		"Body":     template.HTML(res.HTML), //nolint:gosec // document HTML with escaped text-node highlights
		"TOC":      doc.TOC,
		"FontSize": s.settingsFromRequest(r).FontSize,
		"Tree":     s.tree(),
		"JNoteID":  "",
	})
}

// joplinNoteID extracts the note id from a joplin://x-callback-url/openNote?id=<ID>
// URL. Returns "" if the URL is not a Joplin note URL.
func joplinNoteID(u string) string {
	const marker = "openNote?id="
	if i := strings.Index(u, marker); i >= 0 {
		return u[i+len(marker):]
	}
	return ""
}

// handleJNote renders a single Joplin note (Markdown body from SQLite).
func (s *Server) handleJNote(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "missing note id", http.StatusBadRequest)
		return
	}
	note, err := s.cfg.Joplin.Note(id)
	if err != nil {
		http.Error(w, "note not found", http.StatusNotFound)
		return
	}
	doc, err := render.RenderMarkdownString(note.Body, note.Title)
	if err != nil {
		s.clientError(w, r, "render failed", http.StatusInternalServerError, err)
		return
	}
	folders, _ := s.cfg.Joplin.Folders()
	fpath := s.cfg.Joplin.FolderPath(folders, note.ParentID)
	var crumbs []map[string]string
	for _, f := range fpath {
		crumbs = append(crumbs, map[string]string{"Name": f.Title, "ID": f.ID})
	}
	s.execTmpl(w, "jnote", map[string]any{
		"Title":    doc.Title,
		"Body":     template.HTML(doc.HTML), //nolint:gosec // rendered from trusted note body
		"TOC":      doc.TOC,
		"FontSize": s.settingsFromRequest(r).FontSize,
		"Author": note.Author,
		"Crumbs": crumbs,
		"Tree":   s.joplinTree(),
	})
}

// handleJPreview renders a Joplin note's raw Markdown with query highlighting.
func (s *Server) handleJPreview(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	q := r.URL.Query().Get("q")
	if id == "" {
		http.Error(w, "missing note id", http.StatusBadRequest)
		return
	}
	note, err := s.cfg.Joplin.Note(id)
	if err != nil {
		http.Error(w, "note not found", http.StatusNotFound)
		return
	}
	doc, err := render.RenderMarkdownString(note.Body, note.Title)
	if err != nil {
		s.clientError(w, r, "render failed", http.StatusInternalServerError, err)
		return
	}
	res, err := preview.HighlightHTML(doc.HTML, queryTerms(q))
	if err != nil {
		s.clientError(w, r, "highlight failed", http.StatusInternalServerError, err)
		return
	}
	s.execTmpl(w, "preview", map[string]any{
		"Title":    note.Title,
		"Query":    q,
		"RelPath":  "",
		"HitCount": res.HitCount,
		"Body":     template.HTML(res.HTML), //nolint:gosec // document HTML with escaped text-node highlights
		"JNoteID":  id,
		"TOC":      doc.TOC,
		"FontSize": s.settingsFromRequest(r).FontSize,
		"Tree":     s.joplinTree(),
	})
}

// handleJBrowse lists notebooks/notes under a Joplin notebook (folder).
func (s *Server) handleJBrowse(w http.ResponseWriter, r *http.Request) {
	fid := r.URL.Query().Get("f")
	folders, _ := s.cfg.Joplin.Folders()
	notes, err := s.cfg.Joplin.NotesMeta()
	if err != nil {
		s.clientError(w, r, "read notes failed", http.StatusInternalServerError, err)
		return
	}
	type child struct {
		Name       string
		ID         string
		IsNotebook bool
	}
	var rows []child
	for _, f := range folders {
		if f.ParentID == fid {
			rows = append(rows, child{Name: f.Title, ID: f.ID, IsNotebook: true})
		}
	}
	for _, n := range notes {
		if n.ParentID == fid {
			rows = append(rows, child{Name: n.Title, ID: n.ID, IsNotebook: false})
		}
	}
	title := "笔记本"
	var crumbs []map[string]string
	if fid != "" {
		fpath := s.cfg.Joplin.FolderPath(folders, fid)
		for _, f := range fpath {
			crumbs = append(crumbs, map[string]string{"Name": f.Title, "ID": f.ID})
		}
		if len(fpath) > 0 {
			title = fpath[len(fpath)-1].Title
		}
	}
	s.execTmpl(w, "jbrowse", map[string]any{
		"Title":  title,
		"Rows":   rows,
		"Crumbs": crumbs,
		"Tree":   s.joplinTree(),
	})
}

// jnode is a node in the Joplin notebook tree (sidebar).
type jnode struct {
	Name     string
	ID       string
	IsNote   bool
	Children []*jnode
}

// joplinTree builds the notebook/note tree for the sidebar (default collapsed).
func (s *Server) joplinTree() *jnode {
	folders, _ := s.cfg.Joplin.Folders()
	notes, err := s.cfg.Joplin.NotesMeta()
	if err != nil {
		return nil
	}
	nodes := map[string]*jnode{}
	root := &jnode{}
	for _, f := range folders {
		nodes[f.ID] = &jnode{Name: f.Title, ID: f.ID}
	}
	for _, f := range folders {
		n := nodes[f.ID]
		if p, ok := nodes[f.ParentID]; ok {
			p.Children = append(p.Children, n)
		} else {
			root.Children = append(root.Children, n)
		}
	}
	for _, note := range notes {
		nn := &jnode{Name: note.Title, ID: note.ID, IsNote: true}
		if p, ok := nodes[note.ParentID]; ok {
			p.Children = append(p.Children, nn)
		} else {
			root.Children = append(root.Children, nn)
		}
	}
	return root
}

// handleDownload serves the raw original file with an attachment disposition.
func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("p")
	full, ok := s.resolve(rel)
	if !ok {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	f, err := os.Open(full)
	if err != nil {
		s.clientError(w, r, "open failed", http.StatusInternalServerError, err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		s.clientError(w, r, "stat failed", http.StatusInternalServerError, err)
		return
	}
	name := filepath.Base(full)
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+urlPathEscape(name))
	http.ServeContent(w, r, name, info.ModTime(), f)
}

func (s *Server) handleRaw(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rel := r.URL.Query().Get("p")
	full, ok := s.resolve(rel)
	if !ok {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	f, err := os.Open(full)
	if err != nil {
		s.clientError(w, r, "open failed", http.StatusInternalServerError, err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		s.clientError(w, r, "stat failed", http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	http.ServeContent(w, r, filepath.Base(full), info.ModTime(), f)
}

// runExport executes a query with no paging (all results) for CSV/JSON export.
func (s *Server) runExport(r *http.Request) (queryParams, []recoll.Result, settings, error) {
	cfg := s.settingsFromRequest(r)
	p := s.parseQuery(r, cfg)
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	// Bound the export size: honor the MaxResults setting, but always apply a
	// built-in ceiling so a query matching the whole index cannot stream the
	// entire corpus into memory and over the wire.
	limit := hardMaxResults
	if cfg.MaxResults > 0 && cfg.MaxResults < limit {
		limit = cfg.MaxResults
	}
	resp, err := s.cfg.Recoll.Search(ctx, p.Q, p.toOptions(cfg, 0, limit))
	if err != nil {
		return p, nil, cfg, err
	}
	return p, resp.Results, cfg, nil
}

// queryObject builds the JSON "query" object, mirroring the shape returned by
// the Python recoll-webui /json endpoint (query/before/after/dir/sort/
// ascending/page/highlight/snippets).
func queryObject(p queryParams) map[string]any {
	ascending := 0
	if !p.Desc {
		ascending = 1
	}
	dir := p.Dir
	if dir == "" {
		dir = "<all>"
	}
	return map[string]any{
		"query":     p.Q,
		"before":    p.Before,
		"after":     p.After,
		"dir":       dir,
		"sort":      p.Sort,
		"ascending": ascending,
		"page":      0,
		"highlight": 1,
		"snippets":  1,
	}
}

// resultMap builds one JSON result object using the same field keys as the
// Python recoll-webui (a subset applicable to a local md/html wiki). Field
// names match the webui FIELDS list so existing API consumers keep working.
func (s *Server) resultMap(res recoll.Result, cfg settings) map[string]any {
	label := res.Title
	if label == "" {
		label = res.Filename
	}
	return map[string]any{
		"abstract":        res.Abstract,
		"author":          res.Author,
		"fbytes":          strconv.FormatInt(res.Size, 10),
		"filename":        res.Filename,
		"mtime":           strconv.FormatInt(res.Mtime, 10),
		"mtype":           res.Mtype,
		"relevancyrating": "",
		"size":            strconv.FormatInt(res.Size, 10),
		"title":           res.Title,
		"url":             res.URL,
		"label":           label,
		"snippet":         res.Abstract,
		"time":            formatTime(res.Mtime, cfg.TimeFmt),
		"relpath":         s.relPath(res.Path()),
	}
}

func (s *Server) handleCSV(w http.ResponseWriter, r *http.Request) {
	if s.noJSONCSV {
		http.Error(w, "CSV/JSON export disabled by administrator", http.StatusForbidden)
		return
	}
	p, results, cfg, err := s.runExport(r)
	if err != nil {
		s.clientError(w, r, "search failed", http.StatusBadGateway, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition",
		"attachment; filename=recoll-"+exportSlug(p.Q)+".csv")
	fields := strings.Fields(cfg.CSVFields)
	cw := csv.NewWriter(w)
	_ = cw.Write(fields)
	for _, res := range results {
		row := make([]string, len(fields))
		for i, f := range fields {
			row[i] = csvSafe(fieldValue(res, f, cfg.TimeFmt))
		}
		_ = cw.Write(row)
	}
	cw.Flush()
}

func (s *Server) handleJSON(w http.ResponseWriter, r *http.Request) {
	if s.noJSONCSV {
		http.Error(w, "CSV/JSON export disabled by administrator", http.StatusForbidden)
		return
	}
	p, results, cfg, err := s.runExport(r)
	if err != nil {
		s.clientError(w, r, "search failed", http.StatusBadGateway, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition",
		"attachment; filename=recoll-"+exportSlug(p.Q)+".json")
	out := make([]map[string]any, 0, len(results))
	for _, res := range results {
		out = append(out, s.resultMap(res, cfg))
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	// Same top-level shape as recoll-webui: {"query": {...}, "results": [...]}.
	_ = enc.Encode(map[string]any{
		"query":   queryObject(p),
		"results": out,
	})
}

// exportSlug mirrors webui.py normalise_filename: keep [A-Za-z0-9_-], replace
// every other byte with "_", so the download filename is filesystem-safe.
func exportSlug(q string) string {
	var b strings.Builder
	for _, c := range []byte(q) {
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_':
			b.WriteByte(c)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "query"
	}
	return b.String()
}

// mountRow is one editable mount mapping in the settings page.
type mountRow struct {
	Dir      string
	Value    string
	CookieID string // url-escaped dir, the cookie/form field suffix
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if s.noSettings {
		http.Error(w, "settings disabled by administrator", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.execTmpl(w, "settings", s.settingsData(r))
}

func (s *Server) settingsData(r *http.Request) map[string]any {
	cfg := s.settingsFromRequest(r)
	var mounts []mountRow
	for _, d := range s.rootTopDirs() {
		mounts = append(mounts, mountRow{
			Dir:      d,
			Value:    cfg.Mounts[d],
			CookieID: url.QueryEscape(d),
		})
	}
	return map[string]any{
		"Cfg":              cfg,
		"Sorts":            sortOptions,
		"Mounts":           mounts,
		"Fields":           strings.Join(recoll.FieldNames(), " "),
		"Draftnote":        s.draftnoteSettings(),
		"DraftnoteEnabled": s.draftnote != nil,
		"DraftnoteNotice":  "",
		"DraftnoteError":   s.draftnoteError,
	}
}

// handleSet persists settings cookies then redirects home.
func (s *Server) handleSet(w http.ResponseWriter, r *http.Request) {
	if s.noSettings {
		http.Error(w, "settings disabled by administrator", http.StatusForbidden)
		return
	}
	// Require POST so a cross-site GET (e.g. <img src=".../set?...">) cannot
	// silently change a victim's settings (CSRF). The settings form POSTs.
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	qv := r.Form
	set := func(name string) {
		if qv.Has(name) {
			setCookie(w, r, name, qv.Get(name))
		}
	}
	set("perpage")
	set("maxresults")
	set("dirdepth")
	set("fontsize")
	set("sort")
	set("timefmt")
	set("csvfields")
	set("title_link")
	// checkboxes: present => "1", absent => "0"
	for _, b := range []string{"desc", "nostem", "collapse"} {
		if qv.Get(b) == "1" {
			setCookie(w, r, b, "1")
		} else {
			setCookie(w, r, b, "0")
		}
	}
	// Per-topdir mount rewrites: form fields named mount_<urlescaped-dir>.
	for _, d := range s.rootTopDirs() {
		name := "mount_" + url.QueryEscape(d)
		if qv.Has(name) {
			setCookie(w, r, name, qv.Get(name))
		}
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleOSD(w http.ResponseWriter, r *http.Request) {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	base := scheme + "://" + r.Host
	w.Header().Set("Content-Type", "application/opensearchdescription+xml")
	s.execTmpl(w, "osd", map[string]any{"Base": base})
}

// resolve maps a client-supplied relative path to an absolute path, rejecting
// any path that escapes TopDir (including via symlinks).
func (s *Server) resolve(rel string) (string, bool) {
	if rel == "" {
		return "", false
	}
	clean := filepath.Clean("/" + rel) // force absolute, collapse ..
	full := filepath.Join(s.topDir, clean)
	if !s.contained(full) {
		return "", false
	}
	if info, err := os.Stat(full); err != nil || info.IsDir() {
		return "", false
	}
	return full, true
}

// resolveDir maps a client-supplied relative directory to an absolute path,
// rejecting anything that escapes TopDir. rel "" resolves to TopDir itself.
func (s *Server) resolveDir(rel string) (string, bool) {
	// Reject explicit parent references outright (defense in depth; Clean would
	// contain them anyway, but we prefer to fail loudly).
	if rel != "" && (rel == ".." || strings.HasPrefix(rel, "../") ||
		strings.Contains(rel, "/../") || strings.HasSuffix(rel, "/..")) {
		return "", false
	}
	clean := filepath.Clean("/" + rel)
	full := filepath.Join(s.topDir, clean)
	if !s.contained(full) {
		return "", false
	}
	if info, err := os.Stat(full); err != nil || !info.IsDir() {
		return "", false
	}
	return full, true
}

// contained reports whether full stays inside TopDir both lexically and after
// resolving symlinks. The symlink check closes an escape where a served file or
// directory inside TopDir is actually a symlink to a target outside TopDir.
func (s *Server) contained(full string) bool {
	// Lexical containment first (cheap, also handles not-yet-existing paths).
	if full != s.topDir && !strings.HasPrefix(full, s.topDir+string(filepath.Separator)) {
		return false
	}
	// Symlink-resolved containment. If the path cannot be resolved (e.g. does not
	// exist), fall back to the lexical result already established above.
	realFull, err := filepath.EvalSymlinks(full)
	if err != nil {
		return true
	}
	realTop := s.realTopDir
	if realTop == "" {
		realTop = s.topDir
	}
	return realFull == realTop || strings.HasPrefix(realFull, realTop+string(filepath.Separator))
}

// tree returns the wiki directory tree (nil on error). It is read fresh each
// request so it always reflects the current file system.
func (s *Server) tree() *browse.Node {
	return s.treeFor("")
}

func (s *Server) treeFor(activeDir string) *browse.Node {
	n, err := browse.ShallowTree(s.topDir, activeDir)
	if err != nil {
		return nil
	}
	return n
}

func (s *Server) relPath(full string) string {
	if full == "" {
		return ""
	}
	rel, err := filepath.Rel(s.topDir, full)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	return rel
}

// topDirs lists the immediate subdirectories of TopDir, for the dir filter.
// dirOption is one entry in the folder-filter dropdown, with an indentation
// depth for nested display (webui.py search.tpl folder dropdown).
type dirOption struct {
	Value string // relative path used as the dir: filter
	Label string // base name
	Depth int    // nesting depth (for indentation)
}

// dirOptions lists subdirectories down to maxDepth levels for the folder
// dropdown. Depth 0 disables nesting (top level only).
func (s *Server) dirOptions(maxDepth int) []dirOption {
	if maxDepth < 1 {
		maxDepth = 1
	}
	var opts []dirOption
	_ = filepath.WalkDir(s.topDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || p == s.topDir {
			if err != nil && d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(s.topDir, p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		depth := strings.Count(rel, "/") + 1
		if depth > maxDepth {
			return fs.SkipDir
		}
		base := d.Name()
		if strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") {
			return fs.SkipDir
		}
		opts = append(opts, dirOption{Value: rel, Label: base, Depth: depth - 1})
		if depth == maxDepth {
			return fs.SkipDir
		}
		return nil
	})
	sort.Slice(opts, func(i, j int) bool { return opts[i].Value < opts[j].Value })
	return opts
}

// filepathDir returns the directory portion of a slash path (like path.Dir
// but tolerant of trailing content); used for result folder labels.
func filepathDir(p string) string {
	if i := strings.LastIndex(p, "/"); i > 0 {
		return p[:i]
	}
	return p
}

// clientError sends a generic message to the client while logging the detailed
// cause server-side. This prevents leaking internals (recoll/Xapian versions,
// config directory, absolute filesystem paths) in HTTP error responses.
func (s *Server) clientError(w http.ResponseWriter, r *http.Request, publicMsg string, status int, cause error) {
	log.Printf("%s %q: %s: %v", r.Method, r.URL.Path, publicMsg, cause)
	http.Error(w, publicMsg, status)
}

func (s *Server) execTmpl(w http.ResponseWriter, name string, data any) {
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	if err := s.tmpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// baseSettings returns defaults with recoll.conf webui_* overrides applied
// (webui_defaultsort, server-configured mounts), before cookie overlay.
func (s *Server) baseSettings() settings {
	cfg := defaultSettings(s.perPage)
	if s.defaultSort != "" {
		// Accept either the field value or the label.
		for _, so := range sortOptions {
			if so.Value == s.defaultSort || so.Label == s.defaultSort {
				cfg.Sort = so.Value
				break
			}
		}
	}
	// Seed server-configured mounts; cookie values may override per topdir.
	for k, v := range s.confMounts {
		cfg.Mounts[k] = v
	}
	return cfg
}

// rootTopDirs returns the recoll topdirs if known, else the served TopDir.
// Used for the mount-configuration UI keys.
func (s *Server) rootTopDirs() []string {
	if len(s.rc.TopDirs) > 0 {
		return s.rc.TopDirs
	}
	return []string{s.topDir}
}

// rewriteURL applies mount rewrites to a file:// URL, turning the local path
// into a browsable URL (webui.py result.tpl mounts behavior). If no mount
// matches, the original file:// URL is returned.
func rewriteURL(fileURL string, mounts map[string]string) string {
	path := strings.TrimPrefix(fileURL, "file://")
	for dir, prefix := range mounts {
		if strings.HasPrefix(path, dir) {
			return prefix + path[len(dir):]
		}
	}
	return fileURL
}

// shortPath shortens a filesystem path for display by removing the common
// topdir prefix (webui.py shortenpaths/commonprefix behavior).
func (s *Server) shortPath(path string) string {
	if s.shortenPaths && s.commonPrefix != "" && strings.HasPrefix(path, s.commonPrefix) {
		return path[len(s.commonPrefix):]
	}
	return path
}

// commonPathPrefix computes the longest common directory prefix of paths,
// terminated by a slash (mirrors webui.py commonpathprefix).
func commonPathPrefix(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	split := func(p string) []string {
		var out []string
		for _, seg := range strings.Split(p, "/") {
			if seg != "" {
				out = append(out, seg)
			}
		}
		return out
	}
	common := split(paths[0])
	for _, p := range paths[1:] {
		np := split(p)
		var nc []string
		for i := range np {
			if i >= len(common) || np[i] != common[i] {
				break
			}
			nc = append(nc, np[i])
		}
		if len(nc) == 0 {
			return ""
		}
		common = nc
	}
	if len(common) == 0 {
		return ""
	}
	return "/" + strings.Join(common, "/") + "/"
}

func displayTitle(r recoll.Result) string {
	if r.Title != "" {
		return r.Title
	}
	if r.Filename != "" {
		return r.Filename
	}
	return r.URL
}

func formatTime(unix int64, layout string) string {
	if unix <= 0 {
		return ""
	}
	if layout == "" {
		layout = "2006-01-02 15:04"
	}
	return time.Unix(unix, 0).Format(layout)
}

// fieldValue returns a CSV cell for one recoll field name.
// csvSafe neutralizes spreadsheet formula injection: a cell beginning with a
// formula trigger (= + - @, or a leading tab/CR) is prefixed with a single
// quote so Excel/LibreOffice/Sheets treat it as text, not a formula.
func csvSafe(v string) string {
	if v == "" {
		return v
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + v
	}
	return v
}

func fieldValue(r recoll.Result, field, timeFmt string) string {
	switch field {
	case "filename":
		return r.Filename
	case "title":
		return r.Title
	case "author":
		return r.Author
	case "size", "fbytes":
		return strconv.FormatInt(r.Size, 10)
	case "time":
		return formatTime(r.Mtime, timeFmt)
	case "mtime":
		return strconv.FormatInt(r.Mtime, 10)
	case "mtype":
		return r.Mtype
	case "url":
		return r.URL
	case "abstract":
		return r.Abstract
	default:
		return ""
	}
}

// urlPathEscape escapes a filename for a Content-Disposition filename* value.
func urlPathEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			const hex = "0123456789ABCDEF"
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&0x0f])
		}
	}
	return b.String()
}

var wordSplit = regexp.MustCompile(`[\s"']+`)

// queryTerms extracts highlightable terms from a recoll query string. It drops
// field-qualified clauses (e.g. dir:...), boolean operators, and excluded terms
// (a leading '-'), keeping the bare words the user actually wants to find.
func queryTerms(q string) []string {
	var out []string
	for _, tok := range wordSplit.Split(q, -1) {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		if strings.ContainsRune(tok, ':') { // field:value clause
			continue
		}
		if strings.HasPrefix(tok, "-") { // excluded term: do not highlight it
			continue
		}
		switch strings.ToUpper(tok) {
		case "AND", "OR", "NOT":
			continue
		}
		out = append(out, tok)
	}
	return out
}
