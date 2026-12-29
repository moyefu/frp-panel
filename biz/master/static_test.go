package master

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestHandleStaticFile(t *testing.T) {
	const indexHTML = "<!doctype html><title>SPA</title>"
	files := fstest.MapFS{
		"out/index.html":    {Data: []byte(indexHTML)},
		"out/assets/app.js": {Data: []byte("window.app = true")},
	}
	router := gin.New()
	HandleStaticFile(files, router)
	router.GET("/api/v2/test", func(c *gin.Context) { c.String(http.StatusOK, "api") })
	router.GET("/api/v2/agent/test/pty", func(c *gin.Context) { c.String(http.StatusServiceUnavailable, "agent offline") })
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/", indexHTML, 200},
		{"GET", "/settings/appearance", indexHTML, 200},
		{"GET", "/settings/appearance/", indexHTML, 200},
		{"GET", "/agent?id=example", indexHTML, 200},
		{"GET", "/assets/app.js", "window.app = true", 200},
		{"GET", "/api/v2/test", "api", 200},
		{"GET", "/api/v2/agent/test/pty", "agent offline", 503},
		{"GET", "/api", "404 page not found", 404},
		{"GET", "/api/v2/missing", "404 page not found", 404},
		{"GET", "/missing.js", "404 page not found", 404},
		{"GET", "/missing.css", "404 page not found", 404},
		{"GET", "/assets/missing", "404 page not found", 404},
		{"POST", "/", "404 page not found", 404},
		{"POST", "/index.html", "404 page not found", 404},
		{"POST", "/assets/app.js", "404 page not found", 404},
		{"POST", "/settings/appearance", "404 page not found", 404},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			require.Equal(t, tc.status, rec.Code)
			require.Equal(t, tc.body, rec.Body.String())
		})
	}
}

func gzipBytes(t *testing.T, raw []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	_, err := w.Write(raw)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return buf.Bytes()
}

func gunzipBytes(t *testing.T, gz []byte) []byte {
	t.Helper()
	r, err := gzip.NewReader(bytes.NewReader(gz))
	require.NoError(t, err)
	defer r.Close()
	out, err := io.ReadAll(r)
	require.NoError(t, err)
	return out
}

func TestHandleStaticFilePrecompressedGzip(t *testing.T) {
	const indexHTML = "<!doctype html><title>SPA</title>"
	const appJS = "window.app = true;"
	const styleCSS = "body { color: black; }"
	fontRaw := []byte("wOF2fakefontbytes")

	files := fstest.MapFS{
		"out/index.html.gz":       {Data: gzipBytes(t, []byte(indexHTML))},
		"out/assets/app.js.gz":    {Data: gzipBytes(t, []byte(appJS))},
		"out/assets/style.css.gz": {Data: gzipBytes(t, []byte(styleCSS))},
		"out/assets/font.woff2":   {Data: fontRaw},
	}
	router := gin.New()
	HandleStaticFile(files, router)

	t.Run("accepts gzip serves compressed bytes", func(t *testing.T) {
		for _, tc := range []struct {
			path, wantCT, wantBody string
		}{
			{"/", "text/html; charset=utf-8", indexHTML},
			{"/settings/appearance", "text/html; charset=utf-8", indexHTML},
			{"/assets/app.js", "text/javascript; charset=utf-8", appJS},
			{"/assets/style.css", "text/css; charset=utf-8", styleCSS},
		} {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.Header.Set("Accept-Encoding", "br, gzip")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code, tc.path)
			require.Equal(t, "gzip", rec.Header().Get("Content-Encoding"), tc.path)
			require.Equal(t, "Accept-Encoding", rec.Header().Get("Vary"), tc.path)
			require.Equal(t, tc.wantCT, rec.Header().Get("Content-Type"), tc.path)
			require.Equal(t, tc.wantBody, string(gunzipBytes(t, rec.Body.Bytes())), tc.path)
		}
	})

	t.Run("without gzip or gzip q=0 serves decompressed", func(t *testing.T) {
		for _, enc := range []string{"", "gzip;q=0", "deflate, gzip;q=0.0"} {
			for _, tc := range []struct {
				path, wantBody string
			}{
				{"/settings/appearance", indexHTML},
				{"/assets/app.js", appJS},
			} {
				req := httptest.NewRequest(http.MethodGet, tc.path, nil)
				if enc != "" {
					req.Header.Set("Accept-Encoding", enc)
				}
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				require.Equal(t, http.StatusOK, rec.Code, enc+" "+tc.path)
				require.Empty(t, rec.Header().Get("Content-Encoding"), enc+" "+tc.path)
				require.Equal(t, "Accept-Encoding", rec.Header().Get("Vary"), enc+" "+tc.path)
				require.Equal(t, tc.wantBody, rec.Body.String(), enc+" "+tc.path)
			}
		}
	})

	t.Run("raw woff2 served uncompressed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/assets/font.woff2", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Empty(t, rec.Header().Get("Content-Encoding"))
		require.Equal(t, "font/woff2", rec.Header().Get("Content-Type"))
		require.Equal(t, fontRaw, rec.Body.Bytes())
	})

	t.Run("missing assets and api return 404", func(t *testing.T) {
		for _, p := range []string{"/assets/missing.js", "/api/v2/missing"} {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
			require.Equal(t, http.StatusNotFound, rec.Code, p)
		}
	})
}
