package draftnote

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tink-crypto/tink-go/v2/aead/subtle"
)

type Note struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Filetype string   `json:"filetype"`
	Tags     []string `json:"tags"`
	Created  string   `json:"created"`
	Updated  string   `json:"updated"`
	Trashed  bool     `json:"trashed"`
	Format   string   `json:"format"`
	Error    string   `json:"error"`
	Blob     string   `json:"-"`
	Source   string   `json:"-"`
	raw      map[string]json.RawMessage
}

var safeID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var safePIN = regexp.MustCompile(`^[0-9]{6}$`)

func Decode(data []byte, pin string) (Note, error) {
	var n Note
	fail := func(message string) (Note, error) {
		n.Body = ""
		n.Error = message
		return n, errors.New(message)
	}
	if pin != "" && !safePIN.MatchString(pin) {
		return fail("PIN must be exactly six ASCII digits or empty")
	}
	var wire struct {
		ID       *string         `json:"id"`
		Title    *string         `json:"title"`
		Created  *string         `json:"created"`
		Updated  *string         `json:"updated"`
		Tags     []string        `json:"tags"`
		Filetype string          `json:"filetype"`
		Trashed  bool            `json:"trashed"`
		Body     json.RawMessage `json:"body"`
		Version  json.RawMessage `json:"body_encryption_version"`
		Check    string          `json:"body_key_check"`
	}
	if !utf8.Valid(data) || json.Unmarshal(data, &wire) != nil {
		return fail("invalid note JSON")
	}
	if err := json.Unmarshal(data, &n.raw); err != nil {
		return fail("invalid note JSON")
	}
	if wire.ID != nil {
		n.ID = *wire.ID
	}
	if wire.Title != nil {
		n.Title = *wire.Title
	}
	if wire.Created != nil {
		n.Created = *wire.Created
	}
	if wire.Updated != nil {
		n.Updated = *wire.Updated
	}
	n.Tags, n.Filetype, n.Trashed = wire.Tags, wire.Filetype, wire.Trashed
	if n.Tags == nil {
		n.Tags = []string{}
	}
	if wire.ID == nil || !safeID.MatchString(n.ID) || wire.Title == nil || wire.Created == nil || wire.Updated == nil {
		return fail("missing or invalid required note metadata")
	}
	if _, err := time.Parse(time.RFC3339Nano, n.Created); err != nil {
		return fail("invalid created timestamp")
	}
	if _, err := time.Parse(time.RFC3339Nano, n.Updated); err != nil {
		return fail("invalid updated timestamp")
	}
	var segments []string
	if len(wire.Version) == 0 {
		n.Format = "plaintext"
		var body string
		if len(wire.Body) > 0 && wire.Body[0] == '"' && json.Unmarshal(wire.Body, &body) == nil {
			n.Body = body
			return n, nil
		}
		if len(wire.Body) == 0 || wire.Body[0] != '[' || json.Unmarshal(wire.Body, &segments) != nil {
			return fail("invalid plaintext body")
		}
		for _, segment := range rawSegments(wire.Body) {
			if string(segment) == "null" {
				return fail("invalid plaintext segment")
			}
		}
		n.Body = strings.Join(segments, "")
		return n, nil
	}
	n.Format = "aes-gcm-siv-v1"
	var version int
	if json.Unmarshal(wire.Version, &version) != nil || version != 1 {
		n.Format = "unsupported"
		return fail("unsupported encrypted note version")
	}
	if pin == "" {
		return fail("note is encrypted but no PIN is configured")
	}
	if len(wire.Body) == 0 || wire.Body[0] != '[' || json.Unmarshal(wire.Body, &segments) != nil {
		return fail("invalid encrypted body")
	}
	key := sha256.Sum256([]byte(pin))
	cipher, err := subtle.NewAESGCMSIV(key[:])
	if err != nil {
		return fail("cannot initialize note cipher")
	}
	nonce, aad := noteNonceAndAAD(n.ID)
	open := func(blob string) (string, error) {
		ct, err := base64.StdEncoding.Strict().DecodeString(blob)
		if err != nil || len(ct) < 16 {
			return "", errors.New("invalid encrypted segment")
		}
		input := append(append([]byte{}, nonce[:]...), ct...)
		pt, err := cipher.Decrypt(input, aad)
		if err != nil || !utf8.Valid(pt) {
			return "", errors.New("incorrect PIN or corrupted encrypted note")
		}
		return string(pt), nil
	}
	check, err := open(wire.Check)
	if err != nil || check != "draftnote-key-check-v1" {
		return fail("incorrect PIN or corrupted key check")
	}
	var body strings.Builder
	for _, segment := range segments {
		plain, err := open(segment)
		if err != nil {
			return fail(err.Error())
		}
		body.WriteString(plain)
	}
	n.Body = body.String()
	return n, nil
}

func noteNonceAndAAD(id string) ([12]byte, []byte) {
	digest := sha256.Sum256([]byte("draftnote-segment-v1\x00" + id))
	var nonce [12]byte
	copy(nonce[:], digest[:12])
	aad := []byte("draftnote-note-segment-v1\x00")
	aad = binary.BigEndian.AppendUint64(aad, uint64(len(id)))
	aad = append(aad, id...)
	return nonce, aad
}

func rawSegments(body json.RawMessage) []json.RawMessage {
	var parts []json.RawMessage
	if err := json.Unmarshal(body, &parts); err != nil {
		return nil
	}
	return parts
}
