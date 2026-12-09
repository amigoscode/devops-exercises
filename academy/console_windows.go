//go:build windows

package main

import "github.com/muesli/termenv"

// The classic Windows console shows colour codes as text unless "virtual terminal
// processing" is switched on. Windows Terminal has it already; this covers the rest.
func init() {
	_, _ = termenv.EnableVirtualTerminalProcessing(termenv.DefaultOutput())
}
