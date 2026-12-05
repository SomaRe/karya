package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestStaticCachingAndCompression(t *testing.T) {
	js := strings.Repeat("console.log('karya');\n", 200)
	index := `<!doctype html><html><head><script type="module" src="/assets/index-abc.js"></script></head><body>` + strings.Repeat("<p>Karya</p>", 100) + `</body></html>`
	font := string(bytes.Repeat([]byte{0x77, 0x4f, 0x46, 0x32}, 300))
	h, err := newStaticHandler(fstest.MapFS{
		"index.html":               {Data: []byte(index)},
		"favicon.svg":              {Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)},
		"assets/index-abc.js":      {Data: []byte(js)},
		"assets/inter-latin.woff2": {Data: []byte(font)},
	})
	if err != nil {
		t.Fatal(err)
	}

	get := func(target string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Hashed assets: immutable for a year, gzipped when accepted.
	rec := get("/assets/index-abc.js", map[string]string{"Accept-Encoding": "gzip, deflate, br"})
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("js = %d, Cache-Control %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	if rec.Header().Get("Content-Encoding") != "gzip" || rec.Header().Get("Vary") != "Accept-Encoding" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") {
		t.Fatalf("js headers = %v", rec.Header())
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(zr)
	if string(plain) != js {
		t.Fatal("gzipped body does not decompress to the file")
	}

	// No gzip without Accept-Encoding, or when refused with q=0.
	for _, accept := range []string{"", "identity", "gzip;q=0"} {
		rec = get("/assets/index-abc.js", map[string]string{"Accept-Encoding": accept})
		if rec.Header().Get("Content-Encoding") != "" || rec.Body.String() != js {
			t.Fatalf("Accept-Encoding %q got encoding %q", accept, rec.Header().Get("Content-Encoding"))
		}
	}

	// index.html: revalidated every time, 304 on a matching ETag (per encoding).
	rec = get("/", map[string]string{"Accept-Encoding": "gzip"})
	etag := rec.Header().Get("ETag")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-cache" || etag == "" || rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("index = %d %v", rec.Code, rec.Header())
	}
	rec = get("/", map[string]string{"Accept-Encoding": "gzip", "If-None-Match": etag})
	if rec.Code != http.StatusNotModified {
		t.Fatalf("revalidation = %d, want 304", rec.Code)
	}
	rec = get("/", map[string]string{"If-None-Match": etag})
	if rec.Code != http.StatusOK || rec.Body.String() != index {
		t.Fatalf("plain request with the gzip ETag = %d", rec.Code)
	}

	// Fonts are already compressed: cached, never gzipped. Small files aren't gzipped either.
	rec = get("/assets/inter-latin.woff2", map[string]string{"Accept-Encoding": "gzip"})
	if rec.Header().Get("Content-Encoding") != "" || rec.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" || rec.Body.String() != font {
		t.Fatalf("woff2 headers = %v", rec.Header())
	}
	rec = get("/favicon.svg", map[string]string{"Accept-Encoding": "gzip"})
	if rec.Header().Get("Content-Encoding") != "" || rec.Header().Get("Cache-Control") != "no-cache" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "image/svg+xml") {
		t.Fatalf("favicon headers = %v", rec.Header())
	}

	// Range requests get the plain body.
	rec = get("/assets/index-abc.js", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-9"})
	if rec.Code != http.StatusPartialContent || rec.Body.String() != js[:10] || rec.Header().Get("Content-Encoding") != "" {
		t.Fatalf("range = %d %q", rec.Code, rec.Body.String())
	}

	// HEAD has headers and no body; unknown paths and directories 404; writes are refused.
	req := httptest.NewRequest(http.MethodHead, "/assets/index-abc.js", nil)
	head := httptest.NewRecorder()
	h.ServeHTTP(head, req)
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") == "" {
		t.Fatalf("HEAD = %d, %d bytes", head.Code, head.Body.Len())
	}
	for _, target := range []string{"/missing.js", "/assets/", "/assets", "/../karya.db"} {
		if rec = get(target, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("%s = %d, want 404", target, rec.Code)
		}
	}
	post := httptest.NewRecorder()
	h.ServeHTTP(post, httptest.NewRequest(http.MethodPost, "/", nil))
	if post.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST / = %d", post.Code)
	}
}
