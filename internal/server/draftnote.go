package server

import (
	"html"
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"go_recoll_webui/internal/draftnote"
	"go_recoll_webui/internal/render"
)

type draftnoteNavNote struct{ ID, Title string }
type draftnoteDiffLine struct{ Class, Text string }

func draftnoteDiffLines(diff string) []draftnoteDiffLine {
	var rows []draftnoteDiffLine
	inHunk := false
	for _, line := range strings.Split(strings.TrimSuffix(diff, "\n"), "\n") {
		kind := "diff-context"
		if strings.HasPrefix(line, "@@") {
			if inHunk {
				rows = append(rows, draftnoteDiffLine{Class: "diff-hunk", Text: "⋯"})
			}
			inHunk = true
			continue
		}
		if !inHunk || strings.HasPrefix(line, "\\ No newline") {
			continue
		}
		if strings.HasPrefix(line, "+") {
			kind = "diff-add"
		} else if strings.HasPrefix(line, "-") {
			kind = "diff-del"
		}
		if len(line) > 0 {
			line = line[:1] + " " + line[1:]
		}
		rows = append(rows, draftnoteDiffLine{Class: kind, Text: line})
	}
	return rows
}

type draftnoteNavGroup struct {
	Key, Tag, Label string
	Notes           []draftnoteNavNote
}

func draftnoteGroups(notes []draftnote.Note) []draftnoteNavGroup {
	groups := []draftnoteNavGroup{{Key: "all", Label: "全部笔记"}, {Key: "untagged", Label: "未分类"}}
	tags := map[string][]draftnoteNavNote{}
	var trash []draftnoteNavNote
	for _, note := range notes {
		item := draftnoteNavNote{ID: note.ID, Title: note.Title}
		if note.Trashed {
			trash = append(trash, item)
			continue
		}
		groups[0].Notes = append(groups[0].Notes, item)
		if len(note.Tags) == 0 {
			groups[1].Notes = append(groups[1].Notes, item)
		}
		seen := map[string]bool{}
		for _, tag := range note.Tags {
			if !seen[tag] {
				tags[tag] = append(tags[tag], item)
				seen[tag] = true
			}
		}
	}
	keys := make([]string, 0, len(tags))
	for tag := range tags {
		keys = append(keys, tag)
	}
	sort.Strings(keys)
	for _, tag := range keys {
		groups = append(groups, draftnoteNavGroup{Key: "tag:" + tag, Tag: tag, Label: tag, Notes: tags[tag]})
	}
	return append(groups, draftnoteNavGroup{Key: "trash", Label: "回收站（只读）", Notes: trash})
}

func (s *Server) draftnoteNavigation(r *http.Request) ([]draftnoteNavGroup, error) {
	if s.draftnote == nil {
		return draftnoteGroups(nil), nil
	}
	notes, err := s.draftnote.Notes(r.Context())
	if err != nil {
		return nil, err
	}
	return draftnoteGroups(notes), nil
}

func (s *Server) handleDraftnoteNavigation(w http.ResponseWriter, r *http.Request) {
	if !s.draftnoteRequest(w, r, http.MethodGet) {
		return
	}
	groups, err := s.draftnoteNavigation(r)
	if err != nil {
		http.Error(w, "Draftnote directory unavailable", http.StatusServiceUnavailable)
		return
	}
	s.execTmpl(w, "draftnote-tree", map[string]any{"Groups": groups, "Loaded": true})
}

func (s *Server) draftnoteSettings() draftnote.Settings {
	if s.draftnote != nil {
		return s.draftnote.Settings()
	}
	return draftnote.Settings{Branch: "draftnote", Status: "unconfigured", SupportedFormat: "plaintext, aes-gcm-siv-v1"}
}

func checkSameOrigin(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		http.Error(w, "cross-site request rejected", http.StatusForbidden)
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		// TLS may terminate at a proxy; compare authority without trusting forwarded headers.
		if err != nil || !strings.EqualFold(u.Host, r.Host) || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			http.Error(w, "cross-origin request rejected", http.StatusForbidden)
			return false
		}
	}
	return true
}

func parseLimitedForm(w http.ResponseWriter, r *http.Request, limit int64, errMsg string) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := r.ParseForm(); err != nil {
		http.Error(w, errMsg, http.StatusBadRequest)
		return false
	}
	return true
}

