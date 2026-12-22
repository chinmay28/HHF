// Package web holds the built web client, compiled into the binary.
//
// dist is the output of `npm run build` in /web and is committed, so that
// `go build` works from a bare checkout with no Node. `make web` rebuilds it.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS returns the web client's files, index.html at the root.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // the directory is embedded above; this cannot fail
	}
	return sub
}
