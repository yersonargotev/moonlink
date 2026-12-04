//go:build !production

// Package desktop holds the desktop app's frontend (frontend/, a React +
// TypeScript + Vite app) and, in production builds, embeds its build.
package desktop

import (
	"io/fs"
	"testing/fstest"
)

// Assets is empty outside production builds: in development the app
// serves the frontend from the Vite dev server (FRONTEND_DEVSERVER_URL).
func Assets() fs.FS { return fstest.MapFS{} }
