//go:build (linux && (amd64 || arm64)) || darwin

package clap

import (
	"os"
	"path/filepath"
	"testing"
)

// Linux keeps CLAP plug-ins in ~/.clap: a folder whose own name ends in
// .clap must still be searched, not taken for a plug-in.
func TestScanSearchesAFolderNamedDotClap(t *testing.T) {
	synth := testSynth(t)
	dir := filepath.Join(t.TempDir(), ".clap")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(synth)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "testsynth.clap"), b, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Format{}.Scan([]string{dir})
	if err != nil || len(got) != 1 || got[0].Name != "Test Synth" {
		t.Fatalf("%v %v", got, err)
	}
}
