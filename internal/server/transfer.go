package server

import (
	"errors"
	"net/http"
	"net/url"

	"go_recoll_webui/internal/browse"
	"go_recoll_webui/internal/transfer"
)

func (s *Server) handleDocumentNavigation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.execTmpl(w, "files-tree", s.tree())
}

func (s *Server) handleDocumentChildren(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rel := r.URL.Query().Get("d")
	if _, ok := s.resolveDir(rel); !ok {
		http.Error(w, "invalid directory", http.StatusBadRequest)
		return
	}
	node, err := browse.Children(s.topDir, rel)
	if err != nil {
		s.clientError(w, r, "directory unavailable", http.StatusInternalServerError, err)
		return
	}
	s.execTmpl(w, "treenode", node)
}

func (s *Server) transferRequest(w http.ResponseWriter, r *http.Request, method string) bool {
	if !s.draftnoteRequest(w, r, method) {
		return false
	}
	if s.noSettings {
		draftnoteJSON(w, http.StatusForbidden, map[string]any{"error": "文档转移已被管理员禁用"})
		return false
	}
	if s.transfers == nil {
		draftnoteJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "文档转移不可用，请检查数据目录配置"})
		return false
	}
	return true
}

func transferInput(values url.Values) transfer.Request {
	return transfer.Request{Kind: values.Get("kind"), ID: values.Get("id"), Path: values.Get("path"), Overwrite: values.Get("overwrite") == "1", DeleteDraftnote: values.Get("delete_draftnote") == "1"}
}

func transferError(w http.ResponseWriter, err error, result transfer.Result) {
	status := http.StatusBadGateway
	if errors.Is(err, transfer.ErrInvalid) {
		status = http.StatusBadRequest
	}
	if errors.Is(err, transfer.ErrConflict) {
		status = http.StatusConflict
	}
	if errors.Is(err, transfer.ErrUnavailable) {
		status = http.StatusServiceUnavailable
	}
	draftnoteJSON(w, status, map[string]any{"error": err.Error(), "result": result})
}

func (s *Server) handleTransferOptions(w http.ResponseWriter, r *http.Request) {
	if !s.transferRequest(w, r, http.MethodGet) {
		return
	}
	options, err := s.transfers.Options(r.Context(), transferInput(r.URL.Query()))
	if err != nil {
		transferError(w, err, transfer.Result{})
		return
	}
	draftnoteJSON(w, http.StatusOK, options)
}

func (s *Server) handleTransferPrepare(w http.ResponseWriter, r *http.Request) {
	if !s.transferRequest(w, r, http.MethodPost) {
		return
	}
	preview, err := s.transfers.Prepare(r.Context(), transferInput(r.PostForm))
	if err != nil {
		transferError(w, err, transfer.Result{})
		return
	}
	draftnoteJSON(w, http.StatusOK, preview)
}

func (s *Server) handleTransferExecute(w http.ResponseWriter, r *http.Request) {
	if !s.transferRequest(w, r, http.MethodPost) {
		return
	}
	result, err := s.transfers.Execute(r.Context(), r.PostForm.Get("operation_id"))
	if err != nil {
		transferError(w, err, result)
		return
	}
	if result.Status != "complete" {
		transferError(w, errors.New("操作尚未完成，请重试后续操作"), result)
		return
	}
	path := "/view?" + url.Values{"p": {result.Path}}.Encode()
	if result.Kind == "copy" {
		path = "/draftnote/edit?" + url.Values{"id": {result.NoteID}}.Encode()
	} else if result.Kind == "delete" {
		path = "/"
	}
	draftnoteJSON(w, http.StatusOK, struct {
		transfer.Result
		URL string `json:"url"`
	}{Result: result, URL: path})
}
