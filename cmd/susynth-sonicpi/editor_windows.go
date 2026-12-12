package main

import "errors"

// runEditor: the live editor needs a Unix terminal. `susynth-sonicpi render`,
// `check` and `midi` work everywhere.
func runEditor(file, sink, theme string, noRecovery bool) error {
	return errors.New("the live editor is not supported on Windows yet; try susynth-sonicpi render, check or midi")
}

// runView: viewer windows show a running live editor, which needs a Unix
// terminal.
func runView(page string, to int, socket string) error {
	return errors.New("viewer windows need the live editor, which is not supported on Windows yet")
}
