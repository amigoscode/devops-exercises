//go:build !embedcontent

package main

import "io/fs"

// Development builds (go run ., the academy.sh image) read the courses straight from
// the repo and carry none of their own.
func embeddedContent() (fs.FS, bool) { return nil, false }
