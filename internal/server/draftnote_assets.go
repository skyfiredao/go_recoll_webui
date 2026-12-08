package server

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:assets/draftnote
var draftnoteAssetFiles embed.FS

func draftnoteAssetsEnabled() bool {
	_, errDraft := fs.Stat(draftnoteAssetFiles, "assets/draftnote/draftnote.js")
	_, errWiki := fs.Stat(draftnoteAssetFiles, "assets/draftnote/wiki.js")
	return errDraft == nil && errWiki == nil
}

func draftnoteAssets() http.Handler {
	assets, err := fs.Sub(draftnoteAssetFiles, "assets/draftnote")
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "Draftnote assets unavailable", http.StatusInternalServerError)
		})
	}
	files := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(path.Base(r.URL.Path), ".") || strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		files.ServeHTTP(w, r)
	})
}
