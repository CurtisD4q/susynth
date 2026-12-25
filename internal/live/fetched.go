package live

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/CurtisD4q/min-base/clean"
	"github.com/CurtisD4q/min-base/safefile"
	"github.com/CurtisD4q/susynth/internal/dirlock"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// What was fetched is written down in one file, fetched.json in the data
// folder: for each sample's file, where it came from and the checksum of
// what came. A sample is susynth's to replace only while it is still that.
// Any other file in the samples folder is the person's own, whatever lies
// beside it, and is never written over or taken away. The list is not in
// the samples folder, for what is there may have come with somebody's pack.

// fetched is what is written down of one fetched sample.
type fetched struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

var fetchedLock sync.Mutex

func fetchedFile() string { return filepath.Join(paths.DataDir(), "fetched.json") }

// fetchedList is the list, by the samples' files; an empty one when there
// is none, or it does not read.
func fetchedList() map[string]fetched {
	list := map[string]fetched{}
	f, err := os.Open(fetchedFile())
	if err != nil {
		return list
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 16<<20))
	if err != nil || json.Unmarshal(b, &list) != nil || list == nil {
		return map[string]fetched{}
	}
	return list
}

// setFetched writes down what a file was fetched from and is.
func setFetched(file string, f fetched) error {
	fetchedLock.Lock()
	defer fetchedLock.Unlock()
	defer dirlock.Brief(paths.DataDir())() // another susynth may be fetching too
	list := fetchedList()
	list[file] = f
	b, err := json.MarshalIndent(list, "", " ")
	if err != nil {
		return err
	}
	return safefile.Write(fetchedFile(), append(b, '\n'), 0o644)
}

// fetchedAs is what was written down of the sample called name in dir:
// its file, and whether that is still as it was fetched. ok is false for
// one that was not fetched.
func fetchedAs(dir, name string) (f fetched, same, ok bool) {
	list := fetchedList()
	for _, ext := range fetchedKinds {
		file := filepath.Join(dir, name+ext)
		if f, ok = list[file]; ok {
			if _, err := os.Lstat(file); err == nil {
				return f, sumOf(file) == f.SHA256, true
			}
		}
	}
	return fetched{}, false, false
}

// fetchedKinds are the endings a fetched sample may have (synth.SoundKind).
var fetchedKinds = []string{".wav", ".flac"}

// sumOf is the checksum of a file, "" for one that cannot be read.
func sumOf(file string) string {
	st, err := os.Lstat(file)
	if err != nil || !st.Mode().IsRegular() {
		return ""
	}
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// formerly is the address an earlier susynth put beside a sample it
// fetched (kick.url). It is read to be told to the person, and for nothing
// else: anybody's pack could hold one.
func formerly(dir, name string) string {
	f, err := os.Open(filepath.Join(dir, name+".url"))
	if err != nil {
		return ""
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, maxAddress))
	return clean.Line(string(b))
}