func (s *Server) draftnoteRequest(w http.ResponseWriter, r *http.Request, method string) bool {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != method {
		w.Header().Set("Allow", method)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	if method == http.MethodPost {
		if s.noSettings {
			http.Error(w, "settings disabled by administrator", http.StatusForbidden)
			return false
		}
		if !checkSameOrigin(w, r) {
			return false
		}
		if s.draftnote == nil {
			http.Error(w, "Draftnote unavailable; configure -data-dir and check its permissions", http.StatusServiceUnavailable)
			return false
		}
		limit := int64(64 << 10)
		if r.URL.Path == "/draftnote/save" {
			limit = 2 << 20
		}
		return parseLimitedForm(w, r, limit, "invalid form")
	}
	return true
}

func (s *Server) draftnoteSettingsError(w http.ResponseWriter, r *http.Request, status int, message string) {
	data := s.settingsData(r)
	data["DraftnoteError"] = message
	w.WriteHeader(status)
	s.execTmpl(w, "settings", data)
}

func (s *Server) handleDraftnoteConfig(w http.ResponseWriter, r *http.Request) {
	if !s.draftnoteRequest(w, r, http.MethodPost) {
		return
	}
	cfg := draftnote.Config{RepoURL: strings.TrimSpace(r.PostForm.Get("repo_url")), Branch: strings.TrimSpace(r.PostForm.Get("branch")), Username: strings.TrimSpace(r.PostForm.Get("username")), Token: r.PostForm.Get("token"), PIN: r.PostForm.Get("pin")}
	if err := s.draftnote.Save(cfg, r.PostForm.Get("clear_token") == "1", r.PostForm.Get("clear_pin") == "1"); err != nil {
		s.draftnoteSettingsError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	if cfg.RepoURL != "" {
		if err := s.draftnote.Sync(r.Context()); err != nil {
			s.draftnoteSettingsError(w, r, http.StatusBadGateway, "配置已保存，但同步失败："+err.Error())
			return
		}
	}
	http.Redirect(w, r, "/settings#draftnote-config", http.StatusSeeOther)
}

func (s *Server) handleDraftnoteSync(w http.ResponseWriter, r *http.Request) {
	if !s.draftnoteRequest(w, r, http.MethodPost) {
		return
	}
	if err := s.draftnote.Sync(r.Context()); err != nil {
		s.draftnoteSettingsError(w, r, http.StatusBadGateway, err.Error())
		return
	}
	http.Redirect(w, r, "/draftnote", http.StatusSeeOther)
}

func (s *Server) handleDraftnote(w http.ResponseWriter, r *http.Request) {
	if !s.draftnoteRequest(w, r, http.MethodGet) {
		return
	}
	settings := draftnote.Settings{Status: "unconfigured"}
	var notes []draftnote.Note
	message := s.draftnoteError
	if s.draftnote != nil {
		var err error
		settings, notes, err = s.draftnote.Snapshot(r.Context())
		if err != nil {
			message = err.Error()
		}
	}
	var visible []draftnote.Note
	for _, note := range notes {
		if !note.Trashed {
			visible = append(visible, note)
		}
	}
	s.execTmpl(w, "draftnote-list", map[string]any{"Nav": draftnoteGroups(notes), "Draftnote": settings, "Notes": visible, "Error": message, "CanSync": s.draftnote != nil && !s.noSettings})
}

func (s *Server) handleDraftnoteNote(w http.ResponseWriter, r *http.Request) {
	if !s.draftnoteRequest(w, r, http.MethodGet) {
		return
	}
	var note draftnote.Note
	var body template.HTML
	var toc []render.TOCEntry
	message := "Draftnote 未启用，请在设置中配置。"
	if s.draftnote != nil {
		n, err := s.draftnote.Note(r.Context(), r.URL.Query().Get("id"), r.URL.Query().Get("rev"))
		note = n
		message = ""
		if err != nil {
			message = err.Error()
		} else if note.Filetype == "sh" || note.Filetype == "shell" || note.Filetype == "json" {
			body = template.HTML("<pre><code>" + html.EscapeString(note.Body) + "</code></pre>")
		} else {
			doc, err := render.RenderMarkdownString(note.Body, note.Title)
			if err != nil {
				message = "正文渲染失败"
			} else {
				body, toc = template.HTML(doc.HTML), doc.TOC
			}
		}
	}
	nav, navErr := s.draftnoteNavigation(r)
	if navErr != nil && message == "" {
		message = navErr.Error()
	}
	canEdit := message == "" && !note.Trashed && r.URL.Query().Get("rev") == "" && !s.noSettings
	deleteBase := ""
	if canEdit && note.Source != "" && note.Blob != "" {
		deleteBase = "v1:" + note.Source + ":" + note.ID + ":" + note.Blob
	}
	s.execTmpl(w, "draftnote-note", map[string]any{"Nav": nav, "Note": note, "Body": body, "TOC": toc, "FontSize": s.settingsFromRequest(r).FontSize, "Error": message, "Revision": r.URL.Query().Get("rev"), "CanEdit": canEdit, "CanPublish": canEdit && s.transfers != nil, "DeleteBase": deleteBase, "TagsText": strings.Join(note.Tags, "\n")})
}

func (s *Server) handleDraftnoteHistory(w http.ResponseWriter, r *http.Request) {
	if !s.draftnoteRequest(w, r, http.MethodGet) {
		return
	}
	id := r.URL.Query().Get("id")
	var revisions []draftnote.Revision
	message := "Draftnote 未启用，请在设置中配置。"
	if s.draftnote != nil {
		var err error
		revisions, err = s.draftnote.History(r.Context(), id)
		message = ""
		if err != nil {
			message = err.Error()
		}
	}
	nav, navErr := s.draftnoteNavigation(r)
	if navErr != nil && message == "" {
		message = navErr.Error()
	}
	s.execTmpl(w, "draftnote-history", map[string]any{"Nav": nav, "ID": id, "Revisions": revisions, "Error": message})
}

func (s *Server) handleDraftnoteRevisionDiff(w http.ResponseWriter, r *http.Request) {
	if !s.draftnoteRequest(w, r, http.MethodGet) {
		return
	}
	if s.draftnote == nil {
		draftnoteJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Draftnote 未启用"})
		return
	}
	id, sha := r.URL.Query().Get("id"), r.URL.Query().Get("rev")
	revisions, err := s.draftnote.History(r.Context(), id)
	if err != nil {
		draftnoteJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	index := -1
	for i, revision := range revisions {
		if revision.SHA == sha {
			index = i
			break
		}
	}
	if index < 0 {
		draftnoteJSON(w, http.StatusNotFound, map[string]any{"error": "版本不存在"})
		return
	}
	var previous, current string
	var fallback []draftnoteDiffLine
	if index+1 < len(revisions) {
		comparison, compareErr := s.draftnote.Compare(r.Context(), id, revisions[index+1].SHA, sha)
		if compareErr != nil {
			draftnoteJSON(w, http.StatusBadRequest, map[string]any{"error": compareErr.Error()})
			return
		}
		previous, current = comparison.Before.Body, comparison.After.Body
		fallback = draftnoteDiffLines(comparison.Diff)
	} else {
		note, noteErr := s.draftnote.Note(r.Context(), id, sha)
		if noteErr != nil {
			draftnoteJSON(w, http.StatusBadRequest, map[string]any{"error": noteErr.Error()})
			return
		}
		current = note.Body
		if current != "" {
			for _, line := range strings.Split(current, "\n") {
				fallback = append(fallback, draftnoteDiffLine{Class: "diff-add", Text: "+ " + line})
			}
		}
	}
	draftnoteJSON(w, http.StatusOK, map[string]any{"previous": previous, "current": current, "fallback": fallback})
}

func (s *Server) handleDraftnoteCompare(w http.ResponseWriter, r *http.Request) {
	if !s.draftnoteRequest(w, r, http.MethodGet) {
		return
	}
	id, from, to := r.URL.Query().Get("id"), r.URL.Query().Get("from"), r.URL.Query().Get("to")
	var comparison draftnote.Comparison
	message := "Draftnote 未启用，请在设置中配置。"
	if s.draftnote != nil {
		var err error
		comparison, err = s.draftnote.Compare(r.Context(), id, from, to)
		message = ""
		if err != nil {
			message = err.Error()
		}
	}
	nav, navErr := s.draftnoteNavigation(r)
	if navErr != nil && message == "" {
		message = navErr.Error()
	}
	s.execTmpl(w, "draftnote-compare", map[string]any{"Nav": nav, "ID": id, "From": from, "To": to, "Comparison": comparison, "DiffLines": draftnoteDiffLines(comparison.Diff), "Error": message})
}
