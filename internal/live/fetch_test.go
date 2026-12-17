package live

import (
	"bytes"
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

	"github.com/susynth/susynth-glicol/internal/engine"

	"github.com/susynth/susynth-glicol/internal/paths"
	"github.com/susynth/susynth-glicol/internal/synth"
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
	t.Setenv("SUSYNTH_GLICOL_DATA", t.TempDir())
	AllowHosts(nil)
	AllowAnyHost(false)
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
	if got := fetchedFrom(dir, "kick"); got != site.URL+"/kick.wav" {
		t.Errorf("kick.url: %q", got)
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

	// Glicol's own samples keep their names, and the person's own sample wins
	n := asked.Load()
	_, notes, _ := render(t, "// ##addSampleFiles(\"808bd\", \""+site.URL+"/kick.wav\")#\no: seq 60 >> sp \\808bd", 0.5)
	if len(notes) != 2 || !notes[0].Warn || !strings.Contains(notes[0].Text, "one of Glicol's own") {
		t.Errorf("a Glicol sample's name:\n%s", kinds(notes))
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

// Live, the fetching is not waited for: the run ends, and a "fetched" note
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
		if len(got) > 0 && got[len(got)-1].Kind == "fetched" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if len(got) == 0 || got[len(got)-1].Kind != "fetched" || got[len(got)-1].RunID != id {
		t.Fatalf("no fetched note:\n%s", kinds(got))
	}
	if sm, _ := synth.GlicolSample("kick"); sm == nil {
		t.Error("the sample is not there after the fetched note")
	}
}
