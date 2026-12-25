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

// questionsAsked are the questions in the editor's own source: every
// string given to startPrompt or cpAsk, so that one added later is held
// to be seen too.
func questionsAsked(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			f, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || f.Sel.Name != "startPrompt" && f.Sel.Name != "cpAsk" {
				return true
			}
			q := ""
			for _, arg := range call.Args[:min(2, len(call.Args))] {
				ast.Inspect(arg, func(n ast.Node) bool {
					if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING {
						s, _ := strconv.Unquote(l.Value)
						if s != "" && (strings.Contains(s, " ") || strings.HasSuffix(s, ":")) {
							q += s
						}
					}
					return true
				})
			}
			if q != "" {
				out = append(out, q)
			}
			return true
		})
	}
	return out
}

// What is typed at a question is seen, whatever the question and however
// wide the terminal, and so is the whole question where there is height
// for it.
func TestWhatIsTypedAtAQuestionIsSeen(t *testing.T) {
	questions := questionsAsked(t)
	if len(questions) < 40 {
		t.Fatalf("only %d questions found: %q", len(questions), questions)
	}
	a := testApp()
	draw := a.clickable("code", a.paneDraw(a.drawEditorPane))
	path := "~/.local/share/susynth/recordings/a song with a rather long name, take 12, the good one.flac"
	for _, terminal := range []int{60, 80, 100, 120, 150, 200} {
		for _, w := range []int{terminal * 58 / 100, terminal} { // a tool beside the code, or none
			for _, h := range []int{8, 36} {
				for _, q := range questions {
					for _, typed := range []string{"", "9", "58 8 20", path, path + path + path} {
						a.prompt = &prompt{label: q, buf: []rune(typed)}
						rows := paintText(draw, w, h)
						all := strings.Join(strings.Fields(strings.Join(rows, " ")), " ")
						end := typed
						if n := len([]rune(end)); n > w/3 { // its end is what is being typed
							end = string([]rune(end)[n-w/3:])
						}
						if !strings.Contains(strings.Join(rows, "\n"), end) {
							t.Fatalf("%d wide, %q: %q is not seen\n%s", w, q, end, strings.Join(rows, "\n"))
						}
						if want := strings.Join(strings.Fields(q), " "); h > 8 && len(typed) < 100 && !strings.Contains(all, want) {
							t.Fatalf("%d wide: the question is not all there: %q\n%s", w, q, strings.Join(rows, "\n"))
						}
					}
				}
			}
		}
	}
}

// The code keeps its place over a question of several rows: the line the
// cursor is on is still seen.
func TestTheCursorsLineIsSeenOverALongQuestion(t *testing.T) {
	a := testApp()
	a.ed = newEditor(strings.Repeat("// a line\n", 60) + "here: saw 55")
	a.ed.row = 60
	a.prompt = &prompt{label: strings.Repeat("a question of many words ", 8) + ": ", buf: []rune("typed")}
	rows := strings.Join(paintText(a.clickable("code", a.paneDraw(a.drawEditorPane)), 50, 20), "\n")
	if !strings.Contains(rows, "here: saw 55") || !strings.Contains(rows, "typed") {
		t.Errorf("the pane:\n%s", rows)
	}
}
