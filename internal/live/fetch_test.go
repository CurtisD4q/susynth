package live

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"

	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
)

// toneWAV is a quarter of a second of a loud 440 Hz tone, as a WAV file.
func toneWAV() []byte {
	const rate, n = 44100, 11025
	var b bytes.Buffer
	le := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	le(uint32(36 + n*2))
	b.WriteString("WAVEfmt ")
	le(uint32(16))
	le(uint16(1))
	le(uint16(1))
	le(uint32(rate))
	le(uint32(rate * 2))
	le(uint16(2))
	le(uint16(16))
	b.WriteString("data")
	le(uint32(n * 2))
	for i := range n {
		le(int16(20000 * math.Sin(2*math.Pi*440*float64(i)/rate)))
	}
	return b.Bytes()
}

// sampleSite is a site with samples on it, and how many times it was asked.
func sampleSite(t *testing.T) (site *httptest.Server, host string, asked *atomic.Int32) {
	t.Helper()
	asked = new(atomic.Int32)
	mux := http.NewServeMux()
	mux.HandleFunc("/kick.wav", func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Write(toneWAV())
	})
	mux.HandleFunc("/words.wav", func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Write([]byte("<html>not a sound</html>"))
	})
	mux.HandleFunc("/huge.wav", func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Write(toneWAV()[:44])
		w.Write(make([]byte, synth.MaxSampleFile+10))
	})
	mux.HandleFunc("/gone.wav", http.NotFound)
	site = httptest.NewServer(mux)
	t.Cleanup(site.Close)
	u, _ := url.Parse(site.URL)
	return site, u.Host, asked
}

// ownFolders gives the test a data folder of its own, and no site allowed.
func ownFolders(t *testing.T) (samples string) {
	t.Helper()
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	AllowHosts(nil)
	AllowAnyHost(false)
	fetching.count, fetching.bytes = 0, 0
	synth.LoadSamples(paths.SamplesDir())
	t.Cleanup(func() {
		AllowHosts(nil)
		AllowAnyHost(false)
		synth.LoadSamples(filepath.Join(t.TempDir(), "none"))
	})
	return paths.SamplesDir()
}

func kinds(ns []Note) string {
	var s []string
	for _, n := range ns {
		s = append(s, n.Kind+": "+n.Text)
	}
	return strings.Join(s, "\n")
}

func TestASetAsksBeforeItFetches(t *testing.T) {
	dir := ownFolders(t)
	site, host, asked := sampleSite(t)
	code := "// ##addSampleFiles(\"kick\", \"" + site.URL + "/kick.wav\")#\no: seq 60 >> sp \\kick"

	// not allowed: nothing is fetched, nothing plays, and it asks
	out, notes, _ := render(t, code, 1)
	if asked.Load() != 0 {
		t.Fatalf("the site was asked %d times before it was allowed", asked.Load())
	}
	if len(notes) != 1 || notes[0].Kind != "ask" || notes[0].Host != host || notes[0].Line != 1 {
		t.Fatalf("it should ask about %s:\n%+v", host, notes)
	}
	if peak(out) != 0 {
		t.Error("it played without its sample")
	}

	// allowed: fetched once, kept with where it came from, and heard
	AllowHost(host)
	out, notes, _ = render(t, code, 1)
	for _, n := range notes {
		if (n.Kind != "log" && n.Kind != "ran") || n.Warn {
			t.Errorf("allowed, it should just fetch:\n%s", kinds(notes))
		}
	}
	if peak(out) < 0.05 {
		t.Errorf("the fetched sample is not heard: peak %v", peak(out))
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "kick.wav")); !bytes.Equal(b, toneWAV()) {
		t.Error("kick.wav is not in the samples folder as it was fetched")
	}
	if got, same, ok := fetchedAs(dir, "kick"); !ok || !same || got.URL != site.URL+"/kick.wav" {
		t.Errorf("what is written down of it: %+v %v %v", got, same, ok)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 1 {
		t.Errorf("the samples folder has %d files in it: one was fetched", len(ents))
	}
	render(t, code, 1)
	if asked.Load() != 1 {
		t.Errorf("fetched %d times: once is enough", asked.Load())
	}

	// the same name from another place is another sample: asked about again
	AllowHosts(nil)
	_, notes, _ = render(t, strings.Replace(code, site.URL, "https://elsewhere.example", 1), 1)
	if len(notes) != 1 || notes[0].Kind != "ask" || notes[0].Host != "elsewhere.example" {
		t.Errorf("another place for the same name should ask:\n%s", kinds(notes))
	}
}

// The samples folder that was chosen in Settings is the one a fetched sample goes
// in, and the person's own there are still there after it.
func TestAFetchedSampleGoesInTheChosenFolder(t *testing.T) {
	byDefault, chosen := ownFolders(t), t.TempDir()
	site, host, _ := sampleSite(t)
	if err := os.WriteFile(filepath.Join(chosen, "mine.wav"), toneWAV(), 0o644); err != nil {
		t.Fatal(err)
	}
	synth.LoadSamples(chosen)
	AllowHost(host)
	out, notes, _ := render(t, "// ##addSampleFiles(\"kick\", \""+site.URL+"/kick.wav\")#\no: seq 60 >> sp \\kick\np: seq 60 >> sp \\mine", 1)
	for _, n := range notes {
		if n.Kind == "err" || n.Warn {
			t.Errorf("%+v", n)
		}
	}
	if peak(out) < 0.05 {
		t.Error("it is not heard")
	}
	if _, err := os.Stat(filepath.Join(chosen, "kick.wav")); err != nil {
		t.Error(err)
	}
	if ents, _ := os.ReadDir(byDefault); len(ents) > 0 {
		t.Errorf("%d files in the folder that was not chosen", len(ents))
	}
}

