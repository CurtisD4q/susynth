package licenses

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Everything a release archive holds has an entry in the lists of licences:
// THIRD-PARTY.md and LICENSES.md, and LICENSE-TEXTS.txt or THIRD_PARTY/ for the
// text of a licence. The test makes an archive as a release does and looks at
// what is in it: its files, the libraries compiled into each program, the files
// the programs carry inside themselves, and the parts of susynth that have a
// licence of their own. missing.txt names what is known to have no entry; the
// test fails on anything else, and on a line there that is not true any more.
//
// It says whether there is an entry, and not whether the entry is true.
func TestEverythingGivenOutHasAnEntry(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh to run scripts/dist.sh with")
	}
	l := lists{
		thirdParty: readFile(t, "../THIRD-PARTY.md"),
		licences:   readFile(t, "../LICENSES.md"),
		texts:      readFile(t, "LICENSE-TEXTS.txt"),
		missing:    map[string]string{},
	}
	makefile := readFile(t, "../Makefile")
	setting := func(name string) string {
		m := regexp.MustCompile(`(?m)^` + name + ` \??:?= *(.*)$`).FindStringSubmatch(makefile)
		if m == nil {
			t.Fatalf("the Makefile has no %s", name)
		}
		return strings.TrimSpace(m[1])
	}
	name, helpers := setting("NAME"), strings.Fields(setting("HELPERS"))
	programs := append([]string{name}, helpers...)

	files := archive(t, name, setting("FILES"), setting("HELPERS"))
	l.archive(t, files, programs)
	commands := []string{}
	for _, p := range programs {
		commands = append(commands, "./cmd/"+p)
	}
	for _, target := range strings.Fields(setting("TARGETS")) {
		l.compiled(t, files, target, packages(t, target, commands))
	}
	goroot := strings.TrimSpace(output(t, nil, "go", "env", "GOROOT"))
	for _, f := range []string{"LICENSE", "PATENTS"} {
		l.want("Go's "+f, "LICENSE-TEXTS.txt", l.hasText(readFile(t, filepath.Join(goroot, f))))
	}

	known := map[string]bool{}
	for line := range strings.Lines(readFile(t, "missing.txt")) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			what, _, _ := strings.Cut(line, " | ")
			known[strings.TrimSpace(what)] = true
		}
	}
	t.Logf("%d files in the archive; %d things looked for in the lists", len(files), l.looked)
	for _, what := range slices.Sorted(keys(l.missing)) {
		if known[what] {
			t.Logf("missing, and known to be: %s: not in %s", what, l.missing[what])
		} else {
			t.Errorf("%s has no entry in %s. Say what it is, where it is from and its licence; where nothing states one, leave the thing out", what, l.missing[what])
		}
	}
	for _, what := range slices.Sorted(keys(known)) {
		if _, still := l.missing[what]; !still {
			t.Errorf("%s is not missing any more: take its line out of licenses/missing.txt", what)
		}
	}
}

func keys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// lists is what the lists here say, and what was not found in them.
type lists struct {
	thirdParty, licences, texts string

	looked  int
	missing map[string]string // what has no entry, and the list that has none
}

func (l *lists) want(what, list string, ok bool) {
	l.looked++
	if !ok {
		l.missing[what] = list
	}
}

func (l *lists) hasText(text string) bool { return strings.Contains(l.texts, strings.TrimSpace(text)) }

// named says that a list names a file or a folder, as `it`.
func named(list string, names ...string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return strings.Contains(list, "`"+n+"`") })
}

// row is a module's row in THIRD-PARTY.md's table of Go libraries.
func (l *lists) row(module string) string {
	m := regexp.MustCompile(`(?m)^\| ` + regexp.QuoteMeta(module) + ` \|.*$`).FindString(l.thirdParty)
	return m
}

// archive looks at the files a release archive holds.
func (l *lists) archive(t *testing.T, files map[string][]byte, programs []string) {
	_, carries, ok := strings.Cut(l.licences, "\n## What a release archive carries\n")
	if !ok {
		t.Fatal("LICENSES.md does not say what a release archive carries")
	}
	carries, _, _ = strings.Cut(carries, "\nNot in the archive:")
	for _, name := range slices.Sorted(keys(files)) {
		if rest, ok := strings.CutPrefix(name, "THIRD_PARTY/"); ok {
			l.want(name, "THIRD-PARTY.md", l.row(path.Dir(rest)) != "")
			continue
		}
		l.want(name, "LICENSES.md, under what a release archive carries", named(carries, name))
	}
	for _, p := range programs {
		info, err := buildinfo.Read(bytes.NewReader(files[p]))
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		for _, d := range info.Deps {
			if d.Path == info.Main.Path+"/kit" { // susynth's own, and a Go module of its own
				continue
			}
			if d.Replace != nil {
				d = d.Replace
			}
			// a version made from a commit is listed by the commit
			version := regexp.MustCompile(`^v.*-([0-9a-f]{12})$`).ReplaceAllString(d.Version, "$1")
			l.want(d.Path+" "+version, "THIRD-PARTY.md, at that version", strings.Contains(l.row(d.Path), "| "+version+" "))
			l.want("the licence of "+d.Path, "THIRD_PARTY/ in the archive", files["THIRD_PARTY/"+d.Path+"/LICENSE"] != nil)
		}
	}
}

