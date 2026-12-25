package wasmcache

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/tetratelabs/wazero"
)

// What could not be kept is remembered, with a reason a person can read.
func TestLostSaysWhy(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(folder, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		what, want string
		do         func()
	}{
		{"kept", "", func() { With(wazero.NewRuntimeConfig(), t.TempDir()) }},
		{"asked for none", "", func() { With(wazero.NewRuntimeConfig(), "") }},
		{"the module's own fault", "", func() { Failed(errors.New("invalid magic number")); Failed(nil) }},
		{"a file cannot be made", "no room", func() {
			Failed(fmt.Errorf("compile: %w", &fs.PathError{Op: "write", Path: "/x/1.tmp", Err: errors.New("no room")}))
		}},
		{"a file is cut short", ErrDamaged.Error(), func() { Failed(errors.New("compilationcache: error reading func[1]: EOF")) }},
		{"only the first is told", "no room", func() {
			Failed(&fs.PathError{Err: errors.New("no room")})
			Failed(errors.New("compilationcache: EOF"))
		}},
	} {
		first = nil
		c.do()
		got := ""
		if err := Lost(); err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
	first = nil
	With(wazero.NewRuntimeConfig(), filepath.Join(folder, "in"))
	if Lost() == nil {
		t.Error("a folder that cannot be made, and nothing is said to be lost")
	}
	first = nil
}
