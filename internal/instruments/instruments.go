// Package instruments fetches free SFZ instruments for susynth's
// built-in player (// keys plays sfz piano) and for sfizz. Each is a public
// repository pinned at one commit, with a licence that lets anyone use and
// share it; nothing is fetched until asked for.
package instruments

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/CurtisD4q/susynth/internal/dirlock"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// Instrument is one that can be installed.
type Instrument struct {
	Name    string // what it is asked for by: // keys plays sfz piano
	Title   string
	About   string
	Repo    string // on GitHub: owner/name
	Commit  string // the commit fetched, so what is installed is what was tried
	File    string // its SFZ file, inside the repository
	Licence string
	Credit  string
	Size    string // roughly, on disk
	// Trim turns the instrument up or down, in dB, to sit with the others
	// and Glicol's own synths: its samples as recorded, played as its file
	// says, are that much off them.
	Trim float64
}

// TrimOf is the trim of the instrument file names, when it names one of
// the catalogue; a path's is 0, as the file is somebody's own.
func TrimOf(file string) float64 {
	if i, ok := Find(file); ok {
		return i.Trim
	}
	return 0
}

// Catalogue is what can be installed. Each was read and played with the
// built-in player before it was listed here, and its licence read from its
// own repository.
var Catalogue = []Instrument{
	{Name: "piano", Title: "Splendid Grand Piano", About: "a grand piano in four velocity layers",
		Repo: "sfzinstruments/SplendidGrandPiano", Commit: "1c595d827b7fd7f0be3134aaed0f90b3662a09cf", File: "Splendid Grand Piano.sfz",
		Licence: "public domain", Credit: "samples released by AKAI", Size: "150 MB"},
	{Name: "rhodes", Title: "jRhodes3d", About: "a 1977 Rhodes Mark I electric piano",
		Repo: "sfzinstruments/jlearman.jRhodes3d", Commit: "4508215a0ec6613a2af19d6f4dc7b329e0e7bba0", File: "jRhodes3d-mono.sfz",
		Licence: "CC BY 4.0 (samples), CC0 (the rest)", Credit: "sampled by Jeff Learman", Size: "190 MB",
		// measured: 15 dB over the piano and peaking past full scale (+4 dB)
		Trim: -14},
	{Name: "bass", Title: "Meatbass (plucked)", About: "a double bass, plucked",
		Repo: "sfzinstruments/karoryfer.meatbass", Commit: "ac9e859564bda286ab5ec672d00ff1aa2fef2895", File: "Programs/04_pizz.sfz",
		Licence: "CC0", Credit: "Karoryfer Samples", Size: "530 MB",
		// measured: 4 to 9 dB under the piano on the same notes
		Trim: 4},
	{Name: "bowed-bass", Title: "Meatbass (bowed)", About: "the same double bass, bowed (it shares the bass's files)",
		Repo: "sfzinstruments/karoryfer.meatbass", Commit: "ac9e859564bda286ab5ec672d00ff1aa2fef2895", File: "Programs/arco_basic.sfz",
		Licence: "CC0", Credit: "Karoryfer Samples", Size: "530 MB"},
	{Name: "drums", Title: "Swirly Drums (basic kit)", About: "an acoustic drum kit on the General MIDI keys (36 kick, 38 snare, 42 and 46 hats, 49 crash)",
		Repo: "sfzinstruments/karoryfer.swirly-drums", Commit: "c40dafe0011cb2e54c0c220ff0fa308a11fc60f5", File: "Programs/Basic_kit.sfz",
		Licence: "CC0", Credit: "Karoryfer Samples", Size: "2.6 GB",
		// measured: kick and snare 7 dB under Glicol's 808 kick and snare,
		// and their peaks 6 to 9 dB lower
		Trim: 6},
}

// Find is the instrument of that name.
func Find(name string) (Instrument, bool) {
	for _, i := range Catalogue {
		if strings.EqualFold(i.Name, strings.TrimSpace(name)) {
			return i, true
		}
	}
	return Instrument{}, false
}

// Dir is where instruments are kept.
func Dir() string { return filepath.Join(paths.DataDir(), "instruments") }

// folder is where one instrument's repository is unpacked: instruments
// from the same repository share it.
func (i Instrument) folder() string {
	return filepath.Join(Dir(), strings.ReplaceAll(i.Repo, "/", "_")+"-"+i.Commit[:12])
}

// Path is the instrument's SFZ file, and whether it is installed.
func (i Instrument) Path() (string, bool) {
	p := filepath.Join(i.folder(), filepath.FromSlash(i.File))
	_, err := os.Stat(p)
	return p, err == nil
}

