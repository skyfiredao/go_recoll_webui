package draftnote

import (
	"crypto/aes"
	"crypto/sha256"
	cryptosubtle "crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/tink-crypto/tink-go/v2/aead/subtle"
)

const MaxBodyBytes = 512 << 10

func Encode(n Note, pin string) ([]byte, error) {
	if n.Error != "" || !safeID.MatchString(n.ID) || !utf8.ValidString(n.Body) || len(n.Body) > MaxBodyBytes || (pin != "" && !safePIN.MatchString(pin)) {
		return nil, errors.New("invalid note or PIN")
	}
	if n.Format != "" && n.Format != "plaintext" && n.Format != "aes-gcm-siv-v1" {
		return nil, errors.New("unsupported note format")
	}
	if (n.Format == "aes-gcm-siv-v1" || len(n.raw["body_encryption_version"]) != 0) && pin == "" {
		return nil, errors.New("encrypted notes require a PIN")
	}
	wire := make(map[string]json.RawMessage, len(n.raw)+8)
	for k, v := range n.raw {
		wire[k] = v
	}
	set := func(k string, v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		wire[k] = b
		return nil
	}
	for k, v := range map[string]any{"id": n.ID, "title": n.Title, "tags": n.Tags, "created": n.Created, "updated": n.Updated} {
		if err := set(k, v); err != nil {
			return nil, err
		}
	}
	segments := bodySegments(normalizeBody(n.Body))
	if pin != "" {
		key := sha256.Sum256([]byte(pin))
		for i, segment := range segments {
			sealed, err := sealSegment(key[:], n.ID, segment)
			if err != nil {
				return nil, err
			}
			segments[i] = sealed
		}
		check, err := sealSegment(key[:], n.ID, "draftnote-key-check-v1")
		if err != nil {
			return nil, err
		}
		if err := set("body_encryption_version", 1); err != nil {
			return nil, err
		}
		if err := set("body_key_check", check); err != nil {
			return nil, err
		}
	}
	if err := set("body", segments); err != nil {
		return nil, err
	}
	return json.Marshal(wire)
}

func normalizeBody(body string) string {
	return strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n")
}

func bodySegments(body string) []string {
	segments := []string{}
	start, offset := 0, 0
	for _, line := range strings.SplitAfter(body, "\n") {
		offset += len(line)
		if strings.TrimSpace(line) == "" && offset < len(body) {
			segments = append(segments, body[start:offset])
			start = offset
		}
	}
	if start < len(body) {
		segments = append(segments, body[start:])
	}
	return segments
}

// Tink's AEAD API chooses a random nonce. The App requires the per-note nonce,
// so apply RFC 8452's KDF/tag/CTR construction with Tink's public POLYVAL.
func sealSegment(key []byte, id, plaintext string) (string, error) {
	master, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte("draftnote-segment-v1\x00" + id))
	nonce := digest[:12]
	var input, output [16]byte
	copy(input[4:], nonce)
	var derived [48]byte
	for i := uint32(0); i < 6; i++ {
		binary.LittleEndian.PutUint32(input[:4], i)
		master.Encrypt(output[:], input[:])
		copy(derived[i*8:(i+1)*8], output[:8])
	}
	polyval, err := subtle.NewPolyval(derived[:16])
	if err != nil {
		return "", err
	}
	aad := []byte("draftnote-note-segment-v1\x00")
	aad = binary.BigEndian.AppendUint64(aad, uint64(len(id)))
	aad = append(aad, id...)
	polyval.Update(aad)
	polyval.Update([]byte(plaintext))
	var lengths [16]byte
	binary.LittleEndian.PutUint64(lengths[:8], uint64(len(aad))*8)
	binary.LittleEndian.PutUint64(lengths[8:], uint64(len(plaintext))*8)
	polyval.Update(lengths[:])
	tagInput := polyval.Finish()
	cryptosubtle.XORBytes(tagInput[:], tagInput[:], nonce)
	tagInput[15] &= 0x7f
	block, err := aes.NewCipher(derived[16:])
	if err != nil {
		return "", err
	}
	var tag [16]byte
	block.Encrypt(tag[:], tagInput[:])
	counter := tag
	counter[15] |= 0x80
	ct := make([]byte, len(plaintext)+16)
	for offset := 0; offset < len(plaintext); offset += 16 {
		block.Encrypt(output[:], counter[:])
		n := len(plaintext) - offset
		if n > 16 {
			n = 16
		}
		cryptosubtle.XORBytes(ct[offset:offset+n], []byte(plaintext[offset:offset+n]), output[:n])
		binary.LittleEndian.PutUint32(counter[:4], binary.LittleEndian.Uint32(counter[:4])+1)
	}
	copy(ct[len(plaintext):], tag[:])
	return base64.StdEncoding.EncodeToString(ct), nil
}
