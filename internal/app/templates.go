package app

import (
	"embed"
	"io/fs"
)

//go:embed templates
var embeddedTemplates embed.FS

// templatesFS returns the embedded template contract rooted at templates/.
func templatesFS() fs.FS {
	sub, err := fs.Sub(embeddedTemplates, "templates")
	if err != nil {
		// The embedded tree is fixed at build time; fs.Sub cannot fail here.
		panic(err)
	}
	return sub
}
