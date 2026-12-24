package main

import _ "embed"

// manPage is susynth(1), in roff: `susynth install` puts it in man1 beside
// the program (~/.local/share/man/man1, or /usr/local/share/man/man1 with
// --system), and `susynth uninstall` takes it away. Keep it in step with
// usage in main.go, which says the same in short.
//
//go:embed susynth.1
var manPage string
