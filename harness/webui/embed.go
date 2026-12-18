//go:build webui

package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var rawDist embed.FS

// FS returns the embedded frontend build directory (rooted at dist/).
func FS() (fs.FS, error) {
	return fs.Sub(rawDist, "dist")
}
