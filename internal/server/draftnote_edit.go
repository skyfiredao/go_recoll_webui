package server

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"go_recoll_webui/internal/draftnote"
)

var draftnoteWebID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var draftnoteWebBase = regexp.MustCompile(`^v1:[0-9a-fA-F]{64}:[A-Za-z0-9_-]+:(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)

func draftnoteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("Draftnote response failed: %v", err)
	}
}

func (s *Server) handleDraftnoteEdit(w http.ResponseWriter, r *http.Request) {
	if !s.draftnoteRequest(w, r, http.MethodGet) {
		return
	}
	if s.noSettings || r.URL.Query().Get("rev") != "" {
		http.Error(w, "editing disabled or historical revision is read-only", http.StatusForbidden)
		return
	}
	if s.draftnote == nil {
		http.Error(w, "Draftnote unavailable", http.StatusServiceUnavailable)
		return
	}
	id := r.URL.Query().Get("id")
	if !draftnoteWebID.MatchString(id) {
		http.Error(w, "invalid note ID", http.StatusBadRequest)
		return
	}
	note, err := s.draftnote.Note(r.Context(), id, "")
	if err != nil {
		http.Error(w, "note unavailable for editing", http.StatusBadRequest)
		return
	}
	if note.Trashed {
		http.Error(w, "trashed note is read-only", http.StatusForbidden)
		return
	}
	state, err := s.draftnote.Edit(r.Context(), id)
	if err != nil {
		http.Error(w, "note unavailable for editing", http.StatusBadRequest)
		return
	}
	nav, err := s.draftnoteNavigation(r)
	if err != nil {
		http.Error(w, "note navigation unavailable", http.StatusServiceUnavailable)
		return
	}
	s.execTmpl(w, "draftnote-edit", map[string]any{"Nav": nav, "State": state, "TagsText": strings.Join(state.Note.Tags, "\n")})
}

func (s *Server) handleDraftnoteSave(w http.ResponseWriter, r *http.Request) {
	if !s.draftnoteRequest(w, r, http.MethodPost) {
		return
	}
	id, base, body := r.PostForm.Get("id"), r.PostForm.Get("base"), r.PostForm.Get("body")
	if !draftnoteWebID.MatchString(id) || base == "" || len(body) > 512<<10 || !utf8.ValidString(body) {
		draftnoteJSON(w, http.StatusBadRequest, map[string]any{"error": "笔记 ID、版本或正文无效（正文最多 512 KiB）。"})
		return
	}
	tags := draftnoteFormTags(r.PostForm.Get("tags"))
	state, err := s.draftnote.Update(r.Context(), draftnote.EditRequest{ID: id, Base: base, Body: body, Tags: tags})
	if err != nil {
		var conflict *draftnote.ConflictError
		if errors.As(err, &conflict) {
			draftnoteJSON(w, http.StatusConflict, map[string]any{"error": "远端笔记已变化，请对比并处理冲突后再保存。", "remote": conflict.Remote})
			return
		}
		status := http.StatusBadGateway
		if errors.Is(err, draftnote.ErrInvalid) {
			status = http.StatusBadRequest
		}
		if errors.Is(err, draftnote.ErrReadOnly) {
			status = http.StatusForbidden
		}
		draftnoteJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	draftnoteJSON(w, http.StatusOK, state)
}

func draftnoteFormTags(text string) []string {
	var tags []string
	seen := map[string]bool{}
	for _, tag := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		tag = strings.TrimSpace(tag)
		if tag != "" && !seen[tag] {
			tags = append(tags, tag)
			seen[tag] = true
		}
	}
	return tags
}

func (s *Server) handleDraftnoteTags(w http.ResponseWriter, r *http.Request) {
	if !s.draftnoteRequest(w, r, http.MethodPost) {
		return
	}
	if r.URL.Query().Has("rev") || r.PostForm.Has("rev") {
		draftnoteJSON(w, http.StatusForbidden, map[string]any{"error": "历史版本只读，不能修改标签。"})
		return
	}
	id, base := r.PostForm.Get("id"), r.PostForm.Get("base")
	if r.Form.Has("body") || !draftnoteWebID.MatchString(id) || len(id) > 128 || len(base) > 512 || !draftnoteWebBase.MatchString(base) || strings.Split(base, ":")[2] != id {
		draftnoteJSON(w, http.StatusBadRequest, map[string]any{"error": "笔记 ID、版本或标签无效，标签请求不能包含正文。"})
		return
	}
	state, err := s.draftnote.Edit(r.Context(), id)
	if err == nil && state.Base != base {
		err = draftnote.ErrConflict
	}
	if err == nil {
		state, err = s.draftnote.Update(r.Context(), draftnote.EditRequest{ID: id, Base: base, Tags: draftnoteFormTags(r.PostForm.Get("tags")), TagsOnly: true})
	}
	if err != nil {
		status, message := http.StatusBadGateway, "标签保存结果待确认，请刷新后重试。"
		switch {
		case errors.Is(err, draftnote.ErrConflict):
			status, message = http.StatusConflict, "笔记来源或版本已变化，请刷新后重试。"
		case errors.Is(err, draftnote.ErrInvalid):
			status, message = http.StatusBadRequest, "笔记 ID、版本或标签无效。"
		case errors.Is(err, draftnote.ErrReadOnly):
			status, message = http.StatusForbidden, "此笔记只读，不能修改标签。"
		}
		draftnoteJSON(w, status, map[string]any{"error": message})
		return
	}
	draftnoteJSON(w, http.StatusOK, map[string]any{"base": state.Base, "note": map[string]any{"id": state.Note.ID, "title": state.Note.Title, "tags": state.Note.Tags}})
}

func (s *Server) handleDraftnoteDelete(w http.ResponseWriter, r *http.Request) {
	if !s.draftnoteRequest(w, r, http.MethodPost) {
		return
	}
	if r.URL.Query().Get("rev") != "" || r.PostForm.Get("rev") != "" {
		draftnoteJSON(w, http.StatusForbidden, map[string]any{"error": "历史版本只读，不能删除。"})
		return
	}
	id, base := r.PostForm.Get("id"), r.PostForm.Get("base")
	if !draftnoteWebID.MatchString(id) || base == "" {
		draftnoteJSON(w, http.StatusBadRequest, map[string]any{"error": "笔记 ID 或版本无效。"})
		return
	}
	if err := s.draftnote.Delete(r.Context(), draftnote.DeleteRequest{ID: id, Base: base}); err != nil {
		status, message := http.StatusBadGateway, "删除结果待确认，请重试："+err.Error()
		if errors.Is(err, draftnote.ErrConflict) {
			status, message = http.StatusConflict, "笔记已变化，请刷新后确认要删除的版本。"
		} else if errors.Is(err, draftnote.ErrInvalid) {
			status, message = http.StatusBadRequest, "笔记 ID 或版本无效。"
		} else if errors.Is(err, draftnote.ErrReadOnly) {
			status, message = http.StatusForbidden, "此笔记只读，不能删除。"
		}
		draftnoteJSON(w, status, map[string]any{"error": message})
		return
	}
	draftnoteJSON(w, http.StatusOK, map[string]any{"url": "/draftnote"})
}
