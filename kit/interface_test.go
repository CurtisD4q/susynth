package kit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/fxhelp"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/langhelp"
	"github.com/CurtisD4q/susynth/kit/modwire"
	"github.com/CurtisD4q/susynth/kit/voicehelp"
)

// What a module and susynth agreed on, as interface 1 (modwire.Interface) had it, is
// written down in testdata/interface-1. From the release of susynth 2.1.0 on, which has
// it first, no file there is ever changed: a module that
// was built to it, and that nobody builds again, goes on by it. What is added since
// goes in a file of its own (shape-2.txt, lines-2.txt and so on), and its sum in
// frozen here. docs/design/module-interface-1.md says what may be added.
//
// WRITE_INTERFACE=N writes shape-N.txt, lines-N.txt and words-N.txt with what is in
// none of the others.
const frozenIn = "testdata/interface-1"

// frozen are the sums of those files.
var frozen = map[string]string{
	"shape-1.txt": "aaf45f17ca18ec18031bb8be8b955a52e9e6ffa07bfbb6d4921eb838428f2870",
	"lines-1.txt": "64a3e29d881d84cf23c0c45ebcfcc1be7568dfd34900fc124bdee1a64ee4a240",
	"words-1.txt": "a561daeeaa2dcb00638f3af6bc38fd043d5bcd5e81dd6ea57f85e2d2834e56b6",
}

// crossing are the values that cross, by what they are called there. Of a question and
// its answer only the fields that are promised are there: the others are of abilities,
// each of which may be replaced by one of another name.
var crossing = map[string]any{
	"question": struct {
		Ask       string        `json:"ask"`
		Interface int           `json:"interface,omitempty"`
		Knows     []string      `json:"knows,omitempty"`
		Effects   []string      `json:"effects,omitempty"`
		Code      string        `json:"code,omitempty"`
		Part      string        `json:"part,omitempty"`
		Play      *modwire.Play `json:"play,omitempty"`
	}{},
	"answer": struct {
		Error       string            `json:"error,omitempty"`
		Wire        int               `json:"wire,omitempty"`
		Interface   int               `json:"interface,omitempty"`
		Can         []string          `json:"can,omitempty"`
		Description *lang.Description `json:"description,omitempty"`
		Reading     *lang.Reading     `json:"reading,omitempty"`
		Mistakes    []lang.Mistake    `json:"mistakes,omitempty"`
		Given       *lang.Given       `json:"given,omitempty"`
	}{},
	"voices: names": voicehelp.Names{},
	"voices: notes": voicehelp.Given{},
	"effects: name": fxhelp.Named{},
	"effects: names, or a list of those in it": fxhelp.Names{},
}

// The promised fields of a question and an answer are those that cross.
func TestAQuestionHasWhatIsPromised(t *testing.T) {
	for what, whole := range map[string]any{"question": modwire.Question{}, "answer": modwire.Answer{}} {
		has := map[string]string{}
		shape(reflect.TypeOf(whole), what, 1, func(at, is string) { has[at] = is })
		shape(reflect.TypeOf(crossing[what]), what, 1, func(at, is string) {
			if has[at] != is {
				t.Errorf("%s is %s, and is promised as %s", at, has[at], is)
			}
		})
	}
}

// shape says of each field of a type, and of what is in it, what it is called in JSON
// and what it is. deep is how far down (0: all the way).
func shape(ty reflect.Type, at string, deep int, say func(at, is string)) {
	switch ty.Kind() {
	case reflect.Pointer:
		shape(ty.Elem(), at, deep, say)
	case reflect.Slice:
		shape(ty.Elem(), at+"[]", deep, say)
	case reflect.Struct:
		for i := range ty.NumField() {
			f := ty.Field(i)
			name, more, _ := strings.Cut(f.Tag.Get("json"), ",")
			switch {
			case name == "-":
				continue
			case f.Anonymous && name == "":
				shape(f.Type, at, deep, say)
				continue
			case name == "":
				name = "(no name: " + f.Name + ")"
			}
			is := f.Type.Kind().String()
			if more != "" {
				is += ", " + more
			}
			say(at+"."+name, is)
			if deep != 1 {
				shape(f.Type, at+"."+name, max(0, deep-1), say)
			}
		}
	}
}

// Every field that crossed crosses still, under its name and as what it was; one that
// is new is written down.
func TestTheShapeOfWhatCrosses(t *testing.T) {
	now := map[string]bool{}
	for what, v := range crossing {
		shape(reflect.TypeOf(v), what, 0, func(at, is string) {
			if strings.Contains(at, "(no name") || strings.ToLower(at) != at {
				t.Errorf("%s: a name in JSON is in small letters", at)
			}
			now[at+" "+is] = true
		})
	}
	// and so are the names of what is not promised
	for what, v := range map[string]any{"question": modwire.Question{}, "answer": modwire.Answer{}} {
		shape(reflect.TypeOf(v), what, 0, func(at, _ string) {
			if strings.Contains(at, "(no name") || strings.ToLower(at) != at {
				t.Errorf("%s: a name in JSON is in small letters", at)
			}
		})
	}
	same(t, "shape", now)
}