// Resolve turns what code gave as an SFZ file into a path: an installed
// instrument's name ("piano") is its file; anything else is taken as a
// path as it is. The error says how to install a name that is known but
// not there.
func Resolve(file string) (string, error) {
	if strings.ContainsAny(file, `/\`) || strings.HasSuffix(strings.ToLower(file), ".sfz") {
		return file, nil
	}
	i, ok := Find(file)
	if !ok {
		return file, nil
	}
	p, ok := i.Path()
	if !ok {
		return "", fmt.Errorf("the instrument %q is not installed: susynth instruments install %s fetches it (%s)", i.Name, i.Name, i.Size)
	}
	return p, nil
}

// maxUnpacked is the most an instrument may come to on disk, and maxFiles
// the most files, so a wrong or hostile archive cannot fill the disk.
const (
	maxUnpacked = 8 << 30
	maxFiles    = 200000
)

// Source is where archives are fetched from; tests point it elsewhere.
var Source = "https://codeload.github.com"

// Waiting is called when Install waits for another susynth that is
// installing.
var Waiting = func() {}

// Install fetches an instrument, if it is not there already. progress is
// told how many bytes have come in and, when known, how many there are.
// One susynth installs at a time: another waits, and says so (Waiting).
func Install(ctx context.Context, i Instrument, progress func(done, total int64)) error {
	if _, ok := i.Path(); ok {
		return nil
	}
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	unlock, locked, err := dirlock.Long(ctx, Dir(), Waiting)
	if err != nil {
		return err
	}
	defer unlock()
	if _, ok := i.Path(); ok {
		return nil // the other one fetched it
	}
	if locked { // what one that was killed had fetched
		zips, _ := filepath.Glob(filepath.Join(Dir(), "fetch-*.zip"))
		partial, _ := filepath.Glob(filepath.Join(Dir(), "*.partial"))
		for _, f := range append(zips, partial...) {
			os.RemoveAll(f)
		}
	}
	dest := i.folder()
	tmp := dest + ".partial"
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	err = fetchZip(ctx, i, tmp, progress)
	if err != nil && ctx.Err() == nil {
		// some networks let git through and not the archive
		os.RemoveAll(tmp)
		if gerr := fetchGit(ctx, i, tmp); gerr != nil {
			return fmt.Errorf("%w (and with git: %w)", err, gerr)
		}
		err = nil
	}
	if err != nil {
		return err
	}
	if _, serr := os.Stat(filepath.Join(tmp, filepath.FromSlash(i.File))); serr != nil {
		return fmt.Errorf("what came does not hold %s", i.File)
	}
	os.RemoveAll(dest)
	return os.Rename(tmp, dest)
}

// Remove deletes an installed instrument's files (and so any other
// instrument from the same repository).
func Remove(i Instrument) error { return os.RemoveAll(i.folder()) }

func fetchZip(ctx context.Context, i Instrument, into string, progress func(done, total int64)) error {
	url := fmt.Sprintf("%s/%s/zip/%s", strings.TrimRight(Source, "/"), i.Repo, i.Commit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Timeout: 6 * time.Hour}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetching %s: %s", i.Title, resp.Status)
	}
	f, err := os.CreateTemp(Dir(), "fetch-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	var done int64
	buf := make([]byte, 1<<20)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if done += int64(n); done > maxUnpacked {
				return errors.New("the archive is far bigger than it should be")
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			if progress != nil {
				progress(done, resp.ContentLength)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	zr, err := zip.NewReader(f, done)
	if err != nil {
		return fmt.Errorf("what came is not an archive: %w", err)
	}
	return unpack(zr, into)
}

// unpack writes an archive's files under into, without the one folder
// GitHub wraps them in. Nothing is written outside into, links are left
// out, and the total is limited.
func unpack(zr *zip.Reader, into string) error {
	if len(zr.File) > maxFiles {
		return errors.New("the archive has too many files")
	}
	var total int64
	for _, zf := range zr.File {
		name := filepath.ToSlash(zf.Name)
		if i := strings.Index(name, "/"); i >= 0 {
			name = name[i+1:] // the wrapping folder
		} else {
			continue
		}
		if name == "" || zf.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("the archive has a file that would land outside its folder (%s)", zf.Name)
		}
		dest := filepath.Join(into, filepath.FromSlash(name))
		if zf.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
			continue
		}
		if total += int64(zf.UncompressedSize64); total > maxUnpacked {
			return errors.New("the archive unpacks to far more than it should")
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := writeOne(zf, dest); err != nil {
			return err
		}
	}
	return nil
}

func writeOne(zf *zip.File, dest string) error {
	r, err := zf.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	// no more than the file says it holds, whatever is really in there
	if _, err := io.Copy(w, io.LimitReader(r, int64(zf.UncompressedSize64))); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}

// fetchGit fetches the one commit with git, where git is installed.
func fetchGit(ctx context.Context, i Instrument, into string) error {
	git, err := exec.LookPath("git")
	if err != nil {
		return errors.New("git is not installed")
	}
	run := func(args ...string) error {
		cmd := exec.CommandContext(ctx, git, args...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	url := "https://github.com/" + i.Repo + ".git"
	if err := run("init", "-q", into); err != nil {
		return err
	}
	if err := run("-C", into, "fetch", "-q", "--depth", "1", url, i.Commit); err != nil {
		return err
	}
	if err := run("-C", into, "-c", "advice.detachedHead=false", "checkout", "-q", "FETCH_HEAD"); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(into, ".git")) // the files are what is wanted
}
