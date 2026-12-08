package draftnote_test

import (
	"go_recoll_webui/internal/draftnote"
	"strings"
	"testing"
)

const fixture = `{"id":"note-a","title":"fixture","tags":[],"created":"2026-09-01T00:00:00Z","updated":"2026-09-01T00:00:00Z","body":["yk39X/92i/+plwU75MsTy2ib1vawraWryiCYNtPzAVeA","BDcZQ9fJiMtJiEHAdMKVcaEUOFY6Ysw="],"body_encryption_version":1,"body_key_check":"SxBUFVOEQQjcZilAe0AStP7nNiVsl2njkS4/RBihNNHDInXvRbw="}`

func TestDecodeRustFixture(t *testing.T) {
	n, err := draftnote.Decode([]byte(fixture), "012345")
	if err != nil {
		t.Fatal(err)
	}
	if n.Body != "first paragraph\n\n正文\n" || n.ID != "note-a" {
		t.Fatalf("unexpected note: %+v", n)
	}
}

func TestDecodeFormatsAndFailures(t *testing.T) {
	for _, tc := range []struct {
		name, data, pin, body string
		wantError             bool
	}{
		{"wrong PIN", fixture, "999999", "", true},
		{"missing PIN", fixture, "", "", true},
		{"invalid PIN", fixture, "１２３４５６", "", true},
		{"tampered body", strings.Replace(fixture, "yk39X/", "zk39X/", 1), "012345", "", true},
		{"version", strings.Replace(fixture, `"body_encryption_version":1`, `"body_encryption_version":2`, 1), "012345", "", true},
		{"null version", strings.Replace(fixture, `"body_encryption_version":1`, `"body_encryption_version":null`, 1), "012345", "", true},
		{"noninteger version", strings.Replace(fixture, `"body_encryption_version":1`, `"body_encryption_version":1.0`, 1), "012345", "", true},
		{"wrong ID", strings.Replace(fixture, `"note-a"`, `"note-b"`, 1), "012345", "", true},
		{"no metadata", `{"body":"secret"}`, "", "", true},
		{"bad time", strings.Replace(fixture, "2026-09-01T00:00:00Z", "yesterday", 1), "012345", "", true},
		{"empty encrypted segment", strings.Replace(fixture, `"yk39X/92i/+plwU75MsTy2ib1vawraWryiCYNtPzAVeA","BDcZQ9fJiMtJiEHAdMKVcaEUOFY6Ysw="`, `"odta6/72DVedfoYsTeAf5A=="`, 1), "012345", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, err := draftnote.Decode([]byte(tc.data), tc.pin)
			if (err != nil) != tc.wantError {
				t.Fatalf("error: %v", err)
			}
			if n.Body != tc.body {
				t.Fatalf("body: %q", n.Body)
			}
			if tc.wantError && n.Error == "" {
				t.Fatal("missing explicit error")
			}
		})
	}
	for _, body := range []string{`"legacy\n"`, `["legacy","\n"]`} {
		data := `{"id":"a","title":"","created":"2026-09-01T00:00:00Z","updated":"2026-09-01T00:00:00Z","body":` + body + `}`
		n, err := draftnote.Decode([]byte(data), "012345")
		if err != nil || n.Body != "legacy\n" || n.Format != "plaintext" {
			t.Fatalf("mixed plaintext: %+v %v", n, err)
		}
	}
	for _, body := range []string{`null`, `[null]`, `["a",1]`, `{}`, `1`} {
		data := `{"id":"a","title":"","created":"2026-09-01T00:00:00Z","updated":"2026-09-01T00:00:00Z","body":` + body + `}`
		if n, err := draftnote.Decode([]byte(data), ""); err == nil || n.Body != "" {
			t.Fatalf("accepted malformed body %s: %+v %v", body, n, err)
		}
	}
}
