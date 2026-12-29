package master

import (
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"
)

type embedFileSystem struct {
	http.FileSystem
}

func (e embedFileSystem) Exists(prefix string, path string) bool {
	file, err := e.Open(path)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}

func EmbedFolder(fsEmbed fs.FS, targetPath string) static.ServeFileSystem {
	fsys, err := fs.Sub(fsEmbed, targetPath)
	if err != nil {
		panic(err)
	}
	return embedFileSystem{
		FileSystem: http.FS(fsys),
	}
}

func HandleStaticFile(f fs.FS, router *gin.Engine) {
	subFS, err := fs.Sub(f, "out")
	if err != nil {
		panic(err)
	}
	router.Use(func(c *gin.Context) {
		if c.Request.Method == http.MethodGet && c.FullPath() == "" && !isAPIPath(c.Request.URL.Path) {
			if serveEmbeddedFile(c, subFS, c.Request.URL.Path) {
				c.Abort()
			}
		}
	})
	router.NoRoute(func(c *gin.Context) {
		reqPath := c.Request.URL.Path
		if c.Request.Method != http.MethodGet || isAPIPath(reqPath) ||
			strings.HasPrefix(reqPath, "/assets/") || strings.ContainsRune(reqPath, '.') {
			c.String(http.StatusNotFound, "404 page not found")
			return
		}
		if !serveEmbeddedFile(c, subFS, "index.html") {
			c.String(http.StatusNotFound, "404 page not found")
		}
	})
}

func serveEmbeddedFile(c *gin.Context, subFS fs.FS, reqPath string) bool {
	relPath := cleanStaticPath(reqPath)
	if !fs.ValidPath(relPath) {
		return false
	}

	if data, ok := readRegularFile(subFS, relPath); ok {
		c.Data(http.StatusOK, contentTypeForPath(relPath), data)
		return true
	}

	gzData, ok := readRegularFile(subFS, relPath+".gz")
	if !ok {
		return false
	}

	c.Header("Vary", "Accept-Encoding")
	contentType := contentTypeForPath(relPath)
	if acceptsGzip(c.GetHeader("Accept-Encoding")) {
		c.Header("Content-Encoding", "gzip")
		c.Data(http.StatusOK, contentType, gzData)
		return true
	}

	reader, err := gzip.NewReader(bytes.NewReader(gzData))
	if err != nil {
		return false
	}
	defer reader.Close()

	plain, err := io.ReadAll(reader)
	if err != nil {
		return false
	}
	c.Data(http.StatusOK, contentType, plain)
	return true
}

func cleanStaticPath(reqPath string) string {
	cleaned := path.Clean("/" + reqPath)
	trimmed := strings.TrimPrefix(cleaned, "/")
	if trimmed == "" || trimmed == "." {
		return "index.html"
	}
	return trimmed
}

func readRegularFile(subFS fs.FS, relPath string) ([]byte, bool) {
	info, err := fs.Stat(subFS, relPath)
	if err != nil || info.IsDir() {
		return nil, false
	}
	data, err := fs.ReadFile(subFS, relPath)
	if err != nil {
		return nil, false
	}
	return data, true
}

func contentTypeForPath(relPath string) string {
	ext := strings.ToLower(path.Ext(relPath))
	switch ext {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".json":
		return "application/json; charset=utf-8"
	case ".ttf":
		return "font/ttf"
	case ".woff2":
		return "font/woff2"
	case ".wasm":
		return "application/wasm"
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

func acceptsGzip(header string) bool {
	if header == "" {
		return false
	}
	var gzipQ float64 = -1
	var wildcardQ float64 = -1
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		segments := strings.Split(part, ";")
		enc := strings.ToLower(strings.TrimSpace(segments[0]))
		q := 1.0
		for _, param := range segments[1:] {
			param = strings.TrimSpace(param)
			if strings.HasPrefix(strings.ToLower(param), "q=") {
				val, err := strconv.ParseFloat(strings.TrimSpace(param[2:]), 64)
				if err == nil && val >= 0 && val <= 1 {
					q = val
				} else {
					q = 0
				}
			}
		}
		if enc == "gzip" {
			gzipQ = q
		} else if enc == "*" {
			wildcardQ = q
		}
	}
	if gzipQ >= 0 {
		return gzipQ > 0
	}
	return wildcardQ > 0
}

func isAPIPath(path string) bool {
	return path == "/api" || strings.HasPrefix(path, "/api/") ||
		path == "/mcp" || strings.HasPrefix(path, "/mcp/")
}
