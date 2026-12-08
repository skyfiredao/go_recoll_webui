// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

// Package preview highlights query terms in plain text or rendered HTML.
package preview

import (
	"html"
	"io"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
)

// Result is a rendered preview.
type Result struct {
	HTML     string // HTML with <mark data-idx="N"> around text matches
	HitCount int    // number of highlighted hits
}

// Highlight escapes text and wraps every case-insensitive occurrence of any
// term in a <mark data-idx="N"> element (N is 0-based, in document order).
// Overlapping matches from different terms are merged so tags never nest.
func Highlight(text string, terms []string) Result {
	return highlight(text, terms, 0)
}

func HighlightHTML(fragment string, terms []string) (Result, error) {
	tokens := xhtml.NewTokenizer(strings.NewReader(fragment))
	var b strings.Builder
	count := 0
	excluded := ""
	for {
		kind := tokens.Next()
		switch kind {
		case xhtml.ErrorToken:
			if err := tokens.Err(); err != io.EOF {
				return Result{}, err
			}
			return Result{HTML: b.String(), HitCount: count}, nil
		case xhtml.TextToken:
			if excluded != "" {
				b.Write(tokens.Raw())
				continue
			}
			result := highlight(tokens.Token().Data, terms, count)
			b.WriteString(result.HTML)
			count += result.HitCount
		case xhtml.StartTagToken, xhtml.EndTagToken:
			raw := string(tokens.Raw())
			tag := tokens.Token().Data
			if kind == xhtml.StartTagToken {
				switch tag {
				case "script", "style", "textarea", "title":
					excluded = tag
				}
			} else if tag == excluded {
				excluded = ""
			}
			b.WriteString(raw)
		default:
			b.Write(tokens.Raw())
		}
	}
}

func highlight(text string, terms []string, first int) Result {
	spans := findSpans(text, terms)
	if len(spans) == 0 {
		return Result{HTML: html.EscapeString(text), HitCount: 0}
	}

	var b strings.Builder
	last := 0
	idx := 0
	for _, s := range spans {
		if s.start < last { // defensive: skip any span left overlapping after merge
			continue
		}
		b.WriteString(html.EscapeString(text[last:s.start]))
		b.WriteString(`<mark data-idx="`)
		b.WriteString(itoa(first + idx))
		b.WriteString(`">`)
		b.WriteString(html.EscapeString(text[s.start:s.end]))
		b.WriteString(`</mark>`)
		last = s.end
		idx++
	}
	b.WriteString(html.EscapeString(text[last:]))
	return Result{HTML: b.String(), HitCount: idx}
}

type span struct{ start, end int }

// findSpans locates all match spans (byte offsets into the ORIGINAL text) for
// all terms, sorted and merged so no two spans overlap.
//
// Case-insensitivity is done by folding both text and terms to lowercase, but
// strings.ToLower can change byte length (e.g. U+212A KELVIN SIGN -> "k"), so a
// naive byte offset from the folded text cannot be applied to the original.
// We therefore fold the text rune by rune while recording, for every byte of
// the folded string, the corresponding byte offset in the original. Matches
// found in the folded string are mapped back through this table, guaranteeing
// spans always fall on original rune boundaries.
func findSpans(text string, terms []string) []span {
	lowerText, origOffset := foldWithOffsets(text)

	var spans []span
	for _, term := range terms {
		term = strings.TrimSpace(term)
		if term == "" {
			continue
		}
		lt := strings.ToLower(term)
		from := 0
		for {
			i := strings.Index(lowerText[from:], lt)
			if i < 0 {
				break
			}
			fStart := from + i
			fEnd := fStart + len(lt)
			// Map folded byte offsets back to original byte offsets. origOffset
			// has len(lowerText)+1 entries; index fEnd is valid (end sentinel).
			spans = append(spans, span{origOffset[fStart], origOffset[fEnd]})
			from = fEnd
		}
	}
	if len(spans) <= 1 {
		return spans
	}
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].start != spans[j].start {
			return spans[i].start < spans[j].start
		}
		return spans[i].end > spans[j].end
	})
	// Merge overlaps.
	merged := spans[:0]
	cur := spans[0]
	for _, s := range spans[1:] {
		if s.start <= cur.end {
			if s.end > cur.end {
				cur.end = s.end
			}
			continue
		}
		merged = append(merged, cur)
		cur = s
	}
	merged = append(merged, cur)
	return merged
}

// foldWithOffsets lowercases text rune by rune and returns the folded string
// together with a table mapping each byte offset in the folded string (plus a
// final sentinel) back to the corresponding byte offset in the original text.
// This lets matches found in the folded string be sliced out of the original
// without ever splitting a multi-byte rune, even when lowercasing changes a
// rune's byte length.
func foldWithOffsets(text string) (string, []int) {
	var b strings.Builder
	b.Grow(len(text))
	origOffset := make([]int, 0, len(text)+1)
	for i, r := range text {
		lr := unicode.ToLower(r)
		var buf [utf8.UTFMax]byte
		n := utf8.EncodeRune(buf[:], lr)
		for k := 0; k < n; k++ {
			origOffset = append(origOffset, i)
		}
		b.Write(buf[:n])
	}
	origOffset = append(origOffset, len(text)) // sentinel: folded-end -> original-end
	return b.String(), origOffset
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