// pkg is a package compiled into a program, as go list gives it.
type pkg struct {
	ImportPath, Dir string
	Standard        bool
	Module          *struct {
		Path string
		Main bool
	}
	GoFiles, SFiles, HFiles, EmbedFiles []string
}

var (
	licenceFile = regexp.MustCompile(`(?i)^(licen[cs]es?|copying|notice|patents)([-._].*)?$`)
	// a source file that says it is under a licence, or whose it is
	saysLicence = regexp.MustCompile(`(?mi)^\s*(//|#|/?\*|;)+.*(copyright (\(c\)|©|\d{4})|SPDX-License|licen[cs]ed under)`)
)

// compiled looks at what is compiled into the programs for a kind of computer.
func (l *lists) compiled(t *testing.T, files map[string][]byte, target string, pkgs []pkg) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, p := range pkgs {
		if p.Standard {
			continue
		}
		dir, err := filepath.Rel(root, p.Dir)
		if err != nil {
			t.Fatal(err)
		}
		dir = filepath.ToSlash(dir)
		top := "." // the folder its module's own licence is in
		if !p.Module.Main {
			top = "vendor/" + p.Module.Path
			l.want(p.Module.Path+" (for "+target+")", "THIRD-PARTY.md", l.row(p.Module.Path) != "")
		}
		for _, e := range p.EmbedFiles {
			l.want(dir+"/"+e+", which the program carries inside itself", "THIRD-PARTY.md", named(l.thirdParty, dir+"/"+e, path.Base(e)))
		}
		for _, f := range slices.Concat(p.GoFiles, p.SFiles, p.HFiles) {
			if p.Module.Main && saysLicence.MatchString(readFile(t, filepath.Join(p.Dir, f))) {
				l.want(dir+"/"+f+", which names a licence or a holder", "LICENSES.md", named(l.licences, dir+"/"+f, dir+"/"))
			}
		}
		// the licences beside it, up to its module's top
		for at := dir; !seen[at]; at = path.Dir(at) {
			seen[at] = true
			entries, err := os.ReadDir(filepath.Join(root, at))
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if e.IsDir() || !licenceFile.MatchString(e.Name()) || strings.HasSuffix(e.Name(), ".go") {
					continue
				}
				file := path.Join(at, e.Name())
				if at == "." {
					l.want(file, "the archive", files[file] != nil)
					continue
				}
				text := readFile(t, filepath.Join(root, file))
				if at == "kit" && text == string(files[e.Name()]) { // susynth's own, again
					continue
				}
				carried := l.hasText(text)
				if rest, ok := strings.CutPrefix(file, "vendor/"); ok {
					carried = carried || string(files["THIRD_PARTY/"+rest]) == text
				} else {
					l.want(at+"/, which has a licence file of its own", "LICENSES.md", named(l.licences, file, at+"/"))
				}
				l.want("the text of "+file, "LICENSE-TEXTS.txt or THIRD_PARTY/", carried)
			}
			if at == top {
				break
			}
		}
	}
}

// archive is the files of a release archive made for Linux, by their names in
// the archive's folder.
func archive(t *testing.T, name, files, helpers string) map[string][]byte {
	t.Helper()
	out := filepath.Join(t.TempDir(), "dist")
	output(t, []string{"NAME=" + name, "FILES=" + files, "HELPERS=" + helpers, "VERSION=0", "TARGETS=linux/amd64", "OUT=" + out}, "sh", "scripts/dist.sh")
	b := readFile(t, filepath.Join(out, name+"-0-linux-amd64.tar.gz"))
	gz, err := gzip.NewReader(strings.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]byte{}
	for r := tar.NewReader(gz); ; {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return got
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		data, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		_, inside, _ := strings.Cut(h.Name, "/")
		got[inside] = data
	}
}

// packages is every package the commands are made of, for one kind of computer.
func packages(t *testing.T, target string, commands []string) []pkg {
	t.Helper()
	goos, goarch, _ := strings.Cut(target, "/")
	d := json.NewDecoder(strings.NewReader(output(t, []string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=0"},
		"go", append([]string{"list", "-deps", "-json=ImportPath,Dir,Standard,Module,GoFiles,SFiles,HFiles,EmbedFiles"}, commands...)...)))
	var all []pkg
	for {
		var p pkg
		if err := d.Decode(&p); errors.Is(err, io.EOF) {
			return all
		} else if err != nil {
			t.Fatal(err)
		}
		all = append(all, p)
	}
}

func output(t *testing.T, env []string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = ".."
	cmd.Env = append(os.Environ(), env...)
	var errs bytes.Buffer
	cmd.Stderr = &errs
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, errs.String()))
	}
	return string(out)
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
