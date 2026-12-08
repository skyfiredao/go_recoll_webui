// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

package recoll

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// Result is one search hit, with the fields we request from recollq.
type Result struct {
	Filename string
	Title    string
	URL      string // file:// URL as stored by recoll
	Mtype    string
	Abstract string // recoll snippet (no highlight markup; recollq cannot emit it)
	Size     int64
	Author   string
	Mtime    int64  // document modification time (unix seconds)
	Ipath    string // embedded-document path (empty for standalone files)
	Collapse int    // number of duplicates collapsed into this result (-C)
}

// Path returns the local filesystem path decoded from the file:// URL, or ""
// if the URL is not a local file.
func (r Result) Path() string {
	const p = "file://"
	if strings.HasPrefix(r.URL, p) {
		return r.URL[len(p):]
	}
	return ""
}

// SearchResponse is the outcome of one query.
type SearchResponse struct {
	Query   string   // the recoll query string that was executed
	Total   int      // estimated total matches (recoll lower-bound estimate)
	Results []Result // the current page slice
}

// fieldOrder is the exact -F field list; the output columns follow this order.
var fieldOrder = []string{"filename", "title", "url", "mtype", "fbytes", "author", "mtime", "ipath", "collapsecount", "abstract"}

// FieldNames returns the recoll fields the CSV export understands, for display
// as a hint in the settings UI.
func FieldNames() []string {
	return []string{"filename", "title", "author", "size", "time", "mtype", "url", "mtime", "abstract"}
}

// Options controls one search: paging, sorting, and filter clauses.
// Filters (Dir, After, Before) are folded into the recoll query language string.
type Options struct {
	First    int    // first result index (0-based)
	Count    int    // page size; 0 means no limit
	Sort     string // sort field: relevancyrating|mtime|url|filename|fbytes|author (empty = relevance)
	Desc     bool   // descending sort
	Dir      string // restrict to this subdirectory (relative name); empty = all
	After    string // date lower bound "YYYY-MM-DD"; empty = none
	Before   string // date upper bound "YYYY-MM-DD"; empty = none
	NoStem   bool   // disable stem expansion (-s "")
	Collapse bool   // collapse duplicate documents (-C)
}

// Client runs recollq as a subprocess. It holds no open handle to the index,
// so it is safe for concurrent use and unaffected by index rebuilds.
type Client struct {
	// Bin is the recollq executable (default "recollq" from PATH).
	Bin string
	// ConfDir, if set, is passed as -c; otherwise recoll uses its default
	// ($RECOLL_CONFDIR or ~/.recoll).
	ConfDir string
}

// New returns a Client using recollq from PATH and the default config dir.
func New() *Client { return &Client{Bin: "recollq"} }

func utf8Env() []string {
	return append(os.Environ(), "LANG=C.UTF-8", "LC_ALL=C.UTF-8")
}

// buildQueryString folds dir/date filters into the recoll query language,
// matching the webui.py query_to_recoll_string behavior.
func buildQueryString(query string, opt Options) string {
	qs := query
	if opt.After != "" || opt.Before != "" {
		qs += fmt.Sprintf(" date:%s/%s", opt.After, opt.Before)
	}
	if opt.Dir != "" && opt.Dir != "<all>" {
		qs += fmt.Sprintf(" dir:%q", opt.Dir)
	}
	return qs
}

// Search runs the query with the given options and returns the result slice.
func (c *Client) Search(ctx context.Context, query string, opt Options) (*SearchResponse, error) {
	resp, err := c.search(ctx, query, opt)
	if err != nil {
		return nil, err
	}
	// recollq only prints the grand total on the first page ("N results ...").
	// On later pages (non-zero offset) it prints "Printing at most N results
	// from first M", from which the true total cannot be recovered. When we
	// paged past the start and got that format, Total is left as -1; fetch the
	// authoritative total with a cheap count query at offset 0.
	if resp.Total < 0 {
		total, cerr := c.count(ctx, query, opt)
		if cerr == nil {
			resp.Total = total
		} else {
			resp.Total = 0
		}
	}
	return resp, nil
}

// count returns the grand total number of matches for the query (offset 0).
func (c *Client) count(ctx context.Context, query string, opt Options) (int, error) {
	bin := c.Bin
	if bin == "" {
		bin = "recollq"
	}
	args := []string{}
	if c.ConfDir != "" {
		args = append(args, "-c", c.ConfDir)
	}
	// -Q: print only the processed query and the result count, no result lines.
	args = append(args, "-Q")
	if opt.NoStem {
		args = append(args, "-s", "")
	}
	if opt.Collapse {
		args = append(args, "-C")
	}
	args = append(args, buildQueryString(query, opt))

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = utf8Env()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return 0, fmt.Errorf("recollq -Q: %w (stderr: %s)", err, strings.TrimSpace(stderr.String()))
	}
	sc := bufio.NewScanner(&stdout)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, ":") {
			continue
		}
		if n, ok := parseTotalLine(line); ok {
			return n, nil
		}
	}
	return 0, nil
}

