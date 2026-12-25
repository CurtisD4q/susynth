package live

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
)

// Whatever a set asks for, a file of the person's in the samples folder
// stays as it is: one put there, one that came with a pack, one that was
// fetched and has been changed since. What lies beside it says nothing.
func TestOnesOwnSampleIsNeverReplaced(t *testing.T) {
	dir := ownFolders(t)
	site, host, _ := sampleSite(t)
	AllowHost(host)
	set := func(name, at string) string {
		return "// ##addSampleFiles(\"" + name + "\", \"" + site.URL + at + "\")#\no: seq 60 >> sp \\" + name
	}
	os.MkdirAll(dir, 0o755)
	mine := append(toneWAV(), "mine"...)
	for _, name := range []string{"mine.wav", "other.flac"} {
		os.WriteFile(filepath.Join(dir, name), mine, 0o644)
	}
	for _, name := range []string{"mine.url", "other.url"} {
		os.WriteFile(filepath.Join(dir, name), []byte("https://elsewhere.example/x.wav\n"), 0o644)
	}
	synth.LoadSamples(dir)
	out, notes, _ := render(t, set("mine", "/kick.wav"), 0.5)
	if peak(out) < 0.05 || !strings.Contains(kinds(notes), "is not the one at "+host) {
		t.Errorf("it should play mine, and say that it does:\n%s", kinds(notes))
	}
	render(t, set("other", "/kick.wav"), 0.5) // it does not even read as sound
	for _, name := range []string{"mine.wav", "other.flac"} {
		if b, _ := os.ReadFile(filepath.Join(dir, name)); string(b) != string(mine) {
			t.Errorf("%s is not as it was", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "other.wav")); err == nil {
		t.Error("another was put beside mine under its name")
	}

	// a fetched one is replaced by the same name from elsewhere on the site
	render(t, set("kick", "/kick.wav"), 0.5)
	render(t, set("kick", "/kick.wav?2"), 0.5)
	if f, same, ok := fetchedAs(dir, "kick"); !ok || !same || !strings.HasSuffix(f.URL, "?2") {
		t.Errorf("a fetched one gives way to another: %+v %v %v", f, same, ok)
	}
	// until it is changed: then it is mine
	kick := filepath.Join(dir, "kick.wav")
	os.WriteFile(kick, mine, 0o644)
	render(t, set("kick", "/kick.wav?3"), 0.5)
	if b, _ := os.ReadFile(kick); string(b) != string(mine) {
		t.Error("a fetched sample that was changed since is written over")
	}
	// a link is not followed out of the folder
	away := filepath.Join(t.TempDir(), "away.wav")
	os.WriteFile(away, mine, 0o644)
	os.Symlink(away, filepath.Join(dir, "link.wav"))
	if err := keepFetched(dir, runner.Want{Name: "link", URL: site.URL}, ".wav", toneWAV()); err == nil {
		t.Error("it is written through a link")
	}
	// a list that does not read is no list: nothing is susynth's to replace
	os.WriteFile(filepath.Join(paths.DataDir(), "fetched.json"), []byte("{"), 0o644)
	if err := keepFetched(dir, runner.Want{Name: "kick", URL: site.URL}, ".wav", toneWAV()); err == nil {
		t.Error("with no list it is written over")
	}
}

// One yes is for a site; how much comes from it is held all the same.
func TestFetchingHasAnEnd(t *testing.T) {
	ownFolders(t)
	asked := 0
	many := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.Write(toneWAV())
	}))
	defer many.Close()
	u, _ := url.Parse(many.URL)
	var wants []runner.Want
	for i := range maxFetches + 1 {
		wants = append(wants, runner.Want{Name: fmt.Sprintf("s%d", i), URL: fmt.Sprintf("%s/%d.wav", many.URL, i), Line: 1})
	}
	// the question says how many
	_, notes, stop := wanted(wants[:12])
	if !stop || len(notes) != 1 || notes[0].Kind != "ask" || notes[0].Count != 12 || !strings.Contains(notes[0].Text, `12 samples (\s0, \s1, \s2, …)`) {
		t.Errorf("the question: %+v", notes)
	}
	AllowHost(u.Host)
	if need, notes, stop := wanted(append(wants[:2:2], wants[0], wants[1])); len(need) != 2 || stop || len(notes) != 0 {
		t.Errorf("one named twice is fetched once: %v %v", need, notes)
	}
	if need, notes, stop := wanted(wants); len(need) != 0 || !stop || notes[len(notes)-1].Kind != "err" {
		t.Errorf("too many at once: %d, %s", len(need), kinds(notes))
	}
	fetching.count = maxFetches - 2
	notes, ok := fetchAll(wants[:4])
	if ok || asked != 2 || !strings.Contains(kinds(notes), "before susynth is started again") {
		t.Errorf("asked %d times, 2 were left:\n%s", asked, kinds(notes))
	}
	fetching.count, fetching.bytes = 0, maxFetchBytes
	if _, ok := fetchAll(wants[4:5]); ok || asked != 2 {
		t.Error("no more bytes were left")
	}
}
