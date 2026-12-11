//go:build !exclude_frontend

// Package frontend serves the SvelteKit build embedded in the binary.
// The Docker build copies frontend/build into dist before compiling.
package frontend

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/labstack/echo/v5"
)

//go:embed all:dist
var distFS embed.FS

// Register serves the embedded single-page app for every path outside /api.
func Register(e *echo.Echo) error {
	dist, err := fs.Sub(distFS, "dist")
	if err != nil {
		return err
	}
	files := http.FileServer(http.FS(dist))

	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			if strings.HasPrefix(req.URL.Path, "/api") || (req.Method != http.MethodGet && req.Method != http.MethodHead) {
				return next(c)
			}

			p := strings.TrimPrefix(path.Clean(req.URL.Path), "/")
			if p == "" {
				p = "index.html"
			}
			if st, err := fs.Stat(dist, p); err != nil || st.IsDir() {
				// Unknown paths fall back to the app shell, which routes on the client.
				p = "index.html"
			}

			h := c.Response().Header()
			switch {
			case strings.HasPrefix(p, "_app/immutable/"):
				h.Set("Cache-Control", "public, max-age=31536000, immutable")
			case p == "index.html":
				h.Set("Cache-Control", "no-cache")
			default:
				h.Set("Cache-Control", "public, max-age=86400")
			}

			r2 := req.Clone(req.Context())
			r2.URL.Path = "/" + p
			if p == "index.html" {
				// http.FileServer redirects /index.html to /; serve the file directly.
				b, err := fs.ReadFile(dist, p)
				if err != nil {
					return err
				}
				return c.HTMLBlob(http.StatusOK, b)
			}
			files.ServeHTTP(c.Response(), r2)
			return nil
		}
	})
	return nil
}
