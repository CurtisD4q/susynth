package ui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	mint "github.com/CurtisD4q/min-kit"
)

// Opening a viewer window from susynth-glicol (Alt+v): a new window of the
// person's terminal, running `susynth-glicol view PAGE` joined to this susynth-glicol.

// openTerm is a terminal command that opens a window running a program.
type openTerm struct {
	name string   // what to call it: "kitty", "the Viewer terminal setting"
	argv []string // the whole command
}

// termFor is the command that opens a window running cmd, titled title:
// the Viewer terminal setting's (custom) if there is one, else the
// terminal susynth-glicol is running in, else the first known terminal that is
// installed. getenv and have (is a program on the PATH?) are the
// system's; goos is runtime.GOOS. ok is false when none was found.
func termFor(custom string, cmd []string, title, goos string, getenv func(string) string, have func(string) bool) (openTerm, bool) {
	if custom = strings.TrimSpace(custom); custom != "" {
		return openTerm{"terminal", customTerm(custom, cmd)}, true // the Viewer terminal setting's
	}
	line := shellLine(cmd)
	known := map[string][]string{
		"kitty":          append([]string{"kitty", "--title", title}, cmd...),
		"wezterm":        append([]string{"wezterm", "start", "--"}, cmd...),
		"alacritty":      append([]string{"alacritty", "--title", title, "-e"}, cmd...),
		"foot":           append([]string{"foot", "--title", title}, cmd...),
		"ghostty":        append([]string{"ghostty", "--title=" + title, "-e"}, cmd...),
		"gnome-terminal": append([]string{"gnome-terminal", "--window", "--"}, cmd...),
		"ptyxis":         {"ptyxis", "--new-window", "--title=" + title, "-x", line}, // GNOME's terminal on Ubuntu 25.10 and Fedora
		// Ptyxis as a Flatpak (it runs commands on the computer, not in its sandbox)
		"ptyxis-flatpak": {"flatpak", "run", ptyxisApp, "--new-window", "--title=" + title, "-x", line},
		"kgx":            append([]string{"kgx", "-T", title, "--"}, cmd...), // GNOME Console
		// the desktop's own choice of terminal, where it has one
		"xdg-terminal-exec": append([]string{"xdg-terminal-exec"}, cmd...),
		"konsole":           append([]string{"konsole", "-e"}, cmd...),
		"xfce4-terminal":    {"xfce4-terminal", "--title", title, "-x", "sh", "-c", line},
		"xterm":             append([]string{"xterm", "-T", title, "-e"}, cmd...),
		"Terminal": {"osascript",
			"-e", `tell application "Terminal" to do script "` + appleQuote(line) + `"`,
			"-e", `tell application "Terminal" to activate`},
		"iTerm": {"osascript",
			"-e", `tell application "iTerm" to create window with default profile command "` + appleQuote(line) + `"`},
	}
	use := func(name string) (openTerm, bool) {
		if name == "ptyxis-flatpak" {
			return openTerm{"Ptyxis", known[name]}, true
		}
		return openTerm{name, known[name]}, true
	}
	flatPtyxis := func() bool { return have("flatpak") && have(flatpakPrefix+ptyxisApp) }
	// the terminal susynth-glicol is running in, by what it tells its programs
	switch {
	case getenv("KITTY_WINDOW_ID") != "" && have("kitty"):
		return use("kitty")
	case getenv("TERM_PROGRAM") == "WezTerm" && have("wezterm"):
		return use("wezterm")
	case getenv("TERM_PROGRAM") == "ghostty" && have("ghostty"):
		return use("ghostty")
	case getenv("ALACRITTY_WINDOW_ID") != "" && have("alacritty"):
		return use("alacritty")
	case strings.HasPrefix(getenv("TERM"), "foot") && have("foot"):
		return use("foot")
	case getenv("KONSOLE_VERSION") != "" && have("konsole"):
		return use("konsole")
	case getenv("GNOME_TERMINAL_SCREEN") != "" && have("gnome-terminal"):
		return use("gnome-terminal")
	case getenv("PTYXIS_VERSION") != "" && have("ptyxis"):
		return use("ptyxis")
	case getenv("PTYXIS_VERSION") != "" && flatPtyxis():
		return use("ptyxis-flatpak")
	case goos == "darwin" && getenv("TERM_PROGRAM") == "iTerm.app":
		return use("iTerm")
	case goos == "darwin":
		return use("Terminal") // it comes with every Mac
	}
	// else the desktop's choice, or the first one installed, on a desktop
	x, wayland := getenv("DISPLAY") != "", getenv("WAYLAND_DISPLAY") != ""
	if !x && !wayland {
		return openTerm{}, false
	}
	for _, name := range []string{"xdg-terminal-exec", "kitty", "wezterm", "ghostty", "alacritty", "foot", "ptyxis", "gnome-terminal", "kgx", "konsole", "xfce4-terminal", "xterm"} {
		if name == "xterm" && !x {
			continue // X only: a Wayland desktop without XWayland can't show it
		}
		if name == "ptyxis" && !have(name) && flatPtyxis() {
			return use("ptyxis-flatpak")
		}
		if have(name) {
			return use(name)
		}
	}
	return openTerm{}, false
}

