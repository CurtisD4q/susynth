package chosen

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/modhost"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// The shelf has every language added, each found by its files' ending and
// loaded once, when it is first asked something.
func TestTheShelf(t *testing.T) {
	Start = 10 * time.Minute
	defer func() { Start = 0 }()
	data := t.TempDir()
	t.Setenv(Env, "")
	t.Setenv("SUSYNTH_DATA", data)
	t.Setenv("SUSYNTH_CACHE", filepath.Join(data, "cache"))
	dir := modules.Dir()
	if !strings.HasPrefix(dir, data) {
		t.Fatalf("the modules folder is %s", dir)
	}
	if got := All(); len(got) != 0 || For("a.knock") != nil {
		t.Errorf("with none added there are %d", len(got))
	}
	if _, err := Called("knock"); err == nil || !strings.Contains(err.Error(), "none has been added") {
		t.Errorf("asked for by name: %v", err)
	}
	if _, err := modules.Add(dir, knocktest.Module(t), false); err != nil {
		t.Fatal(err)
	}
	// one whose name comes first, with the same ending and one of its own;
	// and what claims Glicol's, which stays Glicol's
	fake := func(name, extensions string) {
		os.MkdirAll(filepath.Join(dir, name), 0o755)
		os.WriteFile(filepath.Join(dir, name, modules.ManifestFile), []byte(`{"susynth":1,"name":"`+name+`","kind":"language","version":"1","extensions":[`+extensions+`],"files":{"reader":{"name":"reader.wasm"}}}`), 0o644)
	}
	fake("aa", `".glicol"`)
	fake("zz", `".knock",".zz"`)
	fake(Name, `".glicol"`)
	var names []string
	for _, l := range All() {
		names = append(names, l.Name)
	}
	if got := strings.Join(names, " "); got != Name+" aa knock zz" {
		t.Errorf("there are %s", got)
	}
	for file, want := range map[string]string{"/a/b.knock": "knock", "b.glicol": Name, "b.zz": "zz", "b": "", "b.rb": "", ".knock": "knock"} {
		got := ""
		if l := For(file); l != nil {
			got = l.Name
		}
		if got != want {
			t.Errorf("%s is in %q, want %q", file, got, want)
		}
	}
	k := For("doors.knock")
	r, err := k.Reader()
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Read(knocktest.Set); len(got.Parts) != 2 {
		t.Errorf("read: %+v", got)
	}
	if again, _ := For("other.knock").Reader(); again != r {
		t.Error("it is loaded twice")
	}
	if _, err := k.Runner(); err == nil || err.Error() != "the knock module's language gives no notes: its sets can be read, and not played" {
		t.Errorf("to play it: %v", err)
	}
	if _, err := For("b.zz").Reader(); err == nil || !strings.HasPrefix(err.Error(), "the zz module cannot be used: ") {
		t.Errorf("one with no reader: %v", err)
	}
}

// A language that its module runs in a helper is on the shelf as another is, and is played: its
// notes come from a copy of it in the helper. One that gives notes in the sandbox is played as well.
func TestALanguageOfNotesIsOnTheShelf(t *testing.T) {
	t.Run("in a helper", func(t *testing.T) { onTheShelf(t, knocktest.Both(t)) })
	t.Run("in the sandbox", func(t *testing.T) { onTheShelf(t, knocktest.Rounds(t)) })
}

