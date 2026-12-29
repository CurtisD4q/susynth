package ui

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/config"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// engineCache keeps the compiled engines for the tests that start Glicol.
var engineCache = filepath.Join(os.TempDir(), "susynth-ui-test-cache")

// squareWAV is a short, loud square wave as a WAV file.
func squareWAV() []byte {
	const n = 4410
	var b bytes.Buffer
	le := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	le(uint32(36 + n*2))
	b.WriteString("WAVEfmt ")
	le(uint32(16))
	le([]uint16{1, 1})
	le([]uint32{44100, 88200})
	le([]uint16{2, 16})
	b.WriteString("data")
	le(uint32(n * 2))
	for i := range n {
		le(int16(16000 * (1 - 2*(i/50%2))))
	}
	return b.Bytes()
}

// A set that asks for a sample from the web: the person is asked, a no
// fetches nothing, a yes is remembered, fetches and plays.
func TestTheEditorAsksBeforeASetFetches(t *testing.T) {
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	t.Setenv("SUSYNTH_CONFIG", t.TempDir())
	live.AllowHosts(nil)
	defer live.AllowHosts(nil)
	defer synth.LoadSamples(filepath.Join(t.TempDir(), "none"))
	wav := squareWAV()
	asked := 0
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.Write(wav)
	}))
	defer site.Close()
	u, _ := url.Parse(site.URL)

	a := testApp()
	a.cfg = config.Default()
	a.seq = live.New(a.eng, engineCache)
	defer a.seq.Close()
	<-a.seq.Ready()
	a.ed = newEditor("// ##addSampleFiles(\"kick\", \"" + site.URL + "/kick.wav\")#\no: seq 60 >> sp \\kick\n")

	a.eval(true)
	a.pollSeq()
	if a.prompt == nil || a.prompt.kind != "fetch" || !strings.Contains(a.prompt.label, u.Host) {
		t.Fatalf("it should ask about %s: %+v", u.Host, a.prompt)
	}
	a.prompt = nil
	a.finishPrompt("fetch", "n")
	if asked != 0 || len(a.cfg.FetchHosts) != 0 || live.HostAllowed(u.Host) {
		t.Fatalf("after a no: asked %d, hosts %v", asked, a.cfg.FetchHosts)
	}

	a.eval(true)
	a.pollSeq()
	if a.prompt == nil {
		t.Fatal("it should ask again after a no")
	}
	a.prompt = nil
	a.finishPrompt("fetch", "y")
	if got := a.cfg.FetchHosts; len(got) != 1 || got[0] != u.Host {
		t.Fatalf("the yes is not kept: %v", got)
	}
	if c, _ := config.Load(); len(c.FetchHosts) != 1 {
		t.Error("the yes is not saved")
	}
	for range 400 { // it fetches beside the playing, then runs the code again
		a.pollSeq()
		if sm, _ := synth.GlicolSample("kick"); sm != nil && a.seq.Running() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if asked != 1 || !a.seq.Running() || a.prompt != nil {
		t.Errorf("after a yes: asked %d, running %v, prompt %v", asked, a.seq.Running(), a.prompt)
	}
	if _, err := os.Stat(filepath.Join(paths.SamplesDir(), "kick.wav")); err != nil {
		t.Error(err)
	}

	// Settings forgets the sites
	a.changeSetting(int(setFetch), 0, true)
	if len(a.cfg.FetchHosts) != 0 || live.HostAllowed(u.Host) {
		t.Error("Settings did not forget the site")
	}
}