// ptyxisApp is Ptyxis's Flatpak; have(flatpakPrefix+app) says whether a
// Flatpak is installed.
const (
	ptyxisApp     = "app.devsuite.Ptyxis"
	flatpakPrefix = "flatpak:"
)

// flatpakInstalled says whether Flatpak app id is installed, for this
// person or for everyone, by its folder: no flatpak command is run.
func flatpakInstalled(id string) bool {
	dirs := []string{"/var/lib/flatpak/app"}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".local/share/flatpak/app"))
	}
	for _, d := range dirs {
		if st, err := os.Stat(filepath.Join(d, id)); err == nil && st.IsDir() {
			return true
		}
	}
	return false
}

// customTerm is the Viewer terminal setting with the viewer's command put
// in: {cmd} becomes its words, {cmdline} the whole of it as one line for a
// shell; with neither, the command goes on the end.
func customTerm(custom string, cmd []string) []string {
	var out []string
	put := false
	for _, f := range strings.Fields(custom) {
		switch {
		case f == "{cmd}":
			out, put = append(out, cmd...), true
		case strings.Contains(f, "{cmdline}"):
			out, put = append(out, strings.ReplaceAll(f, "{cmdline}", shellLine(cmd))), true
		default:
			out = append(out, f)
		}
	}
	if !put {
		out = append(out, cmd...)
	}
	return out
}