func onTheShelf(t *testing.T, folder string) {
	data := t.TempDir()
	t.Setenv(Env, "")
	t.Setenv("SUSYNTH_DATA", data)
	t.Setenv("SUSYNTH_CACHE", filepath.Join(data, "cache"))
	m, err := modules.Add(modules.Dir(), folder, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := Compile(m); err != nil {
		t.Fatalf("as it is added: %v", err)
	}
	l := For("a.rounds")
	if l == nil {
		t.Fatal("it is not on the shelf")
	}
	r, err := l.Reader()
	if err != nil {
		t.Fatal(err)
	}
	if l.host != nil {
		t.Cleanup(l.host.Close)
	}
	const set = "tempo 120\nlead:\n play 60 for 0.1\n rest 0.5"
	if got := r.Read(set); len(got.Parts) != 1 || got.Parts[0].Name != "lead" || len(got.Mistakes) != 0 {
		t.Errorf("read: %+v", got)
	}
	run, err := l.Runner()
	if err != nil {
		t.Fatal(err)
	}
	p, err := run.Engine().Start(lang.Options{SampleRate: 48000})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Update("lead:\n nothing such"); err == nil {
		t.Error("a set with a mistake is taken")
	} else if line, text, ok := run.Explain("", err); !ok || line != 2 || text == "" {
		t.Errorf("a set with a mistake: line %d %q (%v)", line, text, err)
	}
	if err := p.Update(set); err != nil {
		t.Fatal(err)
	}
	p.(runner.Unheard).Unheard(true)
	notes := 0
	for range 400 { // four seconds
		b, err := p.Render(480)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range b.Notes {
			if n.Part != "lead" || n.Pitch != 60 {
				t.Fatalf("%+v", n)
			}
			notes++
		}
	}
	if notes != 16 && notes != 15 { // one each quarter of a second
		t.Errorf("%d notes in four seconds", notes)
	}
	samplesAsItPlays(t, p)
	// its module is taken away: what is loaded goes on, and that is said
	if err := modules.Remove(modules.Dir(), "rounds"); err != nil {
		t.Fatal(err)
	}
	if got := r.Read(set + "\n"); len(got.Parts) != 1 {
		t.Errorf("read when its module is gone: %+v", got)
	}
}

// A language that was not ready in time is not lost: it is loaded when it is next asked for.
func TestALanguageThatIsSlowIsTriedAgain(t *testing.T) {
	data := t.TempDir()
	t.Setenv(Env, "")
	t.Setenv("SUSYNTH_DATA", data)
	t.Setenv("SUSYNTH_CACHE", filepath.Join(data, "cache"))
	if _, err := modules.Add(modules.Dir(), knocktest.Module(t), false); err != nil {
		t.Fatal(err)
	}
	defer func() { Start = 0 }()
	for file, start := range map[string]time.Duration{"a.knock": time.Millisecond} {
		l := For(file)
		Start = start
		if _, err := l.Reader(); !errors.Is(err, modhost.ErrSlow) || !strings.Contains(err.Error(), "it is tried again the next time") || l.Loaded() {
			t.Errorf("%s, with no time for it: %v", file, err)
		}
		Start = 0
		if r, err := l.Reader(); err != nil || r.Describe().Name != l.Name || !l.Loaded() {
			t.Errorf("%s, the next time: %v", file, err)
		}
	}
}

// A module that says it has voices sounds the notes of its language itself, in
// one more helper: what a part sounds like is the module's, but for a sample of
// the person's own. What nothing has is silent, and the set is told.
func TestAModulesOwnVoices(t *testing.T) {
	data := t.TempDir()
	t.Setenv(Env, "")
	t.Setenv("SUSYNTH_DATA", data)
	t.Setenv("SUSYNTH_CACHE", filepath.Join(data, "cache"))
	m, err := modules.Add(modules.Dir(), knocktest.Voiced(t), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := Compile(m); err != nil {
		t.Fatalf("as it is added: %v", err)
	}
	run, err := For("a.rounds").Runner()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l := For("a.rounds"); l.host.Close(); l.voices.Close() })
	if !runner.HasVoices(run) {
		t.Error("it is not known to have voices")
	}
	p, err := run.Engine().Start(lang.Options{SampleRate: 48000})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	p.(runner.Unheard).Unheard(true)
	if err := p.Update("tempo 120\nlead:\n play 60 on organ for 0.5 level 0.8 pan -1\n rest 1\nkick:\n hit thud\n rest 2\nodd:\n hit nothing\n rest 4"); err != nil {
		t.Fatal(err)
	}
	loudest := map[string][2]float32{}
	sounded := map[string]bool{}
	for range 100 { // a second: the lead twice, and between
		b, err := p.Render(480)
		if err != nil {
			t.Fatal(err)
		}
		for i, part := range b.Parts {
			peak := loudest[part]
			for j, x := range b.Sound[i] {
				peak[j%2] = max(peak[j%2], x, -x)
			}
			loudest[part] = peak
		}
		for _, n := range b.Notes {
			sounded[n.Part] = n.Sounded
		}
	}
	if x := loudest["lead"]; x[0] < 0.5 || x[1] != 0 {
		t.Errorf("the lead, on the left alone, is at %v", x)
	}
	if x := loudest["kick"]; x[0] < 0.1 || x[0] != x[1] {
		t.Errorf("the kick is at %v", x)
	}
	if x := loudest["odd"]; x[0] != 0 || len(loudest) != 3 {
		t.Errorf("a sample that is not there is at %v; the parts are %v", x, loudest)
	}
	if !sounded["lead"] || !sounded["kick"] || sounded["odd"] {
		t.Errorf("sounded: %v", sounded)
	}
	said := p.(interface{ Said() []lang.Event }).Said()
	if len(said) != 1 || said[0].Line != 9 || said[0].Text != "there is no sample called nothing" {
		t.Errorf("the set was told %+v", said)
	}
}

// samplesAsItPlays puts a sample in the samples folder as a set plays, and takes it out again: the set
// knows of it as it is run again.
func samplesAsItPlays(t *testing.T, p lang.Player) {
	t.Helper()
	dir := t.TempDir()
	put := func(name string) {
		t.Helper()
		b := []byte("RIFF\x2c\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\xbb\x00\x00\x00\x77\x01\x00\x02\x00\x10\x00data\x08\x00\x00\x00\x00\x10\x00\x20\x00\x10\x00\x00")
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("other.wav")
	if _, n, err := synth.LoadSamples(dir); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	t.Cleanup(func() { synth.LoadSamples(filepath.Join(dir, "none")) })
	runs, said := 0, p.(interface{ Said() []lang.Event }).Said
	lacks := func() bool {
		t.Helper()
		said()
		runs++ // another text each time, as one that is edited
		if err := p.Update("tempo 120\nlead:\n hit tocka\n rest 1" + strings.Repeat("\n", runs)); err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(said(), func(e lang.Event) bool { return e.Text == "there is no sample called tocka" })
	}
	if !lacks() {
		t.Error("a sample there is none of is not said to be missing")
	}
	if put("tocka.wav"); lacks() {
		t.Error("a sample that was put in the folder is not there as the set is run again")
	}
	if os.Remove(filepath.Join(dir, "tocka.wav")); !lacks() {
		t.Error("one that was taken out of it is there yet")
	}
}
