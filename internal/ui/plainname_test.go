package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The editor writes a part's name as the set's language does. A colon
// before it is Sonic Pi's way: no message begins with one.
func TestAPartsNameHasNoColonBeforeIt(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			if f, ok := call.Fun.(*ast.SelectorExpr); !ok || f.Sel.Name != "say" {
				return true
			}
			first := call.Args[0]
			for { // the first string of what is said
				if b, ok := first.(*ast.BinaryExpr); ok {
					first = b.X
				} else if c, ok := first.(*ast.CallExpr); ok && len(c.Args) > 0 {
					first = c.Args[0]
				} else {
					break
				}
			}
			if l, ok := first.(*ast.BasicLit); ok && l.Kind == token.STRING {
				if s, _ := strconv.Unquote(l.Value); strings.HasPrefix(s, ":") {
					t.Errorf("%s: a message begins %q", set.Position(l.Pos()), s)
				}
			}
			return true
		})
	}
}
