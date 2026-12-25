// Command writeglicol writes the Glicol of this tree as a module: the
// folder that susynth modules add takes, or, with -into, a modules folder
// with it added (the folder SUSYNTH_GLICOL=module looks in is
// $XDG_DATA_HOME/susynth/modules).
//
//	go run ./internal/glicolmodule/writeglicol -into "$XDG_DATA_HOME/susynth/modules" -samples samples.zip
//
// It builds the module's reader and what runs a set's JavaScript for
// WebAssembly from this tree, and takes the engine files the program
// carries. -samples is the module's archive of samples; without it the
// module is written with none.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/CurtisD4q/susynth/internal/glicolmodule"
)

func build(tmp, name, pkg string) ([]byte, error) {
	out := filepath.Join(tmp, name)
	cmd := exec.Command("go", "build", "-buildmode=c-shared", "-trimpath", "-ldflags=-s -w", "-o", out, pkg)
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
	if b, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("building %s: %v\n%s", pkg, err, b)
	}
	return os.ReadFile(out)
}

func run() error {
	dir := flag.String("o", "", "the folder to write the module into")
	into := flag.String("into", "", "a modules folder to write the module into, as one added to it")
	version := flag.String("version", "0.0.1", "the module's version")
	samples := flag.String("samples", "", "the module's archive of samples (samples.zip)")
	flag.Parse()
	if (*dir == "") == (*into == "") {
		return fmt.Errorf("say where to write the module: -o FOLDER, or -into MODULES_FOLDER")
	}
	if *into != "" {
		*dir = filepath.Join(*into, glicolmodule.Name)
	}
	tmp, err := os.MkdirTemp("", "writeglicol-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	var files glicolmodule.Files
	if files.Reader, err = build(tmp, "reader.wasm", "github.com/CurtisD4q/susynth/internal/glicol/glicolmod"); err != nil {
		return err
	}
	if files.Expander, err = build(tmp, "expander.wasm", "github.com/CurtisD4q/susynth/internal/glicoljs/glicolexpand"); err != nil {
		return err
	}
	if *samples != "" {
		if files.Samples, err = os.ReadFile(*samples); err != nil {
			return err
		}
	}
	m, err := glicolmodule.WriteAll(*dir, *version, files)
	if err != nil {
		return err
	}
	fmt.Printf("wrote the %s module %s to %s\n", m.Name, m.Version, m.Dir)
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "writeglicol:", err)
		os.Exit(1)
	}
}
