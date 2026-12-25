package glicolvm

import _ "embed"

// The engines the program carries, for the Glicol compiled into it
// (internal/builtinglicol). Nothing else here knows of them: this file
// and the two it embeds go when that does.
//
// The glicol workflow builds these files from glicol/ and commits them:
// the same engine on each Glicol a set can ask for (glicol.Versions).
//
//go:embed glicol.wasm.gz
var glicolGz []byte

//go:embed glicol-0.13.5.wasm.gz
var glicol0135Gz []byte

// Carried is the engine carried for a Glicol, gzipped, and whether there
// is one.
func Carried(version string) (gz []byte, ok bool) {
	switch version {
	case "0.13.4":
		return glicolGz, true
	case "0.13.5":
		return glicol0135Gz, true
	}
	return nil, false
}
