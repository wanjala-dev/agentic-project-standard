// Package agenticprojectstandard carries the agentic-project-standard kit (skills/agentic-project-standard)
// inside the aps binary, so a binary scaffolds exactly the kit version it was built from.
//
// The embed lives here, at the module root, because //go:embed can't reach outside its package's
// directory (no ".." in patterns). See docs/adr/0002-scaffolding-engine-in-go-with-manifests.md.
//
// Embedded files have no modes, and go:embed silently skips directories that contain a go.mod (they are
// separate modules); the kit's layer manifests restore modes, and name such files so the engine can
// restore them (go.mod.tmpl -> go.mod).
package agenticprojectstandard

import (
	"embed"
	"io/fs"
)

// KitDir is the kit's directory in this repository.
const KitDir = "skills/agentic-project-standard"

//go:embed all:skills/agentic-project-standard
var files embed.FS

// Kit returns the embedded kit, rooted at the kit directory.
func Kit() fs.FS {
	sub, err := fs.Sub(files, KitDir)
	if err != nil { // only for an invalid path, and KitDir is a constant
		panic(err)
	}
	return sub
}
