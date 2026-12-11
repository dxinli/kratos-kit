// Package templates embeds the application skeleton templates the app new
// command renders: the app/ base and layer trees, the api/, compose/ and
// docker/ output roots.
package templates

import (
	"embed"
	"io/fs"
)

//go:embed app api compose docker
var embedded embed.FS

// FS returns the embedded template contract. Every directory in the tree is a
// template contract root (app/, api/, compose/, docker/).
func FS() fs.FS {
	return embedded
}
