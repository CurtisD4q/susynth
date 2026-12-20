package ui

import (
	"errors"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// viewerFor joins a's viewer socket as a viewer of page at w × h (with
// no size, only the hello is sent: for a page susynth-glicol refuses, which
// closes the connection at once).
func viewerFor(t *testing.T, a *App, page string, w, h int) *viewConn {
	t.Helper()
	c, err := dialView(viewDir(), 0, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.c.Close() })
	if err := c.send(viewMsg{Kind: "hello", Page: page}); err != nil {
		t.Fatal(err)
	}
	if w == 0 {
		return c
	}
	if err := c.send(viewMsg{Kind: "size", W: w, H: h}); err != nil {
		t.Fatal(err)
	}
	return c
}

// nextFrame polls a (as each frame does) until c is sent a frame.
func nextFrame(t *testing.T, a *App, c *viewConn) viewMsg {
	t.Helper()
	got := make(chan viewMsg, 1)
	go func() {
		for {
			m, err := c.recv()
			if err != nil {
				close(got)
				return
			}
			if m.Kind == "frame" || m.Kind == "bye" {
				got <- m
				return
			}
		}
	}()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		a.pollViews()
		select {
		case m, ok := <-got:
			if !ok {
				t.Fatal("the connection closed")
			}
			return m
		case <-time.After(20 * time.Millisecond):
		}
	}
	t.Fatal("no frame")
	return viewMsg{}
}

