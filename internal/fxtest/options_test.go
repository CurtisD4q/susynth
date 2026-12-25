package fxtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/modules"
)

// The options susynth says an effect takes are those the Sonic Pi module's
// own code reads: each that an effect is made with there is known here,
// and each known here is read there. A set is not told that an option does
// nothing where it does something.
func TestTheOptionsSusynthKnowsAreTheModules(t *testing.T) {
	src, err := modtest.SonicPi.Source()
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(src, "effects", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no source of the effects in %s: %v", src, err)
	}
	words := map[string]bool{}           // every word in the module's code
	made := map[string]map[string]bool{} // by effect: the options it is made with
	text := func(e ast.Expr) (string, bool) {
		l, ok := e.(*ast.BasicLit)
		if !ok || l.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(l.Value)
		return s, err == nil
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if e, ok := n.(ast.Expr); ok {
				if s, ok := text(e); ok {
					words[s] = true
				}
			}
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 3 {
				return true
			}
			if f, ok := call.Fun.(*ast.Ident); !ok || f.Name != "defFX" {
				return true
			}
			effect, ok := text(call.Args[0])
			options, lit := call.Args[2].(*ast.CompositeLit)
			if !ok || !lit {
				return true
			}
			made[effect] = map[string]bool{}
			for _, e := range options.Elts {
				if s, ok := text(e.(*ast.KeyValueExpr).Key); ok {
					made[effect][s] = true
				}
			}
			return true
		})
	}
	if len(made) < 15 {
		t.Fatalf("only %d effects are made as this test reads them: %v", len(made), made)
	}
	for effect, options := range made {
		takes, known := modules.Options(effect)
		for o := range options {
			if !known || !slices.Contains(takes, o) {
				t.Errorf("the module's %s takes %s, and susynth does not know it", effect, o)
			}
		}
	}
	k, _ := modules.BringsEffect("reverb")
	for _, effect := range k.Effects {
		takes, known := modules.Options(effect)
		if !known {
			t.Errorf("no options are known of %s", effect)
		}
		for _, o := range takes {
			if !words[o] && o != "amp" && o != "mix" { // the engine's own
				t.Errorf("susynth says %s takes %s, which is nowhere in the module's code", effect, o)
			}
		}
	}
}
