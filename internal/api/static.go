package api

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

// staticAsset is one embedded UI file, held in memory with a gzipped copy
// when compressing it is worthwhile.
type staticAsset struct {
	body        []byte
	gzipped     []byte // nil when the file is already compressed or gzip doesn't help
	contentType string
	etag        string // quoted content hash; the gzipped variant appends "-gz"
}

// staticHandler serves the embedded UI. Embedded files carry no modification
// time, so without this browsers would get no Last-Modified, ETag or
// Cache-Control and re-download the whole bundle on every visit.
//
//   - /assets/* are content-hashed by Vite, so they are cached for a year as immutable.
//   - Everything else (index.html, favicon) is revalidated on every load
//     (no-cache) against a content ETag, which costs a 304 when unchanged.
//   - Text files are gzipped once at startup and served gzipped when the
//     client accepts it.
type staticHandler struct {
	assets map[string]*staticAsset
}

// compressible lists the extensions worth gzipping. Fonts (woff2) and images
// are already compressed.
var compressible = map[string]bool{
	".js": true, ".mjs": true, ".css": true, ".html": true, ".svg": true,
	".json": true, ".txt": true, ".map": true, ".xml": true,
}

func newStaticHandler(staticFS fs.FS) (*staticHandler, error) {
	assets := map[string]*staticAsset{}
	err := fs.WalkDir(staticFS, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		body, err := fs.ReadFile(staticFS, name)
		if err != nil {
			return err
		}
		ext := strings.ToLower(path.Ext(name))
		contentType := mime.TypeByExtension(ext)
		if contentType == "" {
			contentType = http.DetectContentType(body)
		}
		sum := sha256.Sum256(body)
		asset := &staticAsset{body: body, contentType: contentType, etag: `"` + hex.EncodeToString(sum[:8]) + `"`}
		if compressible[ext] && len(body) > 512 {
			var buf bytes.Buffer
			zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			if _, err := zw.Write(body); err != nil {
				return err
			}
			if err := zw.Close(); err != nil {
				return err
			}
			if buf.Len() < len(body) {
				asset.gzipped = buf.Bytes()
			}
		}
		assets["/"+name] = asset
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &staticHandler{assets: assets}, nil
}

func (s *staticHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := path.Clean("/" + r.URL.Path)
	if strings.HasSuffix(name, "/") {
		name += "index.html"
	}
	asset, ok := s.assets[name]
	if !ok && name != "/index.html" {
		// A directory such as /assets resolves to its index.html, like http.FileServer.
		asset, ok = s.assets[strings.TrimSuffix(name, "/")+"/index.html"]
	}
	if !ok {
		http.NotFound(w, r)
		return
	}

	header := w.Header()
	header.Set("Content-Type", asset.contentType)
	if strings.HasPrefix(asset.contentType, "text/html") {
		// Ticket text can come from anywhere, so the page loads images only
		// from Karya itself, never from an address written in a ticket.
		header.Set("Content-Security-Policy", "img-src 'self' blob: data:; media-src 'self'")
	}
	if strings.HasPrefix(name, "/assets/") {
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		header.Set("Cache-Control", "no-cache")
	}

	body, etag := asset.body, asset.etag
	if asset.gzipped != nil {
		header.Add("Vary", "Accept-Encoding")
		// Ranges over a compressed body are not worth supporting; ask for the plain one.
		if acceptsGzip(r) && r.Header.Get("Range") == "" {
			body, etag = asset.gzipped, strings.TrimSuffix(asset.etag, `"`)+`-gz"`
			header.Set("Content-Encoding", "gzip")
		}
	}
	header.Set("ETag", etag)
	// ServeContent handles HEAD, Range, If-None-Match (304) and Content-Length.
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
}

// acceptsGzip reports whether the request's Accept-Encoding allows gzip
// (and doesn't rule it out with q=0).
func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		coding = strings.ToLower(strings.TrimSpace(coding))
		if coding != "gzip" && coding != "*" {
			continue
		}
		q := strings.ReplaceAll(strings.ToLower(params), " ", "")
		return q != "q=0" && q != "q=0.0" && q != "q=0.00" && q != "q=0.000"
	}
	return false
}