// A set that asks for another Glicol: it is started beside the editor, and
// the code is run again by itself when it is there.
func TestTheEditorRunsAgainWhenTheGlicolAskedForIsThere(t *testing.T) {
	a := testApp()
	a.cfg = config.Default()
	a.seq = live.New(a.eng, engineCache)
	defer a.seq.Close()
	<-a.seq.Ready()
	a.ed = newEditor("// glicol: 0.13.5\no: sin 440 >> mul 0.1\n")
	a.eval(true)
	if a.seq.Running() {
		t.Fatal("it played before its Glicol was there")
	}
	for range 4000 { // compiling it the first time takes a while
		a.pollSeq()
		if a.seq.Running() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !a.seq.Running() || a.seq.Version() != "0.13.5" || a.runsAgain != 1 {
		t.Fatalf("running %v on Glicol %s, run again %d time(s)", a.seq.Running(), a.seq.Version(), a.runsAgain)
	}
}

// The sets folder is given the template sets once: deleted, they stay away.
func TestTheSetsFolderIsGivenTheTemplatesOnce(t *testing.T) {
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	t.Setenv("SUSYNTH_CONFIG", t.TempDir())
	a := testApp()
	a.cfg = config.Default()
	a.addTemplates()
	sets, _ := filepath.Glob(filepath.Join(paths.SetsDir(), "template-*.glicol"))
	if len(sets) != 5 || a.cfg.Templates != 1 {
		t.Fatalf("%d templates, config says %d", len(sets), a.cfg.Templates)
	}
	if c, _ := config.Load(); c.Templates != 1 {
		t.Error("that they were given is not saved")
	}
	os.Remove(sets[0])
	a.addTemplates()
	if again, _ := filepath.Glob(filepath.Join(paths.SetsDir(), "template-*.glicol")); len(again) != 4 {
		t.Errorf("a deleted template came back: %d", len(again))
	}
}

// Template sets that are as an earlier release wrote them are given today's text,
// once, and that is said. One that was changed, or deleted, is left alone.
func TestTheTemplatesAreBroughtUpToDate(t *testing.T) {
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	t.Setenv("SUSYNTH_CONFIG", t.TempDir())
	starter, ok := lang.As[lang.Starter](builtIn)
	if !ok {
		t.Fatal("the language has no starter sets")
	}
	version, sets := starter.Starters()
	today := map[string]string{}
	for _, s := range sets {
		today[s.Name] = s.Example
	}
	in := func(name string) string { return filepath.Join(paths.SetsDir(), name) }
	read := func(name string) string { b, _ := os.ReadFile(in(name)); return string(b) }
	was, err := os.ReadFile("testdata/template-house-1.5.2.glicol")
	if err != nil {
		t.Fatal(err)
	}
	if today["template-house.glicol"] == string(was) {
		t.Fatal("the module's own is as it was in 1.5.2")
	}
	os.MkdirAll(paths.SetsDir(), 0o755)
	os.WriteFile(in("template-house.glicol"), was, 0o644)
	mine := string(was) + "// mine\n"
	os.WriteFile(in("template-techno.glicol"), []byte(mine), 0o644)

	a := testApp()
	a.cfg.Templates = version
	a.addTemplates()
	if read("template-house.glicol") != today["template-house.glicol"] || read("template-techno.glicol") != mine || read("template-dnb.glicol") != "" {
		t.Errorf("the house is\n%s\nthe techno, changed, is\n%s\nand the dnb, deleted, is %q", read("template-house.glicol"), read("template-techno.glicol"), read("template-dnb.glicol"))
	}
	if !strings.Contains(a.status, "as you had not changed them: template-house.") || a.statusErr {
		t.Errorf("it says %q", a.status)
	}
	// one with a mix beside it was worked on, though its text is as it was: it is not
	// touched, and today's is put next to it, under a name that nothing has
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	os.MkdirAll(paths.SetsDir(), 0o755)
	os.WriteFile(in("template-house.glicol"), was, 0o644)
	os.WriteFile(in("template-house.state"), []byte("{}"), 0o644)
	os.WriteFile(in("template-house-2.sound"), []byte("mine"), 0o644) // kept by a set that is gone
	c := testApp()
	c.cfg.Templates = version
	c.addTemplates()
	if read("template-house.glicol") != string(was) || read("template-house.state") != "{}" || read("template-house-2.glicol") != "" || read("template-house-3.glicol") != today["template-house.glicol"] {
		t.Errorf("the house that was worked on is\n%s\nand the one beside it\n%s", read("template-house.glicol"), read("template-house-3.glicol"))
	}
	if !strings.Contains(c.status, "new beside the ones you worked on, which are left as they are: template-house-3. The drums") || !strings.Contains(c.status, "samples that are no longer there") {
		t.Errorf("it says %q", c.status)
	}
	c.status = ""
	c.addTemplates()
	if read("template-house-4.glicol") != "" || c.status != "" {
		t.Errorf("a second time: it says %q", c.status)
	}
	os.WriteFile(in("template-house.glicol"), was, 0o644) // put back by the person
	b := testApp()
	b.cfg = a.cfg
	b.addTemplates()
	if read("template-house.glicol") != string(was) {
		t.Error("it is done a second time")
	}
}
