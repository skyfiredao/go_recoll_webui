package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go_recoll_webui/internal/lexicon"
	"go_recoll_webui/internal/wikilink"
)

func (s *Server) startCatalogRefresh() {
	ctx, cancel := context.WithCancel(context.Background())
	s.lexiconCancel, s.lexiconDone = cancel, make(chan struct{})
	interval := s.cfg.CatalogInterval
	if interval <= 0 {
		interval = time.Minute
	}
	go func() {
		defer close(s.lexiconDone)
		timer := time.NewTimer(interval)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				scanCtx, stop := context.WithTimeout(ctx, time.Minute)
				err := s.lexicon.Refresh(scanCtx)
				stop()
				if err != nil && ctx.Err() == nil {
					log.Printf("Dictionary catalog refresh failed: %v", err)
				}
				timer.Reset(interval)
			}
		}
	}()
}

func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		if s.lexiconCancel != nil {
			s.lexiconCancel()
			<-s.lexiconDone
		}
		if s.transfers != nil {
			s.closeErr = s.transfers.Close()
		}
		if s.lexicon != nil {
			s.closeErr = errors.Join(s.closeErr, s.lexicon.Close())
		}
	})
	return s.closeErr
}

func (s *Server) lexiconStats() lexicon.Stats {
	if s.lexicon == nil {
		return lexicon.Stats{}
	}
	return s.lexicon.Stats()
}

func (s *Server) linkHTML(fragment, source string, newTab bool) (string, error) {
	if s.lexicon == nil {
		return fragment, nil
	}
	snapshot := s.lexicon.Snapshot()
	s.linkMu.Lock()
	if s.linkMatcher == nil || snapshot.Version > s.linkVersion {
		s.linkMatcher = wikilink.New(snapshot.Rules)
		s.linkVersion = snapshot.Version
	}
	matcher := s.linkMatcher
	s.linkMu.Unlock()
	return matcher.Link(fragment, source, newTab)
}

func (s *Server) dictionaryRequest(w http.ResponseWriter, r *http.Request, method string) bool {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != method {
		w.Header().Set("Allow", method)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	if s.noSettings {
		http.Error(w, "dictionary management disabled by administrator", http.StatusForbidden)
		return false
	}
	if method == http.MethodPost {
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "cross-site request rejected", http.StatusForbidden)
			return false
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !strings.EqualFold(u.Host, r.Host) || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
				http.Error(w, "cross-origin request rejected", http.StatusForbidden)
				return false
			}
		}
		if s.lexicon == nil {
			http.Error(w, "dictionary unavailable; check -data-dir and wiki.db", http.StatusServiceUnavailable)
			return false
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid dictionary form", http.StatusBadRequest)
			return false
		}
	}
	return true
}

type documentChoice struct {
	Path, Title       string
	Present, Selected bool
}

func (s *Server) dictionaryPage(w http.ResponseWriter, r *http.Request, status int, message string, draft *lexicon.Term) {
	s.dictionaryPageWithImport(w, r, status, message, draft, nil)
}

type dictionaryImportView struct {
	Text   string
	Result lexicon.ImportResult
	Done   bool
}

func (s *Server) dictionaryPageWithImport(w http.ResponseWriter, r *http.Request, status int, message string, draft *lexicon.Term, bulk *dictionaryImportView) {
	edit := lexicon.Term{Enabled: true, Mode: "auto"}
	var terms []lexicon.Term
	var documents []lexicon.Document
	if s.lexicon != nil {
		var err error
		terms, err = s.lexicon.List(r.Context())
		if err == nil {
			documents, err = s.lexicon.Documents(r.Context(), "")
		}
		if err != nil {
			s.clientError(w, r, "dictionary unavailable", http.StatusServiceUnavailable, err)
			return
		}
		if draft != nil {
			edit = *draft
		} else if raw := r.URL.Query().Get("id"); raw != "" {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || id < 1 {
				http.Error(w, "invalid term ID", http.StatusBadRequest)
				return
			}
			edit, err = s.lexicon.Get(r.Context(), id)
			if err != nil {
				http.Error(w, "term not found", http.StatusNotFound)
				return
			}
		}
	}
	selected := map[string]bool{}
	for _, path := range edit.ManualPaths {
		selected[path] = true
	}
	choices := make([]documentChoice, 0, len(documents)+len(selected))
	for _, doc := range documents {
		choices = append(choices, documentChoice{Path: doc.Path, Title: doc.Title, Present: true, Selected: selected[doc.Path]})
		delete(selected, doc.Path)
	}
	for _, path := range edit.ManualPaths {
		if selected[path] {
			choices = append(choices, documentChoice{Path: path, Title: path, Selected: true})
		}
	}
	if message == "" {
		message = s.lexiconError
	}
	if status != http.StatusOK {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
	}
	s.execTmpl(w, "dictionary", map[string]any{"Available": s.lexicon != nil, "Error": message, "Stats": s.lexiconStats(), "Terms": terms, "Edit": edit, "AliasesText": strings.Join(edit.Aliases, "\n"), "Documents": choices, "Import": bulk})
}

