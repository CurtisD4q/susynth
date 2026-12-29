package lang

import (
	"reflect"
	"testing"
)

// Every call of a language takes and gives plain data, so that it can be
// made of a language in a WebAssembly file as of one compiled in: no
// function, map, pointer, channel or interface, through every field of
// every struct. An error may come back (it crosses as its text), and Start
// gives the one handle, a Player.
func TestEveryCallIsPlainData(t *testing.T) {
	errorType := reflect.TypeOf((*error)(nil)).Elem()
	playerType := reflect.TypeOf((*Player)(nil)).Elem()
	var plain func(ty reflect.Type, at string, seen map[reflect.Type]bool)
	plain = func(ty reflect.Type, at string, seen map[reflect.Type]bool) {
		if seen[ty] {
			return
		}
		seen[ty] = true
		switch ty.Kind() {
		case reflect.Bool, reflect.Int, reflect.Int32, reflect.Int64, reflect.Float32, reflect.Float64, reflect.String:
		case reflect.Slice, reflect.Array:
			plain(ty.Elem(), at+"[]", seen)
		case reflect.Struct:
			for i := range ty.NumField() {
				f := ty.Field(i)
				if !f.IsExported() {
					t.Errorf("%s.%s is not exported: it would not cross", at, f.Name)
				}
				plain(f.Type, at+"."+f.Name, seen)
			}
		default:
			t.Errorf("%s is a %s (%s): not plain data", at, ty.Kind(), ty)
		}
	}
	for _, iface := range []reflect.Type{
		reflect.TypeOf((*Reader)(nil)).Elem(),
		reflect.TypeOf((*PartWriter)(nil)).Elem(),
		reflect.TypeOf((*Engine)(nil)).Elem(),
		playerType,
		reflect.TypeOf((*BarWaiter)(nil)).Elem(),
		reflect.TypeOf((*HandPlayer)(nil)).Elem(),
		reflect.TypeOf((*InputTaker)(nil)).Elem(),
		reflect.TypeOf((*Sender)(nil)).Elem(),
		reflect.TypeOf((*Renamer)(nil)).Elem(),
		reflect.TypeOf((*Restarter)(nil)).Elem(),
		reflect.TypeOf((*NotePlayer)(nil)).Elem(),
		reflect.TypeOf((*Checker)(nil)).Elem(),
		reflect.TypeOf((*Catalog)(nil)).Elem(),
		reflect.TypeOf((*Shelf)(nil)).Elem(),
		reflect.TypeOf((*FXNamer)(nil)).Elem(),
		reflect.TypeOf((*SiteWriter)(nil)).Elem(),
		reflect.TypeOf((*Varier)(nil)).Elem(),
		reflect.TypeOf((*Exampler)(nil)).Elem(),
		reflect.TypeOf((*Starter)(nil)).Elem(),
		reflect.TypeOf((*DrumNamer)(nil)).Elem(),
		reflect.TypeOf((*SetTeller)(nil)).Elem(),
		reflect.TypeOf((*SetWriter)(nil)).Elem(),
		reflect.TypeOf((*Conductor)(nil)).Elem(),
		reflect.TypeOf((*Turner)(nil)).Elem(),
		reflect.TypeOf((*Expander)(nil)).Elem(),
		reflect.TypeOf((*Helper)(nil)).Elem(),
		reflect.TypeOf((*Stepper)(nil)).Elem(),
		reflect.TypeOf((*NoteWriter)(nil)).Elem(),
		reflect.TypeOf((*TakeKeeper)(nil)).Elem(),
		reflect.TypeOf((*PartMover)(nil)).Elem(),
		reflect.TypeOf((*Soloist)(nil)).Elem(),
	} {
		for i := range iface.NumMethod() {
			m := iface.Method(i)
			at := iface.Name() + "." + m.Name
			for j := range m.Type.NumIn() {
				plain(m.Type.In(j), at+" takes", map[reflect.Type]bool{})
			}
			for j := range m.Type.NumOut() {
				out := m.Type.Out(j)
				if out == errorType || (out == playerType && m.Name == "Start") {
					continue
				}
				plain(out, at+" gives", map[reflect.Type]bool{})
			}
		}
	}
}

