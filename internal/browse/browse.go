// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

// Package browse builds the directory-tree navigation and directory listings
// for the wiki, over a read-only file tree of Markdown and HTML files.
package browse

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// servedExt reports whether a file should appear in the wiki (md/html only).
func servedExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".html", ".htm":
		return true
	}
	return false
}

// hidden reports whether an entry should be skipped (dotfiles and names
// starting with "_", matching common markdown-server conventions).
func hidden(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// Node is one entry in the directory tree.
type Node struct {
	Name     string // display name (base name)
	RelPath  string // path relative to the wiki root, using "/" separators
	IsDir    bool
	Children []*Node // populated for directories
}

// Tree walks root and returns the full directory tree (dirs + served files),
// sorted with directories first, then files, both alphabetically. Hidden
// entries are skipped. Directories with no served descendants are pruned.
func Tree(root string) (*Node, error) {
	n, err := buildNode(root, "", true)
	if err != nil {
		return nil, err
	}
	if n == nil {
		n = &Node{Name: "", RelPath: "", IsDir: true}
	}
	return n, nil
}

func buildNode(root, rel string, isRoot bool) (*Node, error) {
	full := root
	if rel != "" {
		full = filepath.Join(root, filepath.FromSlash(rel))
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return nil, err
	}

	node := &Node{
		Name:    path.Base(rel),
		RelPath: rel,
		IsDir:   true,
	}
	if isRoot {
		node.Name = ""
	}

	var dirs, files []*Node
	for _, e := range entries {
		name := e.Name()
		if hidden(name) {
			continue
		}
		childRel := name
		if rel != "" {
			childRel = rel + "/" + name
		}
		if e.IsDir() {
			child, err := buildNode(root, childRel, false)
			if err != nil {
				continue
			}
			// Prune empty directories (no served descendants).
			if child != nil && len(child.Children) > 0 {
				dirs = append(dirs, child)
			}
			continue
		}
		if servedExt(name) {
			files = append(files, &Node{Name: name, RelPath: childRel, IsDir: false})
		}
	}

	sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name < dirs[j].Name })
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	node.Children = append(dirs, files...)
	return node, nil
}

// Entry is one row in a directory listing.
type Entry struct {
	Name    string
	RelPath string
	IsDir   bool
}

// List returns the immediate children of the directory at rel (relative to
// root). rel "" lists the root. Hidden entries and non-served files are
// skipped; directories are listed regardless of depth.
func List(root, rel string) ([]Entry, error) {
	full := root
	if rel != "" {
		full = filepath.Join(root, filepath.FromSlash(rel))
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return nil, err
	}
	var dirs, files []Entry
	for _, e := range entries {
		name := e.Name()
		if hidden(name) {
			continue
		}
		childRel := name
		if rel != "" {
			childRel = rel + "/" + name
		}
		if e.IsDir() {
			dirs = append(dirs, Entry{Name: name, RelPath: childRel, IsDir: true})
			continue
		}
		if servedExt(name) {
			files = append(files, Entry{Name: name, RelPath: childRel, IsDir: false})
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name < dirs[j].Name })
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return append(dirs, files...), nil
}

// Breadcrumb is one segment of a path breadcrumb trail.
type Breadcrumb struct {
	Name    string
	RelPath string
}

// Breadcrumbs splits rel into cumulative breadcrumb segments (excluding the
// implicit root, which the template renders separately).
func Breadcrumbs(rel string) []Breadcrumb {
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return nil
	}
	parts := strings.Split(rel, "/")
	var out []Breadcrumb
	acc := ""
	for _, p := range parts {
		if acc == "" {
			acc = p
		} else {
			acc = acc + "/" + p
		}
		out = append(out, Breadcrumb{Name: p, RelPath: acc})
	}
	return out
}
