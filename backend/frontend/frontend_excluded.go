//go:build exclude_frontend

// Package frontend is empty in builds tagged exclude_frontend, used for
// backend tests and for development next to the Vite dev server.
package frontend

import "github.com/labstack/echo/v5"

// Register does nothing without the embedded frontend.
func Register(*echo.Echo) error { return nil }
