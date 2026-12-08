// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

package browse

import (
	"os"
	"path/filepath"
	"testing"
)

func setupTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mk := func(p string) {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("a.md")
	mk("b.html")
	mk("ignore.txt") // wrong extension
	mk("_hidden.md") // hidden
	mk("sub/c.md")   // nested served file
	mk("sub/deep/d.md")
	mk("empty/.keep") // dir with only a hidden file -> pruned from tree
	return root
}

func TestTreePrunesAndSorts(t *testing.T) {
	root := setupTree(t)
	tree, err := Tree(root)
	if err != nil {
		t.Fatal(err)
	}
	// Top level: dirs first (sub), then files (a.md, b.html). "empty" pruned,
	// "ignore.txt" and "_hidden.md" excluded.
	var names []string
	for _, c := range tree.Children {
		names = append(names, c.Name)
	}
	want := []string{"sub", "a.md", "b.html"}
	if len(names) != len(want) {
		t.Fatalf("top-level children = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Errorf("child[%d] = %q, want %q (full: %v)", i, names[i], want[i], names)
		}
	}
	// "sub" should contain deep/ and c.md.
	sub := tree.Children[0]
	if sub.Name != "sub" || len(sub.Children) != 2 {
		t.Fatalf("sub children = %+v", sub.Children)
	}
}

func TestListRootAndSubdir(t *testing.T) {
	root := setupTree(t)
	entries, err := List(root, "")
	if err != nil {
		t.Fatal(err)
	}
	// Root list: dirs (empty, sub) then files (a.md, b.html). Note List does
	// NOT prune empty dirs (only Tree does).
	if len(entries) < 3 {
		t.Fatalf("root entries too few: %+v", entries)
	}
	if !entries[0].IsDir {
		t.Errorf("first entry should be a dir, got %+v", entries[0])
	}

	sub, err := List(root, "sub")
	if err != nil {
		t.Fatal(err)
	}
	// sub has deep/ and c.md
	var got []string
	for _, e := range sub {
		got = append(got, e.Name)
	}
	if len(got) != 2 || got[0] != "deep" || got[1] != "c.md" {
		t.Errorf("sub list = %v, want [deep c.md]", got)
	}
}

func TestBreadcrumbs(t *testing.T) {
	if bc := Breadcrumbs(""); bc != nil {
		t.Errorf("empty rel should give nil, got %v", bc)
	}
	bc := Breadcrumbs("a/b/c")
	if len(bc) != 3 {
		t.Fatalf("got %d crumbs, want 3", len(bc))
	}
	if bc[0].RelPath != "a" || bc[1].RelPath != "a/b" || bc[2].RelPath != "a/b/c" {
		t.Errorf("cumulative paths wrong: %+v", bc)
	}
	if bc[2].Name != "c" {
		t.Errorf("last crumb name = %q, want c", bc[2].Name)
	}
}

func TestShallowTreeAndChildren(t *testing.T) {
	root := setupTree(t)
	tree, err := ShallowTree(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if !tree.Loaded {
		t.Fatal("root must be Loaded")
	}
	for _, c := range tree.Children {
		if c.IsDir && (c.Loaded || len(c.Children) != 0) {
			t.Errorf("subdir %q must start unloaded: %+v", c.RelPath, c)
		}
	}

	expanded, err := ShallowTree(root, "sub/deep")
	if err != nil {
		t.Fatal(err)
	}
	var sub *Node
	for _, c := range expanded.Children {
		if c.RelPath == "sub" {
			sub = c
		}
	}
	if sub == nil || !sub.Loaded {
		t.Fatalf("ancestor sub must be loaded: %+v", sub)
	}
	var deep *Node
	for _, c := range sub.Children {
		if c.RelPath == "sub/deep" {
			deep = c
		}
	}
	if deep == nil || !deep.Loaded || len(deep.Children) != 1 || deep.Children[0].RelPath != "sub/deep/d.md" {
		t.Fatalf("active dir sub/deep must be loaded with d.md: %+v", deep)
	}
}
