//go:build production

// Package desktop holds the desktop app's frontend (frontend/, a React +
// TypeScript + Vite app) and, in production builds, embeds its build.
package desktop

import (
	"embed"
	"io/fs"
)

//go:embed all:frontend/dist
var dist embed.FS

// Assets is the built frontend (frontend/dist, from npm run build).
func Assets() fs.FS {
	sub, err := fs.Sub(dist, "frontend/dist")
	if err != nil {
		panic(err)
	}
	return sub
}
