// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

// Command go_recoll_webui serves a recoll-backed search + browse UI over a
// directory tree of Markdown and Joplin-exported HTML files.
//
// It replaces the Python recoll-webui: search is executed via the recollq
// subprocess (no recoll Python bindings), pages are rendered by goldmark (.md)
// or an HTML body extractor (Joplin .html), and search previews highlight the
// query terms with plain case-insensitive matching.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go_recoll_webui/internal/joplin"
	"go_recoll_webui/internal/recoll"
	"go_recoll_webui/internal/server"
)

func main() {
	var (
		addr            = flag.String("addr", "127.0.0.1:8080", "listen address")
		topDir          = flag.String("topdir", "", "wiki root directory (required unless -joplindb is set)")
		confDir         = flag.String("confdir", "", "recoll config dir (default: $RECOLL_CONFDIR or ~/.recoll)")
		perPage         = flag.Int("perpage", 25, "search results per page")
		recollq         = flag.String("recollq", "recollq", "path to recollq binary")
		joplinDB        = flag.String("joplindb", "", "path to a Joplin SQLite database; enables serving note bodies from it")
		dataDir         = flag.String("data-dir", "", "application data root for server settings, dictionary and Git cache")
		catalogInterval = flag.Duration("catalog-interval", time.Minute, "published document catalog refresh interval")
	)
	flag.Parse()
	if *catalogInterval <= 0 {
		log.Fatal("-catalog-interval must be positive")
	}

	if *topDir == "" && *joplinDB == "" {
		log.Fatal("-topdir is required (or provide -joplindb)")
	}
	if *topDir != "" {
		if info, err := os.Stat(*topDir); err != nil || !info.IsDir() {
			log.Fatalf("-topdir %q is not a directory: %v", *topDir, err)
		}
	}

	var jdb *joplin.DB
	if *joplinDB != "" {
		var err error
		jdb, err = joplin.Open(*joplinDB)
		if err != nil {
			log.Fatalf("open joplin db: %v", err)
		}
		defer jdb.Close()
		log.Printf("joplin mode: serving note bodies from %s", *joplinDB)
	}

	client := &recoll.Client{Bin: *recollq, ConfDir: *confDir}

	// In pure Joplin mode without a topdir, use a harmless empty dir for the
	// file-serving paths (they simply won't match anything).
	serveTop := *topDir
	if serveTop == "" {
		serveTop = os.TempDir()
	}

	srv, err := server.New(server.Config{
		DataDir:            *dataDir,
		CatalogInterval:    *catalogInterval,
		DisableFileCatalog: *topDir == "",
		TopDir:             serveTop,
		Recoll:             client,
		PerPage:            *perPage,
		ConfDir:            *confDir,
		Joplin:             jdb,
	})
	if err != nil {
		log.Fatalf("init server: %v", err)
	}
	defer func() {
		if err := srv.Close(); err != nil {
			log.Printf("close server resources: %v", err)
		}
	}()

	httpServer := &http.Server{Addr: *addr, Handler: srv.Routes()}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()

	log.Printf("go_recoll_webui listening on http://%s", *addr)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
