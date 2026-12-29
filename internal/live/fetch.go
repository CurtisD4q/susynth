package live

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
// samples folder under its name (kick.wav), and where it came from is
// written down (fetched.go), so it is fetched once.

var fetching struct {
	sync.Mutex
	hosts map[string]bool
	any   bool
	// how many samples were asked for since susynth started, and the bytes
	// that came
	count int
	bytes int64
}

// What is fetched while susynth runs, at most: a yes to a site is not a yes
// to any number of samples.
const (
	maxFetches    = 500
	maxFetchBytes = 1 << 30
	maxFetchTime  = 10 * time.Minute // of one run of a set
)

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

// haveWanted reports whether a wanted sample is here already: a sample by
// that name that is the person's own, or was fetched from the same place.
// own is set for one of the person's own.
func haveWanted(dir string, w runner.Want) (have, own bool) {
	sm, _ := sampleCalled(w.Name)
	if sm == nil {
		return false, false
	}
	f, same, was := fetchedAs(dir, w.Name)
	switch {
	case was && f.URL == w.URL:
		return true, false
	case was && same:
		return false, false // fetched from elsewhere: it is another sample now
	}
	return true, true
}

// errOwn is why a sample is not fetched whose name one of the person's has.
var errOwn = errors.New("a file of yours in the samples folder has its name, and is left as it is")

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
	fetching.Lock()
	over := fetching.count >= maxFetches || fetching.bytes >= maxFetchBytes
	if !over {
		fetching.count++
	}
	fetching.Unlock()
	if over {
		return fmt.Errorf("\\%s is not fetched: up to %d samples, or %d MB, are fetched before susynth is started again", w.Name, maxFetches, maxFetchBytes>>20)
	}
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
	fetching.Lock()
	fetching.bytes += int64(len(b))
	fetching.Unlock()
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
	return keepFetched(dir, w, ext, b)
}

// keepFetched puts a fetched sample in the samples folder. One fetched
// before under its name gives way; a file of the person's does not.
func keepFetched(dir string, w runner.Want, ext string, b []byte) error {
	list, before := fetchedList(), ""
	for _, kind := range fetchedKinds {
		old := filepath.Join(dir, w.Name+kind)
		if _, err := os.Lstat(old); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if f, ok := list[old]; !ok || sumOf(old) != f.SHA256 {
			return fmt.Errorf("\\%s is not fetched: %w", w.Name, errOwn)
		}
		if kind != ext {
			before = old
		}
	}
	file, sum := filepath.Join(dir, w.Name+ext), sha256.Sum256(b)
	if err := setFetched(file, fetched{URL: w.URL, SHA256: hex.EncodeToString(sum[:])}); err != nil {
		return err
	}
	if err := safefile.Write(file, b, 0o644); err != nil {
		return err
	}
	if before != "" {
		os.Remove(before)
	}
	return nil
}

// wanted sorts the samples a set's JavaScript asked for from the web:
// those to fetch now, the notes to say, and whether the run must stop
// here, because the person must first say a site may be fetched from (an
// "ask" note, one for each site) or an address is not one.
func wanted(wants []runner.Want) (need []runner.Want, notes []Note, stop bool) {
	dir := samplesFolder()
	asked := map[string]int{} // a site's note, by its place in notes
	names := map[string][]string{}
	for i, w := range wants {
		host, err := hostOf(w)
		if slices.ContainsFunc(wants[:i], func(x runner.Want) bool { return x.Name == w.Name && x.URL == w.URL }) {
			continue
		}
		have, own := false, false
		if err == nil {
			have, own = haveWanted(dir, w)
		}
		switch {
		case err != nil:
			notes = append(notes, Note{Kind: "err", Line: w.Line, Text: err.Error()})
			stop = true
		case synth.IsBuiltinSample(w.Name):
			notes = append(notes, Note{Kind: "log", Warn: true, Text: fmt.Sprintf("line %d: \\%s is a sample a module brings, so the one at %s is not fetched", w.Line, w.Name, host)})
		case have:
			// fetched before, or the person's own sample has the name
			if was := formerly(dir, w.Name); own && was != "" && was != w.URL {
				notes = append(notes, Note{Kind: "log", Warn: true, Text: fmt.Sprintf("line %d: \\%s in your samples folder is not the one at %s, and is what plays: take it out of the folder for that one to be fetched", w.Line, w.Name, host)})
			}
		case !HostAllowed(host):
			at, was := asked[host]
			if !was {
				at = len(notes)
				asked[host] = at
				notes = append(notes, Note{Kind: "ask", Line: w.Line, Host: host})
			}
			names[host] = append(names[host], `\`+w.Name)
			notes[at].Count = len(names[host])
			notes[at].Text = fmt.Sprintf("this set asks to fetch %s from %s, which this computer has not been told it may fetch from", someOf(names[host]), host)
			stop = true
		default:
			need = append(need, w)
		}
	}
	if len(need) > maxFetches {
		notes = append(notes, Note{Kind: "err", Line: need[0].Line, Text: fmt.Sprintf("this set asks to fetch %d samples: %d at most are", len(need), maxFetches)})
		stop = true
	}
	if stop {
		need = nil
	}
	return need, notes, stop
}

// someOf is a list of samples said shortly: how many, and the first few.
func someOf(names []string) string {
	switch n := len(names); {
	case n == 1:
		return names[0]
	case n <= 4:
		return fmt.Sprintf("%d samples (%s)", n, strings.Join(names, ", "))
	default:
		return fmt.Sprintf("%d samples (%s, …)", n, strings.Join(names[:3], ", "))
	}
}

// samplesFolder is the folder a set's own samples are in: the one that was read,
// which is the person's choice in Settings, and else the one there is by default.
func samplesFolder() string {
	if dir := synth.SamplesFolder(); dir != "" {
		return dir
	}
	return paths.SamplesDir()
}

// fetchAll fetches samples into the samples folder and reads the folder
// again. ok is false when one could not be fetched.
func fetchAll(need []runner.Want) (notes []Note, ok bool) {
	dir := samplesFolder()
	ok = true
	ctx, cancel := context.WithTimeout(context.Background(), maxFetchTime)
	defer cancel()
	for _, w := range need {
		if err := fetchSample(ctx, dir, w); err != nil {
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
