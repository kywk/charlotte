//go:build embedweb

package web

import (
	"embed"
	"io/fs"
	"net/http"
)

// all: keeps chunks whose names start with an underscore.
//
//go:embed all:dist
var dist embed.FS

// Handler adds the workbench to an API.
func Handler(api http.Handler) (http.Handler, error) {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, err
	}
	return handler(api, files)
}
