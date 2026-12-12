//go:build !windows

package main

import "github.com/susynth/susynth-sonicpi/internal/ui"

// runEditor opens the live editor.
func runEditor(file, sink, theme string, noRecovery bool) error {
	return ui.Run(ui.Options{Version: version(), File: file, Sink: sink, Theme: theme, NoRecovery: noRecovery})
}

// runView opens a viewer window: one page of a running susynth-sonicpi.
func runView(page string, to int, socket string) error { return ui.View(page, to, socket) }
