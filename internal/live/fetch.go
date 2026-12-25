package live

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/CurtisD4q/min-base/safefile"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
)

// A set written for glicol.org can ask for a sample from the web:
//
//	##addSampleFiles("kick", "https://example.com/kick.wav")#
//
// There the browser fetches it. Here nothing is fetched from a site until
// the person has said that site may be (AllowHost): a set is code from
// anywhere, and should not be able to make this computer call wherever it
// likes. A sample that is fetched is checked to be sound, and kept in the
// samples folder under its name, with the place it came from beside it
// (kick.wav and kick.url), so it is fetched once and is there to see.

var fetching struct {
	sync.Mutex
	hosts map[string]bool
	any   bool
}

// AllowHost says sets may fetch samples from host (as a URL has it:
// example.com, or example.com:8080).
func AllowHost(host string) {
	fetching.Lock()
	if fetching.hosts == nil {
		fetching.hosts = map[string]bool{}
	}
	fetching.hosts[strings.ToLower(host)] = true
	fetching.Unlock()
}

// AllowHosts says which hosts sets may fetch samples from, and no others.
func AllowHosts(hosts []string) {
	fetching.Lock()
	fetching.hosts = map[string]bool{}
	for _, h := range hosts {
		fetching.hosts[strings.ToLower(h)] = true
	}
	fetching.Unlock()
}

// AllowAnyHost says sets may fetch samples from anywhere: for one command
// the person ran on a set they chose (render -fetch).
func AllowAnyHost(on bool) {
	fetching.Lock()
	fetching.any = on
	fetching.Unlock()
}

// HostAllowed reports whether sets may fetch samples from host.
func HostAllowed(host string) bool {
	fetching.Lock()
	defer fetching.Unlock()
	return fetching.any || fetching.hosts[strings.ToLower(host)]
}

// fetchTimeout is how long one sample may take to arrive.
const fetchTimeout = 30 * time.Second

// wantedName is a name a fetched sample may have. It becomes the name of a
// file in the samples folder, and may come from a module: whoever asked,
// it is held to this before any path is made of it.
var wantedName = regexp.MustCompile(`^[a-z0-9][a-z0-9_]{0,30}$`)

// maxAddress is how long a wanted sample's address may be.
const maxAddress = 2048

// hostOf is the host a wanted sample is on, or what is wrong with its name
// or with where it is said to be.
func hostOf(w runner.Want) (string, error) {
	if !wantedName.MatchString(w.Name) {
		return "", fmt.Errorf("a sample to fetch is called %.60q: a sample's name is lower-case letters, digits and _", w.Name)
	}
	if len(w.URL) > maxAddress {
		return "", fmt.Errorf("\\%s is not fetched: its address is %d characters long", w.Name, len(w.URL))
	}
	u, err := url.Parse(w.URL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("addSampleFiles(%q, %q): where it is must be a web address, https://...", w.Name, w.URL)
	}
	return strings.ToLower(u.Host), nil
}

// samplePath is where a fetched sample is kept, and where its address is.
func samplePath(dir, name, ext string) (file, from string) {
	return filepath.Join(dir, name+ext), filepath.Join(dir, name+".url")
}

