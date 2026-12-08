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

func ServedExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".html", ".htm":
		return true
	}
	return false
}

func Hidden(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// Node is one entry in the directory tree.
type Node struct {
	Name     string // display name (base name)
	RelPath  string // path relative to the wiki root, using "/" separators
	IsDir    bool
	Loaded   bool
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

func readEntries(root, rel string) (dirs, files []Entry, err error) {
	full := root
	if rel != "" {
		full = filepath.Join(root, filepath.FromSlash(rel))
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		name := e.Name()
		if Hidden(name) {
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
		if ServedExt(name) {
			files = append(files, Entry{Name: name, RelPath: childRel, IsDir: false})
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name < dirs[j].Name })
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return dirs, files, nil
}

func buildNode(root, rel string, isRoot bool) (*Node, error) {
	dirEntries, fileEntries, err := readEntries(root, rel)
	if err != nil {
		return nil, err
	}

	node := &Node{
		Name:    path.Base(rel),
		RelPath: rel,
		IsDir:   true,
		Loaded:  true,
	}
	if isRoot {
		node.Name = ""
	}

	for _, d := range dirEntries {
		child, err := buildNode(root, d.RelPath, false)
		if err != nil {
			continue
		}
		if child != nil && len(child.Children) > 0 {
			node.Children = append(node.Children, child)
		}
	}
	for _, f := range fileEntries {
		node.Children = append(node.Children, &Node{Name: f.Name, RelPath: f.RelPath, IsDir: false})
	}
	return node, nil
}

type Entry struct {
	Name    string
	RelPath string
	IsDir   bool
}

func List(root, rel string) ([]Entry, error) {
	dirs, files, err := readEntries(root, rel)
	if err != nil {
		return nil, err
	}
	return append(dirs, files...), nil
}

func Children(root, rel string) (*Node, error) {
	dirs, files, err := readEntries(root, rel)
	if err != nil {
		return nil, err
	}
	node := &Node{Name: path.Base(rel), RelPath: rel, IsDir: true, Loaded: true}
	if rel == "" {
		node.Name = ""
	}
	for _, d := range dirs {
		node.Children = append(node.Children, &Node{Name: d.Name, RelPath: d.RelPath, IsDir: true})
	}
	for _, f := range files {
		node.Children = append(node.Children, &Node{Name: f.Name, RelPath: f.RelPath, IsDir: false})
	}
	return node, nil
}

func ShallowTree(root, activeDir string) (*Node, error) {
	top, err := Children(root, "")
	if err != nil {
		return nil, err
	}
	activeDir = strings.Trim(filepath.ToSlash(activeDir), "/")
	if activeDir == "" || activeDir == "." {
		return top, nil
	}
	cur := top
	acc := ""
	for _, seg := range strings.Split(activeDir, "/") {
		if seg == "" || seg == "." || seg == ".." {
			break
		}
		if acc == "" {
			acc = seg
		} else {
			acc = acc + "/" + seg
		}
		var next *Node
		for _, c := range cur.Children {
			if c.IsDir && c.RelPath == acc {
				next = c
				break
			}
		}
		if next == nil {
			break
		}
		expanded, err := Children(root, acc)
		if err != nil {
			break
		}
		next.Children = expanded.Children
		next.Loaded = true
		cur = next
	}
	return top, nil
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