// search runs one recollq -F query and parses the slice.
func (c *Client) search(ctx context.Context, query string, opt Options) (*SearchResponse, error) {
	bin := c.Bin
	if bin == "" {
		bin = "recollq"
	}

	args := []string{}
	if c.ConfDir != "" {
		args = append(args, "-c", c.ConfDir)
	}
	// -F output is the only format recoll guarantees to be fully parseable.
	args = append(args, "-F", strings.Join(fieldOrder, " "))
	// -n [first-]cnt selects the result slice.
	args = append(args, "-n", fmt.Sprintf("%d-%d", opt.First, opt.Count))
	if opt.Sort != "" && opt.Sort != "relevancyrating" {
		args = append(args, "-S", opt.Sort)
		if opt.Desc {
			args = append(args, "-D")
		}
	}
	if opt.NoStem {
		args = append(args, "-s", "")
	}
	if opt.Collapse {
		args = append(args, "-C")
	}
	args = append(args, buildQueryString(query, opt))

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = utf8Env()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("recollq: %w (stderr: %s)", err, strings.TrimSpace(stderr.String()))
	}

	return parseFOutput(&stdout)
}

// parseFOutput parses the -F stream. Layout (per recollq manual):
//
//	line 1: "Recoll query: <parsed query>"
//	line 2: "<N> results" (possibly "<N> results (printing ...)")
//	line 3..: one result per line, base64 fields separated by single spaces,
//	          in the order given to -F, with a trailing space.
func parseFOutput(r *bytes.Buffer) (*SearchResponse, error) {
	sc := bufio.NewScanner(r)
	// recoll abstracts can be long; raise the line cap well above the default 64KB.
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	resp := &SearchResponse{}
	lineNo := 0
	for sc.Scan() {
		line := sc.Text()
		// recollq mixes diagnostic lines beginning with ":" into stdout in some
		// build/log configurations; skip them defensively.
		if strings.HasPrefix(line, ":") {
			continue
		}
		lineNo++
		switch {
		case lineNo == 1:
			resp.Query = strings.TrimPrefix(line, "Recoll query: ")
		case lineNo == 2:
			if n, ok := parseTotalLine(line); ok {
				resp.Total = n
			} else {
				// Offset pages print "Printing at most N results from first M",
				// from which the true total is not recoverable. Signal unknown.
				resp.Total = -1
			}
		default:
			res, ok := parseResultLine(line)
			if ok {
				resp.Results = append(resp.Results, res)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading recollq output: %w", err)
	}
	return resp, nil
}

// parseTotalLine extracts the grand total from recollq's count line, which on
// the first page (or with -Q) has the form "<N> results ...". Returns false for
// the offset-page form "Printing at most N results from first M" (from which
// the true total cannot be derived).
func parseTotalLine(line string) (int, bool) {
	fields := strings.Fields(line)
	if len(fields) < 2 || fields[1] != "results" {
		return 0, false
	}
	n, err := strconv.Atoi(fields[0])
	if err != nil {
		return 0, false
	}
	return n, true
}

// parseResultLine decodes one base64-field result line into a Result.
// Empty fields are indicated by consecutive spaces; the field order is fieldOrder.
func parseResultLine(line string) (Result, bool) {
	// Trailing space per spec; split on single spaces preserves empties.
	line = strings.TrimRight(line, " \r")
	if line == "" {
		return Result{}, false
	}
	cols := strings.Split(line, " ")

	get := func(i int) string {
		if i >= len(cols) || cols[i] == "" {
			return ""
		}
		dec, err := base64.StdEncoding.DecodeString(cols[i])
		if err != nil {
			return ""
		}
		return string(dec)
	}

	var res Result
	for i, name := range fieldOrder {
		v := get(i)
		switch name {
		case "filename":
			res.Filename = v
		case "title":
			res.Title = v
		case "url":
			res.URL = v
		case "mtype":
			res.Mtype = v
		case "fbytes":
			if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
				res.Size = n
			}
		case "author":
			res.Author = v
		case "mtime":
			if n, err := strconv.ParseInt(strings.Trim(strings.TrimSpace(v), ","), 10, 64); err == nil {
				res.Mtime = n
			}
		case "ipath":
			res.Ipath = v
		case "collapsecount":
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				res.Collapse = n
			}
		case "abstract":
			res.Abstract = v
		}
	}
	// A line with no url is not a usable result.
	if res.URL == "" && res.Filename == "" {
		return Result{}, false
	}
	return res, true
}
