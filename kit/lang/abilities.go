package lang

// What follows is what only some languages can do beyond reading, checking
// and writing a part's notes. Each is an ability a language answers or
// does not, and the program offers a person only what theirs can do. Like
// every call here, each takes and gives plain data, so that it is asked of
// a language in a module as of one compiled in (kit/modwire carries them).
//
// The abilities that change a set (its steps, its notes, its takes) are
// still in susynth's internal/songmodel, and come here as each is made
// plain.

// Entry is one thing a language has to show: its name, the group it is
// listed in, what it is, and code that plays it as it is.
type Entry struct{ Name, Group, Desc, Example string }

// Catalog is a language that shows a person what it has before they have
// written any: its own words with an example of each, the code that plays
// a sample or one of the program's instruments, and the set a new editor
// opens with.
type Catalog interface {
	Sounds() []Entry
	SampleExample(name string) string
	AliasExample(name string) string
	InstrumentExample(name string, drums bool) string
	BuiltinExample(name string) string
	FirstSet() string
}

// Shelf is a language that brings presets: sounds ready to put into a
// set, each a few lines of its code. A preset's example is what goes into
// the set, and its name is not one a person's own preset can take.
type Shelf interface {
	Presets() []Entry
}

// FXNamer is a language that says which of the program's built-in effects
// a set may put a part through by name (it may have words of its own for
// the others).
type FXNamer interface {
	FXNames() []string
}

// SiteWriter is a language with a site of its own that plays its sets
// (glicol.org): it writes a set as the site can play it.
type SiteWriter interface {
	Site() string
	ForSite(code string) (text string, notes []Mistake)
}

// Varier is a language whose sets can say that a part plays otherwise on
// every Nth bar, in the language's own code.
type Varier interface {
	// Varies reports whether code has such lines.
	Varies(code string) bool
	// Vary is code with each such part written as its line says, and
	// what could not be.
	Vary(code string) (string, []Mistake)
}

// Abler is a language whose abilities are not all the one value: a
// language that is a module is a Reader, and answers each ability its
// module has with a value of its own. Abilities are those values.
type Abler interface {
	Abilities() []any
}

// As is the language l as the ability T (a Checker, a Catalog), and
// whether it has it: l itself where it answers T, or the one of its
// Abilities that does. The program asks for every ability this way, so
// that a language in a module is asked as one compiled in.
func As[T any](l any) (T, bool) {
	if t, ok := l.(T); ok {
		return t, true
	}
	if a, ok := l.(Abler); ok {
		for _, x := range a.Abilities() {
			if t, ok := x.(T); ok {
				return t, true
			}
		}
	}
	var none T
	return none, false
}
