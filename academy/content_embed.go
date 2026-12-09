//go:build embedcontent

package main

import (
	"embed"
	"io/fs"
)

// Release builds carry every course inside the binary (build.sh copies
// the tracks into content/ first, then builds with -tags embedcontent).
//
//go:embed all:content
var embedded embed.FS

func embeddedContent() (fs.FS, bool) {
	sub, err := fs.Sub(embedded, "content")
	if err != nil {
		return nil, false
	}
	if _, err := fs.Stat(sub, "devops"); err != nil {
		return nil, false
	}
	return sub, true
}