// shellLine is cmd as one line a shell runs as it is.
func shellLine(cmd []string) string {
	q := make([]string, len(cmd))
	for i, w := range cmd {
		if w != "" && strings.Trim(w, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./:=") == "" {
			q[i] = w
		} else {
			q[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
		}
	}
	return strings.Join(q, " ")
}

// appleQuote makes s safe inside an AppleScript string.
func appleQuote(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

// viewCommand is the command a viewer window runs for page p, joined to
// this susynth-glicol by its socket (a terminal started by a running terminal
// server need not see this susynth-glicol's environment).
func (a *App) viewCommand(p viewPage) ([]string, error) {
	if a.views == nil {
		if a.viewsErr != nil {
			return nil, fmt.Errorf("viewer windows can't join this susynth-glicol: %w", a.viewsErr)
		}
		return nil, errors.New("viewer windows can't join this susynth-glicol")
	}
	exe, err := os.Executable()
	if err != nil {
		exe = "susynth-glicol"
	}
	return []string{exe, "view", p.name, "-socket", a.views.path}, nil
}

// openView opens a window of the person's terminal showing page p.
func (a *App) openView(p viewPage) {
	cmd, err := a.viewCommand(p)
	if err != nil {
		a.say(err.Error(), true)
		return
	}
	t, ok := a.viewTerm(cmd, "susynth-glicol · "+p.title)
	line := "susynth-glicol view " + p.name
	if !ok && besideHow() != "" {
		// No window to open (over ssh, say), but the terminal can split.
		a.openViewBeside(p)
		return
	}
	if !ok {
		a.say("no terminal found: run "+line+" in another"+a.copyLine(line)+" · or name yours in Settings", true)
		return
	}
	c := exec.Command(t.argv[0], t.argv[1:]...)
	c.Stdin, c.Stdout, c.Stderr = nil, nil, nil
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // its own session: it outlives a ^C here
	if err := c.Start(); err != nil {
		a.say(fmt.Sprintf("couldn't run %s (%v): run %s in another terminal%s", t.name, err, line, a.copyLine(line)), true)
		return
	}
	go c.Wait() // a terminal that hands the window to one already running ends at once
	a.watchView(p, t.name, line)
	a.say(p.title+" opens in a new "+t.name+" window: drag it to the other monitor · q there closes it", false)
}

// viewTerm is termFor on this system, with the Viewer terminal setting.
func (a *App) viewTerm(cmd []string, title string) (openTerm, bool) {
	return termFor(a.cfg.ViewTerm, cmd, title, runtime.GOOS, os.Getenv, func(name string) bool {
		if id, ok := strings.CutPrefix(name, flatpakPrefix); ok {
			return flatpakInstalled(id)
		}
		_, err := exec.LookPath(name)
		return err == nil
	})
}

// chooseView is Alt+v: the next key, a number, is the page to open in a
// window of its own (1 Tracks, 2 the piano roll, 3 the Mixer, 4 the log),
// or 0 for the code.
func (a *App) chooseView() {
	a.awaiting, a.awaitBuf = "view", ""
	items := make([]keyChoice, 0, len(viewPages)+1)
	for i, p := range viewPages {
		items = append(items, keyChoice{key: fmt.Sprint(i + 1), label: p.title})
	}
	items = append(items, keyChoice{key: "0", label: "The code"})
	a.openKeyMenu("New window", "its number opens it · Esc cancels", items,
		"new window: "+viewChoices()+" · 0 the code · Esc cancels")
}

// viewChoices is "1 Tracks · 2 Piano roll · …", the numbers Alt+v takes.
func viewChoices() string {
	var b strings.Builder
	for i, p := range viewPages {
		if i > 0 {
			b.WriteString(" · ")
		}
		fmt.Fprintf(&b, "%d %s", i+1, p.title)
	}
	return b.String()
}

// viewKey is the key after Alt+v: a page's number opens it in a new
// window (Alt held or not); anything else lets it go.
func (a *App) viewKey(k key) {
	a.awaiting, a.awaitBuf = "", ""
	a.closeKeyMenu()
	if k.kind == kRune && k.r == '0' {
		a.openView(codePage) // the code again, in a window of its own
		return
	}
	if k.kind != kRune || k.r < '1' || int(k.r-'1') >= len(viewPages) {
		if k.kind != kEsc {
			a.say("no window opened: Alt+v then "+viewChoices()+" · 0 the code", false)
		}
		return
	}
	a.openView(viewPages[k.r-'1'])
}

// layoutSection is the Layout pane's rows on the Help page: what
// the pane beside the code on the Play page shows (as Alt+r does), and the
// pages that can have a window of their own (as Alt+v does). Enter on a
// window asks first, where the terminal can split, whether a pane beside
// this one would do. (They were a page of their own, Layout.)
func (a *App) layoutSection() mint.Section {
	var pane []mint.Row
	for i, t := range sideTools {
		pane = append(pane, mint.Action(mint.ActionOpts{
			ID:    "side:" + t.title,
			Label: t.title,
			// the value, not a hint: it changes as the pane does
			Get: func() string {
				if a.side == t.side && !a.cfg.CodeOnly {
					return fmt.Sprintf("● Alt+r %d", i+1) // ● the one shown
				}
				return fmt.Sprintf("Alt+r %d", i+1)
			},
			Does: func() string { return "shows " + t.title + " beside the code" },
			OnActivate: func(c *mint.Ctx) {
				a.ctx = c
				defer func() { a.ctx = nil }()
				a.showSide(t.side)
			},
		}))
	}
	pane = append(pane, mint.Action(mint.ActionOpts{
		ID:    "side:none",
		Label: "Code only",
		Get: func() string {
			if a.cfg.CodeOnly {
				return "● Alt+r 0"
			}
			return "Alt+r 0"
		},
		Does: func() string { return "the code alone, the whole width" },
		OnActivate: func(c *mint.Ctx) {
			a.ctx = c
			defer func() { a.ctx = nil }()
			a.setCodeOnly(true)
		},
	}))
	var wins []mint.Row
	for i, p := range append(append([]viewPage(nil), viewPages...), codePage) {
		hint := fmt.Sprintf("Alt+v %d", i+1)
		if p == codePage {
			hint = "Alt+v 0"
		}
		wins = append(wins, mint.Action(mint.ActionOpts{
			ID:    "win:" + p.name,
			Label: p.title,
			Hint:  hint,
			Does:  func() string { return "opens " + p.title + " in a window of its own" },
			OnActivate: func(c *mint.Ctx) {
				a.ctx = c
				defer func() { a.ctx = nil }()
				a.askOpenView(p)
			},
		}))
	}
	for _, pv := range a.plugSetRows() { // the set's plug-ins, each with its controls
		p := viewPage{plugViewPrefix + pv.Name, pv.Name}
		wins = append(wins, mint.Action(mint.ActionOpts{
			ID:    "win:" + p.name,
			Label: pv.Name + " (plug-in)",
			Hint:  "w on Plug-ins",
			Does:  func() string { return "opens " + pv.Name + "'s controls in a window of its own" },
			OnActivate: func(c *mint.Ctx) {
				a.ctx = c
				defer func() { a.ctx = nil }()
				a.askOpenView(p)
			},
		}))
	}
	wins = append(wins, mint.Note("a window takes its page's keys; q closes it"))
	rows := append([]mint.Row{mint.Heading("BESIDE THE CODE")}, pane...)
	rows = append(rows, mint.Spacer(), mint.Heading("A NEW WINDOW"))
	return mint.Section{Rows: append(rows, wins...)}
}

// askOpenView opens page p in a window, first asking, where the terminal
// can split (tmux, kitty, WezTerm), whether a pane beside this one would
// do. A Viewer terminal the person has named is their answer already.
func (a *App) askOpenView(p viewPage) {
	if how := besideHow(); how != "" && strings.TrimSpace(a.cfg.ViewTerm) == "" && a.ctx != nil {
		beside := "Beside this one, in a new " + how + " pane"
		where, ok := a.ctx.Choose(p.title, []string{beside, "In a window of its own"}, "a pane stays in this terminal; a window can go on another monitor")
		if !ok {
			return
		}
		if where == beside {
			a.openViewBeside(p)
			return
		}
	}
	a.openView(p)
}

// How a page is opened beside susynth-glicol: Mint's, as variables so tests can
// stand in.
var (
	besideHow  = mint.BesideHow
	openBeside = mint.OpenBeside
)

// openViewBeside opens page p in a new pane of the terminal susynth-glicol is
// in, beside it: the same viewer a window runs, joined by the socket.
func (a *App) openViewBeside(p viewPage) {
	cmd, err := a.viewCommand(p)
	if err != nil {
		a.say(err.Error(), true)
		return
	}
	how, err := openBeside(cmd, "")
	if err != nil {
		line := "susynth-glicol view " + p.name
		a.say(fmt.Sprintf("couldn't open a pane (%v): run %s in another terminal%s", err, line, a.copyLine(line)), true)
		return
	}
	a.say(p.title+" opens beside this, in a new "+how+" pane · q there closes it", false)
}

// copyLine puts a command on the clipboard, where there is one to use,
// and says so: " (copied)".
func (a *App) copyLine(line string) string {
	if a.ctx != nil && a.ctx.Copy(line, "the command") {
		return " (copied)"
	}
	return ""
}

// viewWatch is a window asked for and not yet joined: if none has joined
// by the deadline, the terminal didn't open it (an old one that takes its
// command another way, a Viewer terminal setting with a mistake), and the
// person is told how to open it by hand.
type viewWatch struct {
	term, line string
	joins      int64 // the windows joined before this one was asked for
	by         time.Time
}

// viewJoinWait is how long a terminal has to open a window: a Flatpak's
// first start can take some seconds.
const viewJoinWait = 10 * time.Second

func (a *App) watchView(p viewPage, term, line string) {
	if a.views == nil {
		return
	}
	a.viewWatch = &viewWatch{term: term, line: line, joins: a.views.joins.Load(), by: time.Now().Add(viewJoinWait)}
}

// checkViewWatch tells, once, of a window that never joined.
func (a *App) checkViewWatch(now time.Time) {
	w := a.viewWatch
	switch {
	case w == nil || a.views == nil:
	case a.views.joins.Load() > w.joins:
		a.viewWatch = nil
	case now.After(w.by):
		a.viewWatch = nil
		a.say(fmt.Sprintf("no window came from %s: run %s in another terminal%s · or name yours in Settings (Viewer terminal)",
			w.term, w.line, a.copyLine(w.line)), true)
	}
}
