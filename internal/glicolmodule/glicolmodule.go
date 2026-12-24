// Package glicolmodule writes Glicol as a module: the folder that
// susynth modules add takes, with Glicol's reader and the engine of each
// Glicol a set can ask for, each file with its sha256 in the manifest.
//
// The engine files are the ones the program carries (internal/glicolvm),
// unzipped: the same bytes play a set from the module as play it compiled
// in. The reader is given, since it is built apart
// (internal/glicol/glicolmod).
package glicolmodule

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/CurtisD4q/susynth/internal/glicol"
	"github.com/CurtisD4q/susynth/internal/glicolvm"
	"github.com/CurtisD4q/susynth/internal/modengine"
	"github.com/CurtisD4q/susynth/internal/modules"
)

// Name is the module's name: the language's.
const Name = "glicol"

// Write writes the Glicol module into dir, which is made if need be: a
// module.json of that version, reader.wasm (the reader given) and an
// engine file for each of glicol.Versions. It gives the module as it
// reads back.
func Write(dir, version string, reader []byte) (modules.Module, error) {
	return WriteAll(dir, version, Files{Reader: reader})
}

// Files are the files of the Glicol module that are not the engines the
// program carries: its reader, and, where they are given, what runs a
// set's JavaScript (internal/glicoljs/glicolexpand, built for WebAssembly)
// and its archive of samples.
type Files struct {
	Reader, Expander, Samples []byte
}

// WriteAll is Write with every file of the module that is given.
func WriteAll(dir, version string, files Files) (modules.Module, error) {
	reader := files.Reader
	if len(reader) == 0 {
		return modules.Module{}, fmt.Errorf("the Glicol module needs its reader (internal/glicol/glicolmod, built for WebAssembly)")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return modules.Module{}, err
	}
	man := modules.Manifest{
		Susynth: modules.Format, Name: Name, Kind: modules.KindLanguage, Version: version,
		About: "Glicol: its reader, and its engine", License: "MIT", Extensions: []string{".glicol"},
		Files: map[string]modules.File{},
	}
	put := func(role, name string, b []byte) error {
		sum := sha256.Sum256(b)
		man.Files[role] = modules.File{Name: name, SHA256: hex.EncodeToString(sum[:])}
		return os.WriteFile(filepath.Join(dir, name), b, 0o644)
	}
	if err := put("reader", "reader.wasm", reader); err != nil {
		return modules.Module{}, err
	}
	if len(files.Expander) > 0 {
		if err := put("expander", "expander.wasm", files.Expander); err != nil {
			return modules.Module{}, err
		}
	}
	if len(files.Samples) > 0 {
		if err := put("samples", "samples.zip", files.Samples); err != nil {
			return modules.Module{}, err
		}
	}
	for _, v := range glicol.Versions {
		wasm, err := Engine(v)
		if err != nil {
			return modules.Module{}, err
		}
		role := modengine.Role(v, glicol.DefaultVersion)
		if err := put(role, role+".wasm", wasm); err != nil {
			return modules.Module{}, err
		}
	}
	b, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return modules.Module{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, modules.ManifestFile), append(b, '\n'), 0o644); err != nil {
		return modules.Module{}, err
	}
	return modules.Read(dir)
}

// Engine is the engine file of a Glicol: the one the program carries for
// it, as WebAssembly.
func Engine(version string) ([]byte, error) {
	gz, ok := glicolvm.Carried(version)
	if !ok {
		return nil, fmt.Errorf("there is no Glicol %s here", version)
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}