func TestWhatIsNotFetched(t *testing.T) {
	dir := ownFolders(t)
	site, host, asked := sampleSite(t)
	other, otherHost, otherAsked := sampleSite(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/on.wav", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/kick.wav", http.StatusFound)
	})
	sender := httptest.NewServer(mux)
	defer sender.Close()
	su, _ := url.Parse(sender.URL)
	AllowHost(host)
	AllowHost(su.Host)

	for _, c := range []struct{ name, url, why string }{
		{"words", site.URL + "/words.wav", "is not kept"},
		{"huge", site.URL + "/huge.wav", "too big"},
		{"gone", site.URL + "/gone.wav", "404"},
		{"sent", sender.URL + "/on.wav", "sent on to " + otherHost},
		{"file", "file:///etc/passwd", "must be a web address"},
		{"bare", "kick.wav", "must be a web address"},
	} {
		code := "// ##addSampleFiles(\"" + c.name + "\", \"" + c.url + "\")#\no: seq 60 >> sp \\" + c.name
		out, notes, _ := render(t, code, 0.5)
		if len(notes) == 0 || notes[len(notes)-1].Kind != "err" || !strings.Contains(kinds(notes), c.why) {
			t.Errorf("%s: want an error with %q:\n%s", c.name, c.why, kinds(notes))
		}
		if peak(out) != 0 {
			t.Errorf("%s: it played", c.name)
		}
		for _, ext := range []string{".wav", ".flac", ".url"} {
			if _, err := os.Stat(filepath.Join(dir, c.name+ext)); err == nil {
				t.Errorf("%s%s was kept", c.name, ext)
			}
		}
	}
	if otherAsked.Load() != 0 {
		t.Error("a site that was not allowed was asked, by being sent on to")
	}

	// a module's samples keep their names, and the person's own sample wins
	n := asked.Load()
	_, notes, _ := render(t, "// ##addSampleFiles(\"test_kick\", \""+site.URL+"/kick.wav\")#\no: seq 60 >> sp \\test_kick", 0.5)
	if len(notes) != 2 || !notes[0].Warn || !strings.Contains(notes[0].Text, "a sample a module brings") {
		t.Errorf("a module's sample's name:\n%s", kinds(notes))
	}
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "mine.wav"), toneWAV(), 0o644)
	synth.LoadSamples(dir)
	AllowHosts(nil)
	out, notes, _ := render(t, "// ##addSampleFiles(\"mine\", \"https://nowhere.example/mine.wav\")#\no: seq 60 >> sp \\mine", 0.5)
	if len(notes) != 1 || notes[0].Kind != "ran" || peak(out) < 0.05 {
		t.Errorf("the person's own sample by that name should play, unasked:\n%s", kinds(notes))
	}
	if asked.Load() != n {
		t.Error("the site was asked for what was not wanted")
	}
}

// Live, the fetching is not waited for: the run ends, and a "again" note
// says when to run the code again.
func TestLiveFetchingIsBesideThePlaying(t *testing.T) {
	ownFolders(t)
	site, host, _ := sampleSite(t)
	AllowHost(host)
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	code := "// ##addSampleFiles(\"kick\", \"" + site.URL + "/kick.wav\")#\no: seq 60 >> sp \\kick"
	id := s.Run(code, 0)
	var got []Note
	for range 400 {
		got = append(got, s.Notes()...)
		if len(got) > 0 && got[len(got)-1].Kind == "again" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if len(got) == 0 || got[len(got)-1].Kind != "again" || got[len(got)-1].RunID != id {
		t.Fatalf("no again note:\n%s", kinds(got))
	}
	if sm, _ := synth.GlicolSample("kick"); sm == nil {
		t.Error("the sample is not there after the again note")
	}
}

// The name of a sample to fetch becomes a file's. One that would lead out
// of the samples folder is refused before any path is made of it, from
// whoever asked (a set's own JavaScript cannot; a module could), on a site
// that is allowed and has the sound.
func TestAWantedNameCannotLeaveTheSamplesFolder(t *testing.T) {
	dir := ownFolders(t)
	site, host, asked := sampleSite(t)
	AllowHost(host)
	out := filepath.Join(filepath.Dir(dir), "out")
	for _, name := range []string{"../out", "/tmp/out", "a/b", `a\b`, "", ".", "..", "_a", "Kick", "a.b", "a\n", strings.Repeat("a", 32)} {
		w := runner.Want{Name: name, URL: site.URL + "/kick.wav", Line: 1}
		if err := fetchSample(context.Background(), dir, w); err == nil {
			t.Errorf("%q is fetched", name)
		}
		if need, notes, stop := wanted([]runner.Want{w}); len(need) != 0 || !stop || len(notes) != 1 || notes[0].Kind != "err" {
			t.Errorf("%q: %v %v %v", name, need, notes, stop)
		}
	}
	long := runner.Want{Name: "kick", URL: site.URL + "/kick.wav?" + strings.Repeat("a", maxAddress)}
	if err := fetchSample(context.Background(), dir, long); err == nil {
		t.Error("an address without end is asked for")
	}
	if asked.Load() != 0 {
		t.Errorf("the site was asked %d times", asked.Load())
	}
	for _, ext := range []string{".wav", ".url"} {
		if _, err := os.Stat(out + ext); err == nil {
			t.Errorf("%s was written, outside the samples folder", out+ext)
		}
	}
	if err := fetchSample(context.Background(), dir, runner.Want{Name: "kick", URL: site.URL + "/kick.wav"}); err != nil {
		t.Errorf("a good name: %v", err)
	}
}