// The words that cross (what is asked, what a language can do, the kinds of events, how
// a helper is started and greets, the memory) are what they were.
func TestTheWordsThatCross(t *testing.T) {
	now := map[string]bool{
		fmt.Sprintf("interface %d", modwire.Interface):                                                                                    true,
		fmt.Sprintf("wire %d", modwire.Wire):                                                                                              true,
		"environment " + modwire.KnowsEnv + ", words with a space between":                                                                true,
		"environment " + modwire.InterfaceEnv:                                                                                             true,
		fmt.Sprintf("effects greet: hello %s %d", fxhelp.Protocol, fxhelp.Version):                                                        true,
		fmt.Sprintf("language, started with %s, greets: hello %s %d", langhelp.Arg, langhelp.Protocol, langhelp.Version):                  true,
		fmt.Sprintf("voices, started with %s, greet: hello %s %d", voicehelp.Arg, voicehelp.Protocol, voicehelp.Version):                  true,
		fmt.Sprintf("an effect's memory: %d bytes, %d frames", fxhelp.MemSize, fxhelp.MaxFrames):                                          true,
		fmt.Sprintf("voices' memory: %d bytes at least, %d slots of %d frames", voicehelp.MemSize, voicehelp.Slots, voicehelp.RingFrames): true,
	}
	promised := map[string]bool{"AskDescribe": true, "AskRead": true, "AskMistakes": true, "AskHints": true, "AskAimless": true,
		"AskRun": true, "AskUntil": true, "AskCame": true, "AskStop": true, "CanCheck": true, "CanPlay": true}
	for _, dir := range []string{"modwire", "lang", "voicehelp"} {
		for name, is := range constants(t, dir) {
			kind := strings.HasPrefix(name, "Event") || strings.HasPrefix(name, "Came") || strings.HasPrefix(name, "Option") || name == "Slide"
			memory := dir == "voicehelp" && strings.HasSuffix(name, "At")
			if promised[name] || dir == "lang" && kind || memory {
				now[dir+" "+name+" "+is] = true
			}
		}
	}
	same(t, "words", now)
}

// constants are a package's, by their names, as its source has them.
func constants(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, s := range g.Specs {
				v := s.(*ast.ValueSpec)
				for i, n := range v.Names {
					if i < len(v.Values) {
						if l, ok := v.Values[i].(*ast.BasicLit); ok {
							out[n.Name] = l.Value
						}
					}
				}
			}
		}
	}
	return out
}

// same holds what there is now to the files of a kind: all that is in them is there,
// and nothing is that is in none.
func same(t *testing.T, kind string, now map[string]bool) {
	t.Helper()
	was := map[string]bool{}
	for name := range frozen {
		if strings.HasPrefix(name, kind) {
			for _, l := range read(t, name) {
				if was[l] = true; !now[l] {
					t.Errorf("%s: %q was promised, and is not so any more", name, l)
				}
			}
		}
	}
	var fresh []string
	for _, l := range slices.Sorted(maps.Keys(now)) {
		if !was[l] {
			fresh = append(fresh, l)
		}
	}
	if len(fresh) == 0 {
		return
	}
	if n := os.Getenv("WRITE_INTERFACE"); n != "" {
		write(t, kind+"-"+n+".txt", fresh)
		return
	}
	t.Errorf("new, and written down nowhere (WRITE_INTERFACE=N writes a file of its own for it):\n%s", strings.Join(fresh, "\n"))
}

func read(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(frozenIn, name))
	if err != nil {
		if os.Getenv("WRITE_INTERFACE") != "" {
			return nil
		}
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func write(t *testing.T, name string, lines []string) {
	t.Helper()
	p := filepath.Join(frozenIn, name)
	if _, err := os.Stat(p); err == nil {
		t.Fatalf("%s is there already, and is not to be changed", name)
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", name)
}

// What was written then is read now, all of it, and written the same: a value with each
// of its fields filled, as a module of that time gives it.
func TestTheLinesThatCross(t *testing.T) {
	values := map[string]any{
		"question": &modwire.Question{}, "answer": &modwire.Answer{},
		"voices: names": &voicehelp.Names{}, "voices: notes": &voicehelp.Given{}, "effects: name": &fxhelp.Named{}, "effects: names, or a list of those in it": &fxhelp.Names{},
	}
	if n := os.Getenv("WRITE_INTERFACE"); n != "" {
		var lines []string
		for _, what := range slices.Sorted(maps.Keys(crossing)) {
			v := reflect.New(reflect.TypeOf(crossing[what]))
			count := 0
			fill(v.Elem(), &count)
			lines = append(lines, what+"\t"+string(encoded(t, v.Interface())))
		}
		write(t, "lines-"+n+".txt", lines)
		return
	}
	for name := range frozen {
		if !strings.HasPrefix(name, "lines") {
			continue
		}
		for _, l := range read(t, name) {
			what, line, _ := strings.Cut(l, "\t")
			v := reflect.New(reflect.TypeOf(values[what]).Elem())
			if err := json.Unmarshal([]byte(line), v.Interface()); err != nil {
				t.Errorf("%s: %s is not read: %v", name, what, err)
			} else if got := encoded(t, v.Interface()); string(got) != line {
				t.Errorf("%s: %s was\n%s\nand is written now\n%s", name, what, line, got)
			}
		}
	}
}

func encoded(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fill gives every field of v, and of what is in it, a value of its own.
func fill(v reflect.Value, n *int) {
	*n++
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem(), n)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		for i := range 2 {
			fill(v.Index(i), n)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).Tag.Get("json") != "-" {
				fill(v.Field(i), n)
			}
		}
	case reflect.String:
		v.SetString("word " + strconv.Itoa(*n))
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int64:
		v.SetInt(int64(*n))
	case reflect.Float64:
		v.SetFloat(float64(*n) + 0.5)
	}
}

// No file of an interface that was given out is changed.
func TestTheInterfaceIsNotWrittenAgain(t *testing.T) {
	files, err := os.ReadDir(frozenIn)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(frozenIn, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")))
		if sum := hex.EncodeToString(h[:]); frozen[f.Name()] != sum {
			t.Errorf("%s has the sum %s, and is written down with %q", f.Name(), sum, frozen[f.Name()])
		}
	}
	if len(files) != len(frozen) {
		t.Errorf("there are %d files, and %d are written down", len(files), len(frozen))
	}
}
