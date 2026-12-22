package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/susynth/susynth-glicol/internal/paths"
)

// The stem separator is a program of its own, in a repository of its own:
// it is large (it needs PyTorch), and few need it. It is fetched only when
// the person says so, to the question asked once after an install or with
// susynth-glicol stems install.

var stemsPage = "https://github.com/CurtisD4q/susynth-stems"

const (
	stemsTool = "susynth-stems"
	stemsSize = "1 GB, or up to 6 GB with the parts for an NVIDIA card"
	// what it ends with when Demucs's model is not on this computer
	stemsNoModel = 3
)

const stemsUsage = `usage: susynth-glicol stems [--only drums|bass|vocals|other] SONG
       susynth-glicol stems install

Splits a song (WAV, MP3, FLAC or OGG) into drums, bass, vocals and the rest, on
this computer, and puts them in your samples folder for a set to play by name:
sp \song_drums. The separator is an add-on, which install fetches.
`

// stemsCmd is susynth-glicol stems.
func stemsCmd(args []string) int {
	if len(args) == 0 || slices.Contains(args, "-h") || slices.Contains(args, "--help") {
		fmt.Fprint(os.Stderr, stemsUsage)
		return 2
	}
	if args[0] == "install" {
		return installStems(os.Stdout)
	}
	bin := findStems()
	if bin == "" {
		fmt.Fprintf(os.Stderr, "susynth-glicol: the stem separator is an add-on, and is not installed: susynth-glicol stems install fetches it (%s)\n", stemsSize)
		return 1
	}
	dir, err := paths.Ensure(paths.SamplesDir())
	if err != nil {
		fmt.Fprintln(os.Stderr, "susynth-glicol:", err)
		return 1
	}
	var out strings.Builder
	cmd := exec.Command(bin, append([]string{"-o", dir}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, &out, os.Stderr
	if err := cmd.Run(); err != nil {
		var ended *exec.ExitError
		if !errors.As(err, &ended) {
			fmt.Fprintln(os.Stderr, "susynth-glicol:", err)
		} else if ended.ExitCode() == stemsNoModel {
			fmt.Fprintln(os.Stderr, "susynth-glicol: susynth-glicol stems install fetches it")
		}
		return 1
	}
	fmt.Printf("in %s:\n", dir)
	for _, f := range strings.Fields(strings.ReplaceAll(out.String(), dir+string(filepath.Separator), "")) {
		fmt.Printf("  sp \\%s\n", strings.TrimSuffix(f, ".wav"))
	}
	return 0
}

// findStems is the separator's program: on the PATH, or where uv and pipx
// put programs. "" when it is not installed.
func findStems() string { return findTool(stemsTool) }

func findTool(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		p := filepath.Join(home, ".local", "bin", name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

// stemsInstaller is the command that installs the separator with what this
// computer has: uv, or else pipx.
func stemsInstaller(find func(string) string) []string {
	from := "git+" + stemsPage
	if uv := find("uv"); uv != "" {
		return []string{uv, "tool", "install", "--torch-backend", "auto", from}
	}
	if pipx := find("pipx"); pipx != "" {
		return []string{pipx, "install", from}
	}
	return nil
}

// installStems fetches the separator, and the model it needs.
func installStems(w io.Writer) int {
	if findStems() == "" {
		do := stemsInstaller(findTool)
		if do == nil {
			fmt.Fprintf(w, "The stem separator is a Python program, and needs uv or pipx to install it. Install uv\n(https://docs.astral.sh/uv/), or pipx from your system's packages, then run\n  susynth-glicol stems install\n")
			return 1
		}
		if !thereIs(stemsPage) {
			fmt.Fprintf(w, "The stem separator's page does not answer (%s): there is no network, or it is not published yet.\n", stemsPage)
			return 1
		}
		fmt.Fprintf(w, "Fetching the stem separator (%s): %s\n", stemsSize, strings.Join(do, " "))
		if !run(do) || findStems() == "" {
			fmt.Fprintln(w, "The stem separator was not installed. susynth-glicol itself is not affected; susynth-glicol stems install tries again.")
			return 1
		}
	}
	if !run([]string{findStems(), "--fetch"}) {
		fmt.Fprintln(w, "The separator is installed, but its model was not fetched: susynth-glicol stems install tries again.")
		return 1
	}
	fmt.Fprintln(w, "Ready: susynth-glicol stems SONG splits a song.")
	return 0
}

func run(do []string) bool {
	cmd := exec.Command(do[0], do[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run() == nil
}

// askForStems asks, once ever, whether to fetch the stem separator: after
// susynth-glicol install, at a terminal. The installer's own input is the
// script it came as (curl | sh), so the terminal itself is asked. Nothing
// is asked while there is no separator to fetch.
func askForStems(args []string) {
	if len(args) == 0 || args[0] != "install" || os.Getenv("SUDO_USER") != "" || slices.Contains(args[1:], "--system") {
		return
	}
	asked := filepath.Join(paths.DataDir(), "asked-stems")
	if _, err := os.Stat(asked); err == nil || findStems() != "" {
		return
	}
	if st, err := os.Stdout.Stat(); err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return
	}
	defer tty.Close()
	if !thereIs(stemsPage) {
		return
	}
	yes, answered := askYesNo(tty, tty, fmt.Sprintf("\nAn optional add-on splits any song into drums, bass, vocals and the rest, to use in\nyour sets. It is a separate download of about %s.\nAdd it now? (susynth-glicol stems install adds it later) [y/n] ", stemsSize))
	if !answered {
		return
	}
	if dir, err := paths.Ensure(paths.DataDir()); err == nil {
		_ = os.WriteFile(filepath.Join(dir, "asked-stems"), []byte("asked once after installing; delete this to be asked again\n"), 0o644)
	}
	if yes {
		installStems(os.Stdout)
	}
}

// askYesNo asks until it is told y or n, three times at most. Anything
// else, or no answer, is no, and not an answer.
func askYesNo(r io.Reader, w io.Writer, question string) (yes, answered bool) {
	in := bufio.NewReader(r)
	for range 3 {
		fmt.Fprint(w, question)
		line, err := in.ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
			return true, true
		case "n", "no":
			return false, true
		}
		if err != nil {
			break
		}
		question = "y or n? "
	}
	fmt.Fprintln(w)
	return false, false
}

// thereIs reports whether a web page answers, soon.
func thereIs(url string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
