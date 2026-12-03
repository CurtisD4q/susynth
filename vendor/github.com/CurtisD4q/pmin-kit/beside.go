package mint

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

// Programs side by side.
//
// A second program is opened next to this one by the terminal, which
// already knows how to split its window: tmux, kitty and WezTerm each have
// a command for it. Each program then runs as its own process, with its
// own keys and its own state, and the terminal draws both. Where the
// terminal cannot split, the second program is handed the whole terminal
// until it ends (Handover), as before.
//
// A program started this way is told where to open with --screen NAME,
// and what to have selected with --select TEXT (see StartSelection).

// ErrNoBeside is what OpenBeside returns when the terminal cannot open a
// second program beside this one.
var ErrNoBeside = errors.New("this terminal cannot open a program beside this one")

// lookPath and runSplit are replaced by tests.
var (
	lookPath = exec.LookPath
	runSplit = func(name string, args ...string) error { return exec.Command(name, args...).Run() }
)

// BesideHow names what would open a program beside this one: "tmux",
// "kitty" or "wezterm", or "" when nothing can.
func BesideHow() string {
	has := func(bin string) bool { _, err := lookPath(bin); return err == nil }
	switch {
	case os.Getenv("TMUX") != "" && has("tmux"):
		return "tmux"
	case os.Getenv("KITTY_WINDOW_ID") != "" && os.Getenv("KITTY_LISTEN_ON") != "" && has("kitty"):
		// kitty takes commands only when remote control is on, which is
		// what KITTY_LISTEN_ON says.
		return "kitty"
	case os.Getenv("WEZTERM_PANE") != "" && has("wezterm"):
		return "wezterm"
	}
	return ""
}

// OpenBeside opens argv, a program and its arguments, in a new pane to the
// right of this one, in folder dir ("" for this program's). The program is
// started directly, never through a shell. It returns how it was opened
// (see BesideHow), or ErrNoBeside when the terminal cannot do it.
func OpenBeside(argv []string, dir string) (how string, err error) {
	if len(argv) == 0 || argv[0] == "" {
		return "", errors.New("nothing to run")
	}
	how = BesideHow()
	if how == "" {
		return "", ErrNoBeside
	}
	path, err := lookPath(argv[0])
	if err != nil {
		return "", err
	}
	if abs, aerr := filepath.Abs(path); aerr == nil {
		path = abs
	}
	cmd := append([]string{path}, argv[1:]...)
	var args []string
	switch how {
	case "tmux":
		args = []string{"split-window", "-h"}
		if dir != "" {
			args = append(args, "-c", dir)
		}
		// tmux runs one word through a shell and several directly, so a
		// program with no arguments is started by env.
		if len(cmd) == 1 {
			cmd = []string{"env", cmd[0]}
		}
		args = append(append(args, "--"), cmd...)
	case "kitty":
		args = []string{"@", "launch", "--location=vsplit"}
		if dir != "" {
			args = append(args, "--cwd", dir)
		}
		args = append(append(args, "--"), cmd...)
	case "wezterm":
		args = []string{"cli", "split-pane", "--right"}
		if dir != "" {
			args = append(args, "--cwd", dir)
		}
		args = append(append(args, "--"), cmd...)
	}
	if err := runSplit(how, args...); err != nil {
		return "", err
	}
	return how, nil
}

// OpenBeside opens argv beside this program where the terminal can (see
// OpenBeside), and otherwise hands it the whole terminal until it ends.
// beside says which happened; code is the program's exit status when it
// was handed the terminal.
func (c *Ctx) OpenBeside(argv []string, dir string) (beside bool, code int, err error) {
	how, err := OpenBeside(argv, dir)
	if err == nil {
		c.Toast("Opened beside this one, in a new " + how + " pane")
		return true, 0, nil
	}
	if !errors.Is(err, ErrNoBeside) {
		return false, -1, err
	}
	code, err = c.Handover(argv, dir, nil)
	return false, code, err
}

// startSelection is what --select gave.
var startSelection string

// StartSelection is the text given with --select when the program was
// started: what the program that opened this one had selected (a host, a
// file, a job). The screen opened with --screen uses it to start on that
// row. It is "" when the program was started without one.
func StartSelection() string { return startSelection }

// BesideArgs is the command line that opens this same program on the
// screen named screen with sel selected: for OpenBeside, when one program
// shows two of its pages side by side.
func BesideArgs(screen, sel string) []string {
	exe, err := os.Executable()
	if err != nil {
		exe = os.Args[0]
	}
	args := []string{exe}
	if screen != "" {
		args = append(args, "--screen", screen)
	}
	if sel != "" {
		args = append(args, "--select", sel)
	}
	return args
}