func (s *Server) handleDictionaryImport(w http.ResponseWriter, r *http.Request) {
	if !s.dictionaryRequest(w, r, http.MethodPost) {
		return
	}
	text := r.PostForm.Get("words")
	view := &dictionaryImportView{Text: text}
	switch r.PostForm.Get("action") {
	case "preview":
		result, err := s.lexicon.PreviewImport(r.Context(), text)
		if err != nil {
			s.dictionaryPageWithImport(w, r, http.StatusServiceUnavailable, "导入预览失败，请重试。", nil, view)
			return
		}
		view.Result = result
	case "confirm":
		result, err := s.lexicon.Import(r.Context(), text)
		view.Result = result
		if err != nil {
			s.dictionaryPageWithImport(w, r, http.StatusBadRequest, "未导入任何词条："+err.Error(), nil, view)
			return
		}
		view.Done, view.Text = true, ""
	default:
		http.Error(w, "invalid import action", http.StatusBadRequest)
		return
	}
	s.dictionaryPageWithImport(w, r, http.StatusOK, "", nil, view)
}

func (s *Server) handleDictionary(w http.ResponseWriter, r *http.Request) {
	if s.dictionaryRequest(w, r, http.MethodGet) {
		s.dictionaryPage(w, r, http.StatusOK, "", nil)
	}
}

func (s *Server) handleDictionarySave(w http.ResponseWriter, r *http.Request) {
	if !s.dictionaryRequest(w, r, http.MethodPost) {
		return
	}
	id := int64(0)
	if raw := r.PostForm.Get("id"); raw != "" {
		var err error
		id, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 0 {
			http.Error(w, "invalid term ID", http.StatusBadRequest)
			return
		}
	}
	term := lexicon.Term{ID: id, Text: strings.TrimSpace(r.PostForm.Get("text")), Enabled: r.PostForm.Get("enabled") == "1", Mode: r.PostForm.Get("mode"), ManualPaths: r.PostForm["targets"]}
	for _, alias := range strings.Split(strings.ReplaceAll(r.PostForm.Get("aliases"), "\r\n", "\n"), "\n") {
		if alias = strings.TrimSpace(alias); alias != "" {
			term.Aliases = append(term.Aliases, alias)
		}
	}
	if term.Mode == "manual" && term.ManualPaths == nil {
		term.ManualPaths = []string{}
	}
	for _, spelling := range append([]string{term.Text}, term.Aliases...) {
		if !utf8.ValidString(spelling) || utf8.RuneCountInString(spelling) > 256 || strings.IndexFunc(spelling, unicode.IsControl) >= 0 {
			s.dictionaryPage(w, r, http.StatusBadRequest, "词条和别名不能超过 256 字，或包含控制字符。", &term)
			return
		}
	}
	saved, err := s.lexicon.Save(r.Context(), term)
	if err != nil {
		s.dictionaryPage(w, r, http.StatusBadRequest, err.Error(), &term)
		return
	}
	http.Redirect(w, r, "/dictionary?id="+strconv.FormatInt(saved.ID, 10), http.StatusSeeOther)
}

func (s *Server) handleDictionaryDelete(w http.ResponseWriter, r *http.Request) {
	if !s.dictionaryRequest(w, r, http.MethodPost) {
		return
	}
	id, err := strconv.ParseInt(r.PostForm.Get("id"), 10, 64)
	if err != nil || id < 1 {
		http.Error(w, "invalid term ID", http.StatusBadRequest)
		return
	}
	if err := s.lexicon.Delete(r.Context(), id); err != nil {
		s.dictionaryPage(w, r, http.StatusBadRequest, err.Error(), nil)
		return
	}
	http.Redirect(w, r, "/dictionary", http.StatusSeeOther)
}

func (s *Server) handleDictionaryRefresh(w http.ResponseWriter, r *http.Request) {
	if !s.dictionaryRequest(w, r, http.MethodPost) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	if err := s.lexicon.Refresh(ctx); err != nil {
		s.dictionaryPage(w, r, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	http.Redirect(w, r, "/dictionary", http.StatusSeeOther)
}

func (s *Server) handleLinkTargets(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.lexicon == nil {
		http.Error(w, "dictionary unavailable", http.StatusServiceUnavailable)
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id < 1 {
		http.Error(w, "invalid term ID", http.StatusBadRequest)
		return
	}
	documents, err := s.lexicon.Candidates(r.Context(), id, r.URL.Query().Get("source"))
	if err != nil {
		s.clientError(w, r, "targets unavailable", http.StatusServiceUnavailable, err)
		return
	}
	type target struct {
		Path  string `json:"path"`
		Title string `json:"title"`
		URL   string `json:"url"`
	}
	targets := []target{}
	for _, doc := range documents {
		full, ok := s.resolve(doc.Path)
		if !ok {
			continue
		}
		info, err := os.Stat(full)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		targets = append(targets, target{Path: doc.Path, Title: doc.Title, URL: "/view?p=" + url.QueryEscape(doc.Path)})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(map[string]any{"targets": targets}); err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("Dictionary targets response failed: %v", err)
	}
}