func viewText(m viewMsg) string {
	var b strings.Builder
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			b.WriteRune(m.Cells[y*m.W+x].R)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func viewApp(t *testing.T) *App {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	a := chooseApp(t)
	if err := a.startViews(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.views.stop)
	return a
}

// A viewer is sent its page at its own size, and the page's keys pressed
// in it act on the susynth-glicol being played.
func TestViewerShowsTracksAndTakesTheirKeys(t *testing.T) {
	a := viewApp(t)
	c := viewerFor(t, a, "tracks", 70, 20)
	m := nextFrame(t, a, c)
	if m.W != 70 || m.H != 20 || len(m.Cells) != 70*20 || m.Title != "Tracks" {
		t.Fatalf("frame %dx%d with %d cells, title %q", m.W, m.H, len(m.Cells), m.Title)
	}
	if txt := viewText(m); !strings.Contains(txt, "1 drums") || !strings.Contains(txt, "▸1") {
		t.Errorf("the tracks, with the first chosen:\n%s", txt)
	}
	if m.Info != "6 playing" {
		t.Errorf("info %q", m.Info)
	}
	// ↓ chooses the second track, u mutes it: here, in the main susynth-glicol
	for _, k := range []key{{kind: kDown}, rk('u')} {
		c.send(viewMsg{Kind: "key", Key: toViewKey(k)})
	}
	for deadline := time.Now().Add(3 * time.Second); !track(a, "bass").Mute && time.Now().Before(deadline); {
		a.pollViews()
		time.Sleep(10 * time.Millisecond)
	}
	if !track(a, "bass").Mute || track(a, "drums").Mute {
		t.Error("↓ u in the viewer should mute the second track, :bass")
	}
	if a.tp.focus {
		t.Error("keys in a viewer should leave the main window's keys where they were")
	}
}

// A viewer can play, stop and record, but not quit, save or type code:
// those stay in the main window.
func TestViewerKeysStayOutOfTheEditor(t *testing.T) {
	a := viewApp(t)
	text := a.ed.Text()
	v := &viewer{page: viewPage{"roll", "Piano roll"}}
	for _, k := range []key{{kind: kCtrl, r: 'q'}, {kind: kCtrl, r: 's'}, {kind: kCtrl, r: 'e'}, rk('x'), {kind: kEnter}, {kind: kPaste, text: "hi"}} {
		a.viewKeyPressed(v, k)
	}
	if a.quit || a.prompt != nil || a.ed.Text() != text {
		t.Errorf("quit %v, prompt %v, code changed %v", a.quit, a.prompt != nil, a.ed.Text() != text)
	}
}

// Asking for a page there is none of gets a reason, and the names a
// viewer takes are forgiving.
func TestViewerPages(t *testing.T) {
	a := viewApp(t)
	c := viewerFor(t, a, "sets", 0, 0)
	if m := nextFrame(t, a, c); m.Kind != "bye" || !strings.Contains(m.Text, "tracks, roll, mixer, log") {
		t.Errorf("a page with no viewer: %+v", m)
	}
	for in, want := range map[string]string{"Tracks": "tracks", "MIXER": "mixer", "Log": "log", "piano-roll": "roll", "Piano roll": "roll"} {
		if p, ok := viewPageNamed(in); !ok || p.name != want {
			t.Errorf("%q is %q %v, want %q", in, p.name, ok, want)
		}
	}
	if _, ok := viewPageNamed("editor"); ok {
		t.Error("the editor is not a viewer's page")
	}
}

// The Mixer in a viewer keeps its own layout: a narrow viewer doesn't
// change how the arrows work on a wide Mixer page.
func TestViewerMixerKeepsItsOwnLayout(t *testing.T) {
	a := viewApp(t)
	a.ps.wide = true
	c := viewerFor(t, a, "mixer", 30, 12)
	nextFrame(t, a, c)
	if !a.ps.wide {
		t.Error("drawing a narrow Mixer viewer changed the main Mixer's layout")
	}
}

// When susynth-glicol stops, its socket goes; a viewer can't join a susynth-glicol
// that isn't there.
func TestViewerSocketGoesWithSusynth(t *testing.T) {
	a := viewApp(t)
	a.views.stop()
	if _, err := dialView(viewDir(), 0, ""); err == nil {
		t.Error("joined a susynth-glicol that has stopped")
	}
}

// The terminal a viewer opens in: the setting's, else the one susynth-glicol runs
// in, else one installed; and the command each is given.
func TestTermFor(t *testing.T) {
	cmd := []string{"/usr/bin/susynth", "view", "roll", "-socket", "/run/u/susynth/7.sock"}
	all := func(string) bool { return true }
	none := func(string) bool { return false }
	only := func(names ...string) func(string) bool {
		return func(n string) bool {
			for _, x := range names {
				if x == n {
					return true
				}
			}
			return false
		}
	}
	env := func(kv ...string) func(string) string {
		return func(k string) string {
			for i := 0; i+1 < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1]
				}
			}
			return ""
		}
	}
	for _, c := range []struct {
		name, custom, goos string
		env                func(string) string
		have               func(string) bool
		want               string // the command, joined; "" for none found
	}{
		{"in kitty", "", "linux", env("KITTY_WINDOW_ID", "1", "DISPLAY", ":0"), all,
			"kitty --title T /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
		{"in WezTerm", "", "linux", env("TERM_PROGRAM", "WezTerm"), all,
			"wezterm start -- /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
		{"in GNOME Terminal", "", "linux", env("GNOME_TERMINAL_SCREEN", "x", "DISPLAY", ":0"), all,
			"gnome-terminal --window -- /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
		{"in Konsole", "", "linux", env("KONSOLE_VERSION", "230000"), all,
			"konsole -e /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
		{"in Ptyxis", "", "linux", env("PTYXIS_VERSION", "49.3", "WAYLAND_DISPLAY", "wayland-0"), all,
			"ptyxis --new-window --title=T -x /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
		{"Wayland: the desktop's own terminal first", "", "linux", env("WAYLAND_DISPLAY", "wayland-0"), only("xdg-terminal-exec", "foot"),
			"xdg-terminal-exec /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
		{"Wayland with GNOME Console only", "", "linux", env("WAYLAND_DISPLAY", "wayland-0"), only("kgx"),
			"kgx -T T -- /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
		{"in Ptyxis as a Flatpak", "", "linux", env("PTYXIS_VERSION", "49.3", "WAYLAND_DISPLAY", "wayland-0"), only("flatpak", "flatpak:app.devsuite.Ptyxis"),
			"flatpak run app.devsuite.Ptyxis --new-window --title=T -x /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
		{"Flatpak Ptyxis on a desktop", "", "linux", env("DISPLAY", ":0"), only("flatpak", "flatpak:app.devsuite.Ptyxis", "xterm"),
			"flatpak run app.devsuite.Ptyxis --new-window --title=T -x /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
		{"Wayland with no XWayland: not xterm", "", "linux", env("WAYLAND_DISPLAY", "wayland-0"), only("xterm"), ""},
		{"kitty's variable but no kitty: the first installed", "", "linux", env("KITTY_WINDOW_ID", "1", "WAYLAND_DISPLAY", "w"), only("foot", "xterm"),
			"foot --title T /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
		{"an unknown terminal on a desktop", "", "linux", env("DISPLAY", ":0"), only("xterm"),
			"xterm -T T -e /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
		{"no desktop (over ssh)", "", "linux", env("TERM", "xterm-256color"), all, ""},
		{"nothing installed", "", "linux", env("DISPLAY", ":0"), none, ""},
		{"Terminal on a Mac", "", "darwin", env("TERM_PROGRAM", "Apple_Terminal"), none,
			`osascript -e tell application "Terminal" to do script "/usr/bin/susynth view roll -socket /run/u/susynth/7.sock" -e tell application "Terminal" to activate`},
		{"iTerm", "", "darwin", env("TERM_PROGRAM", "iTerm.app"), none,
			`osascript -e tell application "iTerm" to create window with default profile command "/usr/bin/susynth view roll -socket /run/u/susynth/7.sock"`},
		{"the setting, with {cmd}", "myterm --new -e {cmd}", "linux", env(), none,
			"myterm --new -e /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
		{"the setting, with nothing to fill in", "myterm -e", "linux", env(), none,
			"myterm -e /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
		{"the setting, as one shell line", "tmux new-window {cmdline}", "linux", env(), none,
			"tmux new-window /usr/bin/susynth view roll -socket /run/u/susynth/7.sock"},
	} {
		got, ok := termFor(c.custom, cmd, "T", c.goos, c.env, c.have)
		if g := strings.Join(got.argv, " "); g != c.want || ok != (c.want != "") {
			t.Errorf("%s:\n got %q (%v)\nwant %q", c.name, g, ok, c.want)
		}
	}
	if l := shellLine([]string{"/my dir/susynth", "view", "it's"}); l != `'/my dir/susynth' view 'it'\''s'` {
		t.Errorf("shellLine: %s", l)
	}
}

// Alt+v and a number open a window: the terminal is run with a viewer joined
// to this susynth-glicol by its socket.
func TestOpenViewRunsTheTerminal(t *testing.T) {
	a := viewApp(t)
	dir := t.TempDir()
	got := dir + "/argv"
	script := dir + "/term.sh"
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > "+got+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.cfg.ViewTerm = script + " -e {cmd}"
	a.openView(viewPages[2]) // the Mixer
	var out []byte
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if b, err := os.ReadFile(got); err == nil && len(b) > 0 {
			out = b
			break
		}
	}
	args := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(args) != 6 || args[0] != "-e" || args[2] != "view" || args[3] != "mixer" || args[4] != "-socket" || args[5] != a.views.path {
		t.Errorf("the terminal was given %q", args)
	}
	// that terminal never opened a window: after a while, the person is told
	a.checkViewWatch(time.Now())
	if strings.Contains(a.status, "no window came") {
		t.Error("it is too soon to say no window came")
	}
	a.checkViewWatch(time.Now().Add(viewJoinWait + time.Second))
	if !strings.Contains(a.status, "no window came from terminal: run susynth-glicol view mixer") || !a.statusErr {
		t.Errorf("a window that never joined should be told of: %q", a.status)
	}
	// one that joins is not
	a.watchView(viewPages[2], "kitty", "susynth-glicol view mixer")
	a.views.joins.Add(1)
	a.status = ""
	a.checkViewWatch(time.Now().Add(viewJoinWait + time.Second))
	if a.status != "" || a.viewWatch != nil {
		t.Errorf("a window that joined is not news: %q", a.status)
	}
}

// Where the terminal can split, a page opens in a pane beside susynth-glicol:
// the same viewer command a window runs. With no window to open at all
// (over ssh), that is what Alt+v's choice does without asking.
func TestOpenViewBeside(t *testing.T) {
	a := viewApp(t)
	var ran [][]string
	oldHow, oldOpen := besideHow, openBeside
	t.Cleanup(func() { besideHow, openBeside = oldHow, oldOpen })
	besideHow = func() string { return "tmux" }
	openBeside = func(argv []string, dir string) (string, error) {
		ran = append(ran, argv)
		return "tmux", nil
	}
	a.openViewBeside(viewPages[2]) // the Mixer
	if len(ran) != 1 || len(ran[0]) != 5 || ran[0][1] != "view" || ran[0][2] != "mixer" || ran[0][3] != "-socket" || ran[0][4] != a.views.path {
		t.Fatalf("the pane was given %q", ran)
	}

	// No desktop and no terminal named: openView falls to a pane.
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	for _, k := range []string{"KITTY_WINDOW_ID", "TERM_PROGRAM", "ALACRITTY_WINDOW_ID", "KONSOLE_VERSION", "GNOME_TERMINAL_SCREEN"} {
		t.Setenv(k, "")
	}
	t.Setenv("TERM", "xterm-256color")
	a.cfg.ViewTerm = ""
	if runtime.GOOS != "darwin" {
		a.openView(viewPages[2])
		if len(ran) != 2 {
			t.Fatalf("with no window to open, the page opens in a pane: %q", ran)
		}
	}

	// The terminal refusing is said, and nothing else is run.
	openBeside = func([]string, string) (string, error) { return "", errors.New("no space for new pane") }
	a.openViewBeside(viewPages[2])
	if last := a.log[len(a.log)-1]; last.Kind != "err" || !strings.Contains(last.Text, "no space") {
		t.Fatalf("the failure is said: %+v", last)
	}
}

// A viewer is told susynth-glicol's theme with each frame, so its window's
// lines and title change with the main window's when the theme does.
func TestViewerFollowsTheTheme(t *testing.T) {
	a := viewApp(t)
	c := viewerFor(t, a, "mixer", 70, 20)
	if m := nextFrame(t, a, c); m.Theme != a.th.Name {
		t.Fatalf("frame theme %q, susynth-glicol's %q", m.Theme, a.th.Name)
	}
	a.th = nextTheme(a.th)
	if m := nextFrame(t, a, c); m.Theme != a.th.Name {
		t.Errorf("after a change: frame theme %q, susynth-glicol's %q", m.Theme, a.th.Name)
	}
}

// Alt+v then a page's number opens it in a new window, with Alt still
// held or not; Esc or any other key opens nothing.
func TestAltVThenANumberOpensThatPage(t *testing.T) {
	a := viewApp(t)
	dir := t.TempDir()
	script := dir + "/term.sh"
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >> "+dir+"/ran\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.cfg.ViewTerm = script + " -e {cmd}"
	ran := func(want int) string {
		t.Helper()
		var b []byte
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			b, _ = os.ReadFile(dir + "/ran")
			if strings.Count(string(b), "-e\n") >= want {
				break
			}
		}
		if n := strings.Count(string(b), "-e\n"); n != want {
			t.Fatalf("%d windows opened, want %d:\n%s", n, want, b)
		}
		return string(b)
	}
	press(a, altKey('v'))
	if a.awaiting != "view" || !strings.Contains(a.log[len(a.log)-1].Text, "3 Mixer") {
		t.Fatalf("Alt+v waits for a number, saying which: %q, %q", a.awaiting, a.log[len(a.log)-1].Text)
	}
	press(a, rk('3'))
	if out := ran(1); !strings.Contains(out, "view\nmixer\n") || a.awaiting != "" {
		t.Fatalf("Alt+v 3 opens the Mixer:\n%s", out)
	}
	press(a, altKey('v'), altKey('4')) // Alt held through both
	if out := ran(2); !strings.Contains(out, "view\nlog\n") {
		t.Fatalf("Alt+v Alt+4 opens the log:\n%s", out)
	}
	for _, k := range []key{{kind: kEsc}, rk('9'), rk('x')} {
		press(a, altKey('v'), k)
		if a.awaiting != "" {
			t.Errorf("%v leaves Alt+v waiting", k)
		}
	}
	time.Sleep(200 * time.Millisecond)
	ran(2) // nothing more opened
}

// Alt+v then 0 opens the code in a window of its own: the set as the
// editor has it, scrolled on its own, the main window as it was.
func TestAltVThen0OpensACodeWindow(t *testing.T) {
	a := viewApp(t)
	dir := t.TempDir()
	script := dir + "/term.sh"
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >> "+dir+"/ran\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.cfg.ViewTerm = script + " -e {cmd}"
	press(a, altKey('v'), rk('0'))
	var out []byte
	for i := 0; i < 100 && !strings.Contains(string(out), "view\ncode\n"); i++ {
		time.Sleep(20 * time.Millisecond)
		out, _ = os.ReadFile(dir + "/ran")
	}
	if !strings.Contains(string(out), "view\ncode\n") || a.cfg.CodeOnly {
		t.Fatalf("Alt+v 0 ran:\n%s\ncode only %v", out, a.cfg.CodeOnly)
	}
	// its own place in the code, moved by its keys
	a.ed = newEditor(strings.Repeat("// a line\n", 40) + "o: sin 440")
	v := &viewer{page: codePage, w: 60, h: 10}
	m := a.drawView(v, 60, 10)
	if !strings.Contains(m.Info, "line 1 of 41") {
		t.Errorf("info %q", m.Info)
	}
	a.viewKeyPressed(v, key{kind: kEnd})
	m = a.drawView(v, 60, 10)
	text := ""
	for _, c := range m.Cells {
		text += string(c.R)
	}
	if !strings.Contains(m.Info, "line 41 of 41") || !strings.Contains(text, "o: sin 440") || a.ed.row != 0 {
		t.Errorf("End: info %q, main row %d\n%s", m.Info, a.ed.row, text)
	}
}

// A viewer that says it takes rows is sent its first frame whole, and
// after it only the rows that have changed; put on the frame it has, they
// make the page as it is now.
func TestViewerIsSentOnlyTheRowsThatChange(t *testing.T) {
	a := viewApp(t)
	c, err := dialView(viewDir(), 0, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.c.Close() })
	c.send(viewMsg{Kind: "hello", Page: "tracks", Parts: true})
	c.send(viewMsg{Kind: "size", W: 70, H: 20})
	first := nextFrame(t, a, c)
	if len(first.Cells) != 70*20 {
		t.Fatalf("the first frame should come whole: %d cells", len(first.Cells))
	}
	c.send(viewMsg{Kind: "key", Key: toViewKey(key{kind: kDown})}) // ↓ chooses the second track
	got := make(chan viewMsg, 1)
	go func() {
		for {
			m, err := c.recv()
			if err != nil {
				close(got)
				return
			}
			if m.Kind == "rows" || m.Kind == "frame" {
				got <- m
				return
			}
		}
	}()
	var m viewMsg
	for deadline := time.Now().Add(5 * time.Second); m.Kind == "" && time.Now().Before(deadline); {
		a.pollViews()
		select {
		case m = <-got:
		case <-time.After(20 * time.Millisecond):
		}
	}
	if m.Kind != "rows" || len(m.Rows) == 0 || len(m.Rows) > 4 || len(m.Cells) != len(m.Rows)*70 {
		t.Fatalf("moving down a row should send the rows it changes, not the page: %q, rows %v, %d cells", m.Kind, m.Rows, len(m.Cells))
	}
	now := m.onto(&first)
	if now == nil {
		t.Fatal("the rows should fit the frame before them")
	}
	want := a.drawView(&viewer{page: viewPages[0]}, 70, 20)
	if !slices.Equal(now.Cells, want.Cells) {
		t.Errorf("the frame with its rows changed should be the page as it is:\n%s\nwant\n%s", viewText(*now), viewText(want))
	}
}

// Rows are of one frame only: not of one of another size, and not of none.
func TestRowsFitOnlyTheirFrame(t *testing.T) {
	cells := func(w, h int, r rune) []vCell {
		c := make([]vCell, w*h)
		for i := range c {
			c[i].R = r
		}
		return c
	}
	a := viewMsg{Kind: "frame", W: 4, H: 3, Cells: cells(4, 3, 'a')}
	b := viewMsg{Kind: "frame", W: 4, H: 3, Cells: cells(4, 3, 'a')}
	b.Cells[5].R = 'b'
	part, ok := b.rowsFrom(&a)
	if !ok || !slices.Equal(part.Rows, []int{1}) || len(part.Cells) != 4 {
		t.Fatalf("one row differs: ok %v, rows %v, %d cells", ok, part.Rows, len(part.Cells))
	}
	if got := part.onto(&a); got == nil || !slices.Equal(got.Cells, b.Cells) {
		t.Error("the row put on the frame before should make the frame")
	}
	if _, ok := b.rowsFrom(nil); ok {
		t.Error("a first frame goes whole")
	}
	wide := viewMsg{Kind: "frame", W: 6, H: 2, Cells: cells(6, 2, 'a')}
	if _, ok := b.rowsFrom(&wide); ok {
		t.Error("a frame of another size goes whole")
	}
	if part.onto(&wide) != nil || part.onto(nil) != nil {
		t.Error("rows should not be put on a frame they are not of")
	}
	part.Rows = []int{7}
	if part.onto(&a) != nil {
		t.Error("a row past the frame's last should be refused")
	}
}

// With no desktop and no terminal that splits (over ssh, on a console), w
// on a plug-in cannot open a window: it gives the command to run.
func TestPlugWindowWithNoDesktop(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("a Mac always has Terminal")
	}
	for _, k := range []string{"DISPLAY", "WAYLAND_DISPLAY", "KITTY_WINDOW_ID", "TERM_PROGRAM", "ALACRITTY_WINDOW_ID", "KONSOLE_VERSION", "GNOME_TERMINAL_SCREEN", "PTYXIS_VERSION"} {
		t.Setenv(k, "")
	}
	t.Setenv("TERM", "xterm-256color")
	was := besideHow
	besideHow = func() string { return "" }
	t.Cleanup(func() { besideHow = was })
	a := viewApp(t)
	a.cfg.ViewTerm = ""
	a.openPlugView("Dexed")
	if !strings.Contains(a.status, "no terminal found: run susynth-glicol view plugin:Dexed") || a.viewWatch != nil {
		t.Errorf("it should give the command to run: %q", a.status)
	}
}