// fetchedFrom is the address a sample in the samples folder was fetched
// from: "" for one that was not fetched (it is the person's own).
func fetchedFrom(dir, name string) string {
	_, from := samplePath(dir, name, "")
	b, err := os.ReadFile(from)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// have reports whether a wanted sample is here already: a sample by that
// name that is the person's own, or was fetched from the same place.
func haveWanted(dir string, w runner.Want) bool {
	sm, _ := sampleCalled(w.Name)
	if sm == nil {
		return false
	}
	from := fetchedFrom(dir, w.Name)
	return from == "" || from == w.URL
}

// fetchSample fetches a wanted sample into the samples folder. Its host,
// and any host it is sent on to, must be allowed.
func fetchSample(ctx context.Context, dir string, w runner.Want) error {
	host, err := hostOf(w)
	if err != nil {
		return err
	}
	if !HostAllowed(host) {
		return fmt.Errorf("\\%s is not fetched: this computer has not been told it may fetch from %s", w.Name, host)
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("it is sent on too many times")
		}
		if !HostAllowed(req.URL.Host) {
			return fmt.Errorf("it is sent on to %s, which this computer has not been told it may fetch from", req.URL.Host)
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.URL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("\\%s could not be fetched from %s: %w", w.Name, req.URL.Host, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("\\%s could not be fetched from %s: it answered %s", w.Name, req.URL.Host, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, synth.MaxSampleFile+1))
	if err != nil {
		return fmt.Errorf("\\%s could not be fetched from %s: %w", w.Name, req.URL.Host, err)
	}
	if len(b) > synth.MaxSampleFile {
		return fmt.Errorf("\\%s at %s is over %d MB: too big to be a sample", w.Name, req.URL.Host, synth.MaxSampleFile>>20)
	}
	ext, err := synth.SoundKind(b)
	if err != nil {
		return fmt.Errorf("\\%s from %s is not kept: %w", w.Name, req.URL.Host, err)
	}
	if _, err := paths.Ensure(dir); err != nil {
		return err
	}
	// one fetched before under this name, of another kind, gives way
	for _, old := range []string{".wav", ".flac"} {
		if old != ext && fetchedFrom(dir, w.Name) != "" {
			os.Remove(filepath.Join(dir, w.Name+old))
		}
	}
	file, from := samplePath(dir, w.Name, ext)
	if err := safefile.Write(file, b, 0o644); err != nil {
		return err
	}
	return safefile.WriteString(from, w.URL+"\n", 0o644)
}

// wanted sorts the samples a set's JavaScript asked for from the web:
// those to fetch now, the notes to say, and whether the run must stop
// here, because the person must first say a site may be fetched from (an
// "ask" note, one for each site) or an address is not one.
func wanted(wants []runner.Want) (need []runner.Want, notes []Note, stop bool) {
	dir := paths.SamplesDir()
	var asked []string
	for _, w := range wants {
		host, err := hostOf(w)
		switch {
		case err != nil:
			notes = append(notes, Note{Kind: "err", Line: w.Line, Text: err.Error()})
			stop = true
		case synth.IsBuiltinSample(w.Name):
			notes = append(notes, Note{Kind: "log", Warn: true, Text: fmt.Sprintf("line %d: \\%s is one of Glicol's own samples, so the one at %s is not fetched", w.Line, w.Name, host)})
		case haveWanted(dir, w):
			// fetched before, or the person's own sample has the name
		case !HostAllowed(host):
			if !slices.Contains(asked, host) {
				asked = append(asked, host)
				notes = append(notes, Note{Kind: "ask", Line: w.Line, Host: host,
					Text: fmt.Sprintf("this set asks to fetch \\%s from %s, which this computer has not been told it may fetch from", w.Name, host)})
			}
			stop = true
		default:
			need = append(need, w)
		}
	}
	if stop {
		need = nil
	}
	return need, notes, stop
}

// fetchAll fetches samples into the samples folder and reads the folder
// again. ok is false when one could not be fetched.
func fetchAll(need []runner.Want) (notes []Note, ok bool) {
	dir := paths.SamplesDir()
	ok = true
	for _, w := range need {
		if err := fetchSample(context.Background(), dir, w); err != nil {
			notes = append(notes, Note{Kind: "err", Line: w.Line, Text: err.Error()})
			ok = false
			continue
		}
		notes = append(notes, Note{Kind: "log", Text: fmt.Sprintf("fetched \\%s from %s into your samples folder", w.Name, w.URL)})
	}
	if _, _, err := synth.LoadSamples(dir); err != nil {
		notes = append(notes, Note{Kind: "log", Warn: true, Text: "samples: " + err.Error()})
	}
	return notes, ok
}
