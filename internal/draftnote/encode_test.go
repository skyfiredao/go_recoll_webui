package draftnote_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"go_recoll_webui/internal/draftnote"
)

func TestEncodeBlockBoundariesUseIndependentDecoder(t *testing.T) {
	for _, id := range []string{"a", strings.Repeat("n", 127)} {
		for _, size := range []int{0, 1, 15, 16, 17, 32, 257, 512 << 10} {
			t.Run(fmt.Sprintf("id%d/body%d", len(id), size), func(t *testing.T) {
				body := strings.Repeat("x", size)
				data, err := json.Marshal(map[string]any{"id": id, "title": "fixture", "tags": []string{}, "created": "2026-09-01T00:00:00Z", "updated": "2026-09-01T00:00:00Z", "body": body})
				if err != nil {
					t.Fatal(err)
				}
				n, err := draftnote.Decode(data, "")
				if err != nil {
					t.Fatal(err)
				}
				wire, err := draftnote.Encode(n, "012345")
				if err != nil {
					t.Fatal(err)
				}
				decoded, err := draftnote.Decode(wire, "012345")
				if err != nil || decoded.Body != body {
					t.Fatalf("encrypted compatibility roundtrip: body size=%d err=%v", len(decoded.Body), err)
				}
			})
		}
	}
}

func TestEncodeRustFixture(t *testing.T) {
	n, err := draftnote.Decode([]byte(fixture), "012345")
	if err != nil {
		t.Fatal(err)
	}
	wire, err := draftnote.Encode(n, "012345")
	if err != nil {
		t.Fatal(err)
	}
	var got, want map[string]json.RawMessage
	if err := json.Unmarshal(wire, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(fixture), &want); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"body", "body_encryption_version", "body_key_check"} {
		if string(got[key]) != string(want[key]) {
			t.Fatalf("%s: %s, want %s", key, got[key], want[key])
		}
	}
	if strings.Contains(string(wire), "first paragraph") {
		t.Fatal("plaintext in encrypted wire")
	}
}

func TestEncodePreservesMetadataAndRejectsDowngrade(t *testing.T) {
	data := `{"id":"note-a","title":"old","tags":null,"created":"2026-09-01T00:00:00Z","updated":"2026-09-01T00:00:00Z","body":"old","pinned":true,"trashed_at":"2026-09-02T00:00:00Z","filetype":"json","future":{"value":123456789012345678901234567890}}`
	n, err := draftnote.Decode([]byte(data), "")
	if err != nil {
		t.Fatal(err)
	}
	n.Body = "one\r\n \r\ntwo\r"
	n.Title = "new"
	n.Tags = []string{"tag"}
	wire, err := draftnote.Encode(n, "")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(wire, &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"pinned": "true", "trashed_at": `"2026-09-02T00:00:00Z"`, "filetype": `"json"`, "future": `{"value":123456789012345678901234567890}`, "body": `["one\n \n","two\n"]`} {
		if string(got[key]) != want {
			t.Fatalf("%s: %s, want %s", key, got[key], want)
		}
	}
	n, err = draftnote.Decode([]byte(fixture), "012345")
	if err != nil {
		t.Fatal(err)
	}
	n.Format = "plaintext"
	if _, err := draftnote.Encode(n, ""); err == nil {
		t.Fatal("allowed encrypted raw metadata downgrade")
	}
}