func TestApply(t *testing.T) {
	code := "a\nb\nc\nd"
	for _, c := range []struct {
		edits []Edit
		want  string
	}{
		{nil, code},
		{[]Edit{{2, 2, []string{"B"}}}, "a\nB\nc\nd"},
		{[]Edit{{2, 3, nil}}, "a\nd"},
		{[]Edit{{1, 0, []string{"top"}}}, "top\na\nb\nc\nd"},
		{[]Edit{{5, 4, []string{"end"}}}, "a\nb\nc\nd\nend"},
		{[]Edit{{1, 1, []string{"A", "A2"}}, {4, 4, []string{"D"}}, {3, 2, []string{"in"}}}, "A\nA2\nb\nin\nc\nD"},
	} {
		if got, err := Apply(code, c.edits); err != nil || got != c.want {
			t.Errorf("%v: %q, %v, want %q", c.edits, got, err, c.want)
		}
	}
	for _, bad := range [][]Edit{{{0, 0, nil}}, {{2, 9, nil}}, {{6, 5, []string{"x"}}}, {{2, 3, nil}, {3, 3, nil}}, {{3, 1, nil}}} {
		if got, err := Apply(code, bad); err == nil {
			t.Errorf("%v: no error, and %q", bad, got)
		}
	}
}

type named struct {
	Reader
	d Description
}

func (n named) Describe() Description { return n.d }

func TestRegistry(t *testing.T) {
	var r Registry
	a := Language{Reader: named{d: Description{Name: "one", Extensions: []string{".one", ".uno"}}}}
	b := Language{Reader: named{d: Description{Name: "two", Extensions: []string{".two"}}}}
	if err := r.Add(a); err != nil {
		t.Fatal(err)
	}
	if err := r.Add(b); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Language{
		{},
		{Reader: named{d: Description{Name: "one", Extensions: []string{".x"}}}},
		{Reader: named{d: Description{Name: "three", Extensions: []string{".uno"}}}},
		{Reader: named{d: Description{Name: "four"}}},
	} {
		if r.Add(bad) == nil {
			t.Errorf("a language that should not be added was")
		}
	}
	if l, ok := r.ByFile("/songs/Late.UNO"); !ok || l.Describe().Name != "one" {
		t.Errorf("Late.UNO: %v", ok)
	}
	if _, ok := r.ByFile("song.txt"); ok {
		t.Errorf("song.txt has a language")
	}
	if l, ok := r.ByName("two"); !ok || l.Describe().Name != "two" {
		t.Errorf("two: %v", ok)
	}
	if got := r.Names(); len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Errorf("names %v", got)
	}
}

type shelfOnly struct{}

func (shelfOnly) Presets() []Entry { return []Entry{{Name: "one"}} }

type inParts struct{ Reader }

func (inParts) Abilities() []any { return []any{shelfOnly{}} }

// As finds an ability a language answers itself, and one it answers
// through another value; and none where it has none.
func TestAs(t *testing.T) {
	if s, ok := As[Shelf](shelfOnly{}); !ok || len(s.Presets()) != 1 {
		t.Errorf("its own ability: %v", ok)
	}
	if s, ok := As[Shelf](inParts{}); !ok || s.Presets()[0].Name != "one" {
		t.Errorf("an ability among its Abilities: %v", ok)
	}
	if _, ok := As[Varier](inParts{}); ok {
		t.Errorf("an ability it has not")
	}
	if _, ok := As[Shelf](nil); ok {
		t.Errorf("no language has an ability")
	}
}

func TestDrumNames(t *testing.T) {
	d := DrumNames{Names: []string{"bd", ""}, Prefixes: []DrumPrefix{{Prefix: "sp:", Shown: "@sp."}, {Prefix: "", Shown: "x"}}}
	for _, c := range []struct{ voice, drum, shown string }{
		{"bd", "bd", "bd"}, {"sp:808sd", "808sd", "@sp.808sd"}, {"sawsynth", "", ""}, {"sp:", "", ""}, {"", "", ""},
	} {
		if drum, shown := d.Drum(c.voice); drum != c.drum || shown != c.shown {
			t.Errorf("Drum(%q) = %q, %q, want %q, %q", c.voice, drum, shown, c.drum, c.shown)
		}
	}
	if drum, shown := (DrumNames{}).Drum("bd"); drum != "" || shown != "" {
		t.Errorf("a language with no drums names one")
	}
}
