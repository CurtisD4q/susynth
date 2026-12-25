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
// before it is Sonic Pi's way: no message has one before a name.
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
				if s, _ := strconv.Unquote(l.Value); strings.HasPrefix(s, ":") || strings.HasSuffix(s, " :") {
					t.Errorf("%s: a message says %q", set.Position(l.Pos()), s)
				}
			}
			return true
		})
	}
}

// Alt+s and a number solos a track, and again lets it go: the message row
// says which. Emptying the row leaves no line in the session's log.
func TestSoloSaysWhatItDid(t *testing.T) {
	a := testApp()
	id := 0
	for _, tr := range a.eng.Snapshot().Tracks {
		if tr.Name == "bass" {
			id = tr.ID
		}
	}
	a.finishTrack("solo", id)
	if got := lastSaid(a); !strings.HasPrefix(got, "bass solo") {
		t.Errorf("solo said %q", got)
	}
	a.finishTrack("solo", id)
	if got := lastSaid(a); got != "bass no longer solo" {
		t.Errorf("solo again said %q", got)
	}
	a.say("", false)
	if got := lastSaid(a); got == "" || a.msg != "" {
		t.Errorf("an emptied message row: log ends with %q, the row has %q", got, a.msg)
	}
}
