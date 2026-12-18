//go:build !webui

package webui

import (
	"io/fs"
	"testing/fstest"
)

// FS returns a minimal fallback filesystem when built without -tags=webui
// (for example, running `go test ./...` on a fresh clone before building ui/).
func FS() (fs.FS, error) {
	return fstest.MapFS{
		"index.html": &fstest.MapFile{
			Data: []byte("<!doctype html><html><body><h1>Solusi UI not embedded</h1><p>Build with <code>build-app.ps1</code> or <code>go build -tags=webui</code> after running <code>npm run build</code> in <code>ui/</code>.</p></body></html>\n"),
		},
	}, nil
}
