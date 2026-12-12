package main

import _ "embed"

// manPage is susynth-sonicpi(1), in roff: `susynth-sonicpi install` puts it in man1 beside
// the program (~/.local/share/man/man1, or /usr/local/share/man/man1 with
// --system), and `susynth-sonicpi uninstall` takes it away. Keep it in step with
// usage in main.go, which says the same in short.
//
//go:embed susynth-sonicpi.1
var manPage string
