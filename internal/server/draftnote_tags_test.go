package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"go_recoll_webui/internal/draftnote"
)

func draftnoteTagsPost(s *Server, method, path string, form url.Values, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for key, value := range headers {
		r.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	mux := http.NewServeMux()
	mux.HandleFunc("/draftnote/tags", s.handleDraftnoteTags)
	mux.ServeHTTP(w, r)
	return w
}

func TestDraftnoteTagsPushPreservesNoteHTTP(t *testing.T) {
	f := draftnoteWorkspace(t)
	state, err := f.server.draftnote.Edit(t.Context(), "tagged")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		input string
		want  []string
	}{
		{" 常用 \r\n 新标签\n常用\n\n", []string{"常用", "新标签"}},
		{"", []string{}},
		{"", []string{}},
	} {
		w := draftnoteTagsPost(f.server, "POST", "/draftnote/tags", url.Values{"id": {"tagged"}, "base": {state.Base}, "tags": {tc.input}}, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("tag save: %d %s", w.Code, w.Body.String())
		}
		var result struct {
			Base string `json:"base"`
			Note struct {
				ID    string   `json:"id"`
				Title string   `json:"title"`
				Tags  []string `json:"tags"`
			} `json:"note"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.Base == "" || result.Note.ID != "tagged" || result.Note.Title != "第一条" || !reflect.DeepEqual(result.Note.Tags, tc.want) {
			t.Fatalf("unexpected result: %+v", result)
		}
		var payload map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		var notePayload map[string]json.RawMessage
		if err := json.Unmarshal(payload["note"], &notePayload); err != nil {
			t.Fatal(err)
		}
		if len(payload) != 2 || len(notePayload) != 3 || strings.Contains(w.Body.String(), "body") || strings.Contains(w.Body.String(), "正文") {
			t.Fatalf("response exposes more than compact tag state: %s", w.Body.String())
		}
		wire := f.git(f.bare, "show", "refs/heads/draftnote:notes/tagged.json")
		note, err := draftnote.Decode([]byte(wire), "")
		if err != nil {
			t.Fatal(err)
		}
		var metadata map[string]any
		if err := json.Unmarshal([]byte(wire), &metadata); err != nil {
			t.Fatal(err)
		}
		if note.Body != state.Note.Body || note.Title != state.Note.Title || !reflect.DeepEqual(note.Tags, tc.want) || metadata["pinned"] != true || metadata["created"] != "2026-09-01T00:00:00Z" {
			t.Fatalf("tag save changed body/title/metadata or failed to push tags: %s", wire)
		}
		state.Base = result.Base
	}
}

func TestDraftnoteTagsPreservesRawWireHTTP(t *testing.T) {
	for _, tc := range []struct {
		name, body, encryption, pin string
	}{
		{"plaintext segments", `["# Body heading\r\n","not a paragraph boundary\r\n","\r\nlast segment\r\n"]`, "", ""},
		{"plaintext HTML segments", `["# Body heading\r\n","<span>正文 & notes</span>\r\n"]`, "", ""},
		{"plaintext string with configured PIN", `"# Body heading\r\n\r\n正文\r\n"`, "", "012345"},
		{
			"encrypted noncanonical segments",
			`["BDcZQ9fJiMtJiEHAdMKVcaEUOFY6Ysw=","yk39X/92i/+plwU75MsTy2ib1vawraWryiCYNtPzAVeA"]`,
			`,"body_encryption_version":1,"body_key_check":"SxBUFVOEQQjcZilAe0AStP7nNiVsl2njkS4/RBihNNHDInXvRbw="`,
			"012345",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := draftnoteWorkspace(t)
			wire := `{"id":"note-a","title":"Manual title, not the body heading","tags":["old"],"created":"2026-09-01T00:00:00Z","updated":"2026-09-01T00:00:00Z","pinned":true,"future":{"counter":123456789012345678901234567890},"body":` + tc.body + tc.encryption + `}`
			if err := os.WriteFile(filepath.Join(f.work, "notes", "note-a.json"), []byte(wire), 0600); err != nil {
				t.Fatal(err)
			}
			f.git(f.work, "add", "notes")
			f.git(f.work, "commit", "-m", "raw wire preservation fixture")
			f.git(f.work, "push", f.bare, "draftnote")
			settings := f.server.draftnote.Settings()
			if err := f.server.draftnote.Save(draftnote.Config{RepoURL: settings.RepoURL, Branch: settings.Branch, Username: settings.Username, PIN: tc.pin}, false, false); err != nil {
				t.Fatal(err)
			}
			if err := f.server.draftnote.Sync(t.Context()); err != nil {
				t.Fatal(err)
			}
			state, err := f.server.draftnote.Edit(t.Context(), "note-a")
			if err != nil {
				t.Fatal(err)
			}
			var original map[string]json.RawMessage
			if err := json.Unmarshal([]byte(wire), &original); err != nil {
				t.Fatal(err)
			}
			for _, tags := range []string{"new\n标签", "", ""} {
				response, err := http.PostForm(f.app.URL+"/draftnote/tags", url.Values{"id": {"note-a"}, "base": {state.Base}, "tags": {tags}})
				if err != nil {
					t.Fatal(err)
				}
				var saved struct {
					Base string `json:"base"`
					Note struct {
						Title string `json:"title"`
					} `json:"note"`
				}
				err = json.NewDecoder(response.Body).Decode(&saved)
				response.Body.Close()
				if err != nil || response.StatusCode != http.StatusOK {
					t.Fatalf("tag save: status=%d err=%v", response.StatusCode, err)
				}
				remote := f.git(f.bare, "show", "refs/heads/draftnote:notes/note-a.json")
				var updated map[string]json.RawMessage
				if err := json.Unmarshal([]byte(remote), &updated); err != nil {
					t.Fatal(err)
				}
				for key, value := range original {
					if key != "tags" && key != "updated" && !bytes.Equal(updated[key], value) {
						t.Errorf("tags-only save changed raw field %q: got %s want %s", key, updated[key], value)
					}
				}
				if len(updated) != len(original) || bytes.Equal(updated["updated"], original["updated"]) {
					t.Error("tags-only save changed field set or did not update timestamp")
				}
				expectedTags := `["new","标签"]`
				if tags == "" {
					expectedTags = `[]`
				}
				if string(updated["tags"]) != expectedTags || saved.Note.Title != state.Note.Title || saved.Base == "" {
					t.Errorf("incorrect tag response or remote tags: %+v %s", saved, updated["tags"])
				}
				note, err := draftnote.Decode([]byte(remote), tc.pin)
				if err != nil || note.Body != state.Note.Body || note.Title != state.Note.Title || note.Format != state.Note.Format {
					t.Errorf("tags-only save changed decoded content/format: title=%q body=%q format=%q err=%v", note.Title, note.Body, note.Format, err)
				}
				state.Base = saved.Base
				if t.Failed() {
					return
				}
			}
		})
	}
}

func TestDraftnoteTagsBoundariesHTTP(t *testing.T) {
	f := draftnoteWorkspace(t)
	state, err := f.server.draftnote.Edit(t.Context(), "tagged")
	if err != nil {
		t.Fatal(err)
	}
	trashedBase := strings.Replace(state.Base, ":tagged:", ":trashed:", 1)
	before := f.git(f.bare, "rev-parse", "refs/heads/draftnote")
	for _, tc := range []struct {
		name, method, query string
		form                url.Values
		headers             map[string]string
		noSettings          bool
		want                int
	}{
		{name: "method", method: "GET", want: http.StatusMethodNotAllowed},
		{name: "origin", headers: map[string]string{"Origin": "https://attacker.test"}, want: http.StatusForbidden},
		{name: "fetch site", headers: map[string]string{"Sec-Fetch-Site": "cross-site"}, want: http.StatusForbidden},
		{name: "admin readonly", noSettings: true, want: http.StatusForbidden},
		{name: "historical query", query: "?rev=HEAD", want: http.StatusForbidden},
		{name: "historical empty query", query: "?rev=", want: http.StatusForbidden},
		{name: "historical form", form: url.Values{"rev": {"HEAD"}}, want: http.StatusForbidden},
		{name: "trashed", form: url.Values{"id": {"trashed"}, "base": {trashedBase}}, want: http.StatusForbidden},
		{name: "missing id", form: url.Values{"id": {""}}, want: http.StatusBadRequest},
		{name: "invalid id", form: url.Values{"id": {"../tagged"}}, want: http.StatusBadRequest},
		{name: "long id", form: url.Values{"id": {strings.Repeat("a", 129)}}, want: http.StatusBadRequest},
		{name: "missing base", form: url.Values{"base": {""}}, want: http.StatusBadRequest},
		{name: "invalid base", form: url.Values{"base": {"HEAD"}}, want: http.StatusBadRequest},
		{name: "wrong base id", form: url.Values{"base": {strings.Replace(state.Base, ":tagged:", ":plain:", 1)}}, want: http.StatusBadRequest},
		{name: "invalid source hash", form: url.Values{"base": {"v1:" + strings.Repeat("z", 64) + ":tagged:" + strings.Repeat("a", 40)}}, want: http.StatusBadRequest},
		{name: "invalid blob hash", form: url.Values{"base": {"v1:" + strings.Repeat("a", 64) + ":tagged:abc"}}, want: http.StatusBadRequest},
		{name: "body injection", form: url.Values{"body": {"替换正文"}}, want: http.StatusBadRequest},
		{name: "empty body injection", form: url.Values{"body": {""}}, want: http.StatusBadRequest},
		{name: "query body injection", query: "?body=unsafe", want: http.StatusBadRequest},
		{name: "tag too long", form: url.Values{"tags": {strings.Repeat("x", 257)}}, want: http.StatusBadRequest},
		{name: "tag control", form: url.Values{"tags": {"a\x00b"}}, want: http.StatusBadRequest},
		{name: "tag invalid utf8", form: url.Values{"tags": {"a\xffb"}}, want: http.StatusBadRequest},
		{name: "too many tags", form: url.Values{"tags": {strings.Join(draftnoteTagNames(129), "\n")}}, want: http.StatusBadRequest},
		{name: "tags too large", form: url.Values{"tags": {strings.Join(draftnoteTagNames(128), strings.Repeat("x", 130)+"\n")}}, want: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := url.Values{"id": {"tagged"}, "base": {state.Base}, "tags": {"新标签"}}
			for key, value := range tc.form {
				form[key] = value
			}
			method := tc.method
			if method == "" {
				method = "POST"
			}
			f.server.noSettings = tc.noSettings
			w := draftnoteTagsPost(f.server, method, "/draftnote/tags"+tc.query, form, tc.headers)
			f.server.noSettings = false
			if w.Code != tc.want {
				t.Fatalf("status=%d want=%d response=%s", w.Code, tc.want, w.Body.String())
			}
			if strings.Contains(w.Body.String(), "workspace-secret") || strings.Contains(w.Body.String(), state.Note.Body) {
				t.Fatal("rejected request disclosed note body or credentials")
			}
		})
	}
	if f.git(f.bare, "rev-parse", "refs/heads/draftnote") != before {
		t.Fatal("rejected tag request pushed Git")
	}
}

func draftnoteTagNames(count int) []string {
	tags := make([]string, count)
	for i := range tags {
		tags[i] = "tag-" + strconv.Itoa(i)
	}
	return tags
}

func TestDraftnoteSaveAcceptsUnchangedBodyHTTP(t *testing.T) {
	f := draftnoteWorkspace(t)
	state, err := f.server.draftnote.Edit(t.Context(), "tagged")
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.PostForm(f.app.URL+"/draftnote/save", url.Values{
		"id": {"tagged"}, "base": {state.Base}, "body": {state.Note.Body}, "tags": {strings.Join(state.Note.Tags, "\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var saved draftnote.EditState
	if err := json.NewDecoder(response.Body).Decode(&saved); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || saved.Base == "" || saved.Note.Body != state.Note.Body || !reflect.DeepEqual(saved.Note.Tags, state.Note.Tags) {
		t.Fatalf("unchanged-body regular save rejected or changed content: status=%d saved=%+v", response.StatusCode, saved)
	}
	remote := f.git(f.bare, "show", "refs/heads/draftnote:notes/tagged.json")
	note, err := draftnote.Decode([]byte(remote), "")
	if err != nil || note.Body != state.Note.Body || !reflect.DeepEqual(note.Tags, state.Note.Tags) {
		t.Fatalf("unchanged-body regular save not confirmed remotely: %+v %v", note, err)
	}
}

func TestDraftnoteTagsConflictAndGitFailureHTTP(t *testing.T) {
	f := draftnoteWorkspace(t)
	state, err := f.server.draftnote.Edit(t.Context(), "tagged")
	if err != nil {
		t.Fatal(err)
	}
	post := func(base, tags string, want int) {
		t.Helper()
		w := draftnoteTagsPost(f.server, "POST", "/draftnote/tags", url.Values{"id": {"tagged"}, "base": {base}, "tags": {tags}}, nil)
		var result map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if w.Code != want || len(result) != 1 || result["error"] == "" {
			t.Fatalf("status=%d want=%d response=%s", w.Code, want, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "workspace-secret") || strings.Contains(w.Body.String(), "body") || strings.Contains(w.Body.String(), f.bare) {
			t.Fatalf("error disclosed body or Git details: %s", w.Body.String())
		}
	}
	parts := strings.Split(state.Base, ":")
	parts[1] = strings.Repeat("0", 64)
	post(strings.Join(parts, ":"), "新标签", http.StatusConflict)
	path := filepath.Join(f.work, "notes", "tagged.json")
	var external map[string]any
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &external); err != nil {
		t.Fatal(err)
	}
	external["body"], external["title"] = "# 远端更新\n\n不得覆盖", "远端更新"
	data, err = json.Marshal(external)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	f.git(f.work, "add", "notes")
	f.git(f.work, "commit", "-m", "external body update")
	f.git(f.work, "push", f.bare, "draftnote")
	before := f.git(f.bare, "rev-parse", "refs/heads/draftnote")
	post(state.Base, strings.Join(state.Note.Tags, "\n"), http.StatusConflict)
	if f.git(f.bare, "rev-parse", "refs/heads/draftnote") != before {
		t.Fatal("unchanged tags falsely confirmed a remotely changed body")
	}
	if err := f.server.draftnote.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	post(state.Base, "新标签", http.StatusConflict)
	current, err := f.server.draftnote.Edit(t.Context(), "tagged")
	if err != nil {
		t.Fatal(err)
	}
	f.git(f.bare, "config", "http.receivepack", "false")
	post(current.Base, "失败标签", http.StatusBadGateway)
	if f.git(f.bare, "rev-parse", "refs/heads/draftnote") != before {
		t.Fatal("stale or failed tag update changed remote history")
	}
	after, err := f.server.draftnote.Edit(t.Context(), "tagged")
	if err != nil || after.Base != current.Base || after.Note.Body != "# 远端更新\n\n不得覆盖" || !reflect.DeepEqual(after.Note.Tags, state.Note.Tags) {
		t.Fatalf("failed tag update changed confirmed snapshot: %+v %v", after, err)
	}
}
