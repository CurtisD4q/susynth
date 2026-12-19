package mint

import (
	"encoding/json"
	"fmt"
	"github.com/CurtisD4q/min-kit/term"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/CurtisD4q/min-kit/theme"
)

// Version of the library.
const Version = "0.1.0"

// isInteractive reports whether Run may take over the terminal. Tests
// replace it to exercise the interactive loop without a TTY.
var isInteractive = term.IsTerminal

// Interactive reports whether the program runs in a terminal a person can
// type into, as App.Run needs.
func Interactive() bool { return isInteractive() }

// exitProcess ends the process. Tests replace it so a missing terminal or
// a bad flag can be checked without stopping the test binary.
var exitProcess = os.Exit

// HomeItem is one entry on the home list: an icon, a bold label, and a dim
// description. Open returns the screen to show (nil stays on the list).
type HomeItem struct {
	Icon  string
	Label string
	Desc  string
	Open  func() *Screen
}

// App is the whole program: a home list and a stack of screens.
type App struct {
	Title       string // default "◈ App"
	Crumb       string // breadcrumb on inner screens; default Title
	Note        string // optional amber line under the home title
	Items       []HomeItem
	ScreenHints string // footer override for every screen

	// SectionSpacing puts that many blank lines between named sections on
	// every screen (a screen's own setting wins).
	SectionSpacing int

	// Status returns the badges shown on the left of the footer on the home
	// list and on every screen without its own Status. It is called about
	// ten times a second; keep it cheap.
	Status func() []Badge

	// Context, optional, is a short line about what the app is working on,
	// shown after the trail at the top of every screen without a Context
	// of its own ("next run 14:30 · 1 problem"). Keep it cheap.
	Context func() string

	// Version is the app's own version, reported by --version and
	// --mint-info.
	Version string

	// Require lists external programs this interface expects on PATH. Any
	// that are missing are named at the top of the home list.
	Require []string

	// Keys is the app's default key profile: "default", "emacs" or "vim".
	// The MIN_KEYS environment variable overrides it.
	Keys string

	// Group, optional, is the heading a launcher lists the app under
	// ("Act on targets", "Observe over time"). --mint-info reports it.
	Group string

	// Look is the app's default look (see Looks): "rounded", "square",
	// "double", "heavy", "dashed", "minimal" or "ascii". A look saved on the
	// Theme screen, or --look NAME, wins over it.
	Look string

	// Recovery, optional, keeps copies of the unsaved work screens hold
	// (Screen.Work) and offers them back after a crash. Nil is off; leave
	// it nil for sensitive work.
	Recovery *Recovery

	// NoFlags turns off Mint's own command-line flags (--help, --man,
	// --version, --mint-info, --screen), for apps that parse their
	// arguments themselves.
	NoFlags bool

	// NoThemeItem leaves out the Theme item Mint adds at the end of the
	// home list (see ThemeScreen).
	NoThemeItem bool

	// QuickStart is a few lines shown in a box the first time the program
	// is run, such as what to press first. Keep each line short. ? on any
	// screen lists every key.
	QuickStart []string

	// Start, when set, opens that item (1 is the first) as the program
	// starts, instead of the launch menu.
	Start int

	// NoHome leaves out the launch menu: the program opens on Start (or its
	// first item), its pages are reached from the page pop-up, and back on
	// a page does not leave it.
	NoHome bool

	// KeepPages keeps a page open when the person moves to another one
	// from the page pop-up (or Ctx.Page), the way tabs do: its screens,
	// selection, scroll and unsaved input are as they were on coming
	// back, and nothing is asked on the way out. Pages that are open are
	// marked in the pop-up and beside their icons, and , and . step
	// through them. Back on a page's first screen closes the page (when
	// there is a launch menu); quitting asks about every open page.
	// Without KeepPages a page is closed, and asked about, on leaving it.
	KeepPages bool

	// NoRail leaves the page icons off the left of every screen, which
	// gives the screen those columns. m (and Ctx.OpenPages) still opens
	// the pages, as a pop-up in the middle of the screen.
	NoRail bool

	// Banded draws every screen in the banded frame: no line of title at
	// the top, each pane's heading a band (its name on a key colour, then
	// its info, in bold) with no rule under it, a line between panes side
	// by side, the chosen row marked and not shaded, and at the bottom a
	// band with the page's name, Context and the status badges over a row
	// for messages. See band.go.
	Banded bool

	// Margins keeps a blank column between every screen and each side of
	// the terminal. Without it the screens run from the terminal's first
	// column to its last.
	Margins bool

	// NoFooter leaves the footer off every screen: no rule, no badges, no
	// messages and no keys, and the page runs to the last row. For a small
	// window that shows one thing. Toasts and the filter being typed are
	// not shown either, so it suits screens that draw themselves.
	NoFooter bool

	// MinWidth and MinHeight are the smallest terminal a screen is drawn
	// in; smaller, it says the terminal is too small. 0 is 48 by 12. A
	// program whose pages have layouts for little room can ask for less
	// (not under 16 by 4).
	MinWidth, MinHeight int

	all []HomeItem // Items plus the Theme item, set by Run
	// HideKeys leaves the key hints out of every footer and out of the
	// bottom edge of every pop-up. Everything else a footer shows stays:
	// the status badges, messages, the progress of background work and
	// the filter being typed. The keys are all in the list ? opens, on
	// every screen, the launch menu and the viewers included.
	HideKeys bool

	// Compact used to give the screens a tighter frame. Every screen has
	// that frame now (the title on the top row, its rule, a blank row; a
	// blank row, the footer's rule, the footer), so it does nothing.
	//
	// Deprecated: the compact frame is every screen's.
	Compact bool

	// Chips offers footer badges as chips: the Theme page gains the choice
	// between dots and chips, and the choice in the theme file is used.
	// Without it the program's badges are always dots.
	Chips bool

	// Remember starts the program on the page that was on show when it
	// was last closed and, with KeepPages, marks the pages that were open
	// then as open again (each is made afresh when first shown). --screen
	// and Start come first. See session.go.
	Remember bool

	parked map[int][]*Screen      // KeepPages: the open pages not on show, by item (1 is the first)
	reopen map[int]bool           // Remember: pages open last time and not yet shown in this run
	splits map[string]map[int]int // Remember: how each page's panes were resized, by page
	roots  map[int]*Screen        // Remember: each page's own screen, by item, to read its sizes from
}

const homeBlock = 3

// prepare gives scr what it shows from the app: the breadcrumb, the page
// rail (the launch menu's pages, page sel picked out), the trail (the
// screens under it) and the app's context, hints and status.
func (a *App) prepare(scr *Screen, under []*Screen, sel int, crumb string) {
	if scr.Breadcrumb == "" {
		scr.Breadcrumb = crumb
	}
	scr.rail = scr.rail[:0]
	for i, it := range a.all {
		scr.rail = append(scr.rail, railItem{icon: it.Icon, label: it.Label, open: len(a.parked[i+1]) > 0 || a.reopen[i+1]})
	}
	scr.railCur = sel - 1
	scr.noRail = a.NoRail
	scr.keepPages = a.KeepPages
	hideKeys = a.HideKeys
	a.frameOptions()
	chipsOffered = a.Chips
	scr.trail = scr.trail[:0]
	for _, u := range under {
		scr.trail = append(scr.trail, u.Title)
	}
	scr.appContext = a.Context
	if scr.Hints == "" && a.ScreenHints != "" {
		scr.Hints = a.ScreenHints
	}
	if scr.SectionSpacing == 0 {
		scr.SectionSpacing = a.SectionSpacing
	}
	scr.appStatus = a.Status
}

// FrameText draws home item item (1 is the first) as Run would show it,
// at h rows by w columns, with colour sequences, without a terminal: for
// screenshots and tests.
func (a *App) FrameText(item, h, w int) string {
	if a.all == nil {
		a.all = a.items()
	}
	if item < 1 || item > len(a.all) || a.all[item-1].Open == nil {
		return ""
	}
	it := a.all[item-1]
	scr := it.Open()
	if scr == nil {
		return ""
	}
	if it.Label != "" {
		scr.Title = it.Label
	}
	if it.Icon != "" {
		scr.Icon = it.Icon
	}
	crumb := a.Crumb
	if crumb == "" {
		crumb = a.Title
	}
	a.prepare(scr, nil, item, crumb)
	return scr.FrameText(h, w)
}

func runHome(items []HomeItem, startSel int, title, breadcrumb, note, hints string, statusFn func() []Badge) (int, bool) {
	sel := startSel
	if sel < 1 {
		sel = 1
	}
	if sel > len(items) {
		sel = max(1, len(items))
	}
	scroll := 0
	var sb *scrollInfo
	hit := map[int]int{}
	lastClickIdx, lastClickTime := 0, time.Time{}
	footSig := ""
	pageItems := 1
	var ptrSeen pointerWatch

	draw := func(h, w int) {
		cv := begin(h, w)
		if w < 40 || h < 12 {
			cv.frame(h, w)
			cv.put(2, 3, C.Amber+"Terminal too small"+term.Reset)
			cv.put(3, 3, C.Muted+fmt.Sprintf("need 40x12, have %dx%d", w, h)+term.Reset)
			cv.paint()
			return
		}
		cv.frame(h, w)
		cv.chromeTitle(w, title, breadcrumb)
		cv.titleRule(w)
		var noteLines []string
		if note != "" {
			nl := wrap2(note, max(8, w-6))
			noteLines = append(noteLines, nl[0])
			if nl[1] != "" {
				noteLines = append(noteLines, nl[1])
			}
		}
		// Row 3 is the rule. A note goes under it, with a blank row
		// between the note and the list.
		contentTop := 4
		if len(noteLines) > 0 && noteLines[0] != "" {
			cv.put(4, 3, C.Amber+noteLines[0]+term.Reset)
			contentTop = 6
			if len(noteLines) > 1 {
				cv.put(5, 3, C.Amber+noteLines[1]+term.Reset)
				contentTop = 7
			}
		}
		contentBottom := h - 3 // the footer's rule is on h-2
		avail := contentBottom - contentTop + 1
		vis := max(1, floorf(float64(avail)/homeBlock))
		pageItems = vis
		n := len(items)
		if sel < 1 {
			sel = 1
		}
		if n > 0 && sel > n {
			sel = n
		}
		if sel < scroll+1 {
			scroll = sel - 1
		}
		if sel > scroll+vis {
			scroll = sel - vis
		}
		if scroll < 0 {
			scroll = 0
		}
		maxscroll := max(0, n-vis)
		if scroll > maxscroll {
			scroll = maxscroll
		}
		textw := max(8, w-8)
		hit = map[int]int{}
		if n == 0 {
			cv.put(contentTop, 3, C.Dim+"No entries"+term.Reset)
		}
		for idx := scroll + 1; idx <= min(scroll+vis, n); idx++ {
			cat := items[idx-1]
			y := contentTop + (idx-scroll-1)*homeBlock
			if y > contentBottom {
				continue
			}
			label := cat.Label
			if cat.Icon != "" {
				label = cat.Icon + " " + label
			}
			label = Truncate(label, textw)
			// An item is three rows: any of them shows it hovered or pressed.
			pressed, hovered := false, false
			for dy := 0; dy < homeBlock; dy++ {
				pressed = pressed || pressedAt(cv, y+dy)
				hovered = hovered || hoverAt(cv, y+dy)
			}
			switch {
			case pressed:
				cv.paintPressed(y, w, label)
			case idx == sel:
				cv.selBar(y, w)
				cv.put(y, 3, C.SelBg+C.Accent+C.Bold+cursorMark()+C.Bright+label+term.Reset)
			case hovered:
				cv.put(y, 3, C.Muted+hoverMark+term.Reset+C.Bright+label+term.Reset)
			default:
				cv.put(y, 3, C.Text+"  "+label+term.Reset)
			}
			lines := wrap2(cat.Desc, textw)
			if lines[0] != "" && y+1 <= contentBottom {
				cv.put(y+1, 5, C.Text+lines[0]+term.Reset)
			}
			if lines[1] != "" && y+2 <= contentBottom {
				cv.put(y+2, 5, C.Text+lines[1]+term.Reset)
			}
			for dy := 0; dy < homeBlock; dy++ {
				if y+dy <= contentBottom {
					hit[y+dy] = idx
				}
			}
		}
		sb = nil
		if n > vis {
			sbx := w - 1
			barrows := min(vis*homeBlock, avail)
			thumb := min(barrows, max(1, floorf(float64(barrows*vis)/float64(n)+0.5)))
			maxtop := barrows - thumb
			tpos := 0
			if maxscroll > 0 {
				tpos = floorf(float64(scroll)/float64(maxscroll)*float64(maxtop) + 0.5)
			}
			sb = &scrollInfo{col: sbx, top: contentTop, rows: barrows, maxoff: maxscroll, vis: vis}
			cv.scrollbar(sbx, contentTop, barrows, thumb, tpos)
		}
		badges := callStatus(statusFn)
		cv.footer(h, w, hints, badges)
		footSig = footerSig(badges)
		cv.paint()
	}

	h, w := term.TermSize()
	draw(h, w)
	sc := 0
	for {
		k := readNav(false)
		if k == nil && runStartHook() {
			return -1, true
		}
		dirty := false
		switch {
		case k == nil:
			sc++
			if term.ConsumeResize() || sc >= 2 {
				sc = 0
				if nh, nw := term.TermSize(); nh != h || nw != w {
					h, w = nh, nw
					dirty = true
				}
			}
			if footerSig(callStatus(statusFn)) != footSig {
				dirty = true
			}
			if ptrSeen.changed() {
				dirty = true
			}
		case k.Mouse != nil && (k.Mouse.WheelUp || k.Mouse.WheelDown):
			if k.Mouse.WheelUp && sel > 1 {
				sel--
				dirty = true
			}
			if k.Mouse.WheelDown && sel < len(items) {
				sel++
				dirty = true
			}
		case k.Mouse != nil && k.Mouse.Click:
			m := k.Mouse
			if sb != nil && m.Col == sb.col && m.Row >= sb.top && m.Row <= sb.top+sb.rows-1 {
				frac := float64(m.Row-sb.top) / float64(max(1, sb.rows-1))
				scroll = clampInt(int(math.Floor(frac*float64(sb.maxoff)+0.5)), 0, sb.maxoff)
				if sel < scroll+1 {
					sel = scroll + 1
				}
				if sel > scroll+sb.vis {
					sel = scroll + sb.vis
				}
				dirty = true
			} else if idx, ok := hit[m.Row]; ok {
				now := time.Now()
				if idx == sel && lastClickIdx == idx && now.Sub(lastClickTime) <= 450*time.Millisecond {
					return sel, true
				}
				sel = idx
				dirty = true
				lastClickIdx, lastClickTime = idx, now
			}
		case k.Name == "up":
			if sel > 1 {
				sel--
				dirty = true
			}
		case k.Name == "down":
			if sel < len(items) {
				sel++
				dirty = true
			}
		case k.Name == "home" || k.Name == "end" || k.Name == "pgup" || k.Name == "pgdn":
			switch k.Name {
			case "home":
				sel = 1
			case "end":
				sel = len(items)
			case "pgup":
				sel = max(1, sel-pageItems)
			case "pgdn":
				sel = min(len(items), sel+pageItems)
			}
			dirty = true
		case k.Name == " " || k.Name == "\r" || k.Name == "\n":
			if sel >= 1 && sel <= len(items) {
				return sel, true
			}
		case k.Name == "?":
			showKeyBox("Keys", append(hintLines("This menu", hints), keyLine{}, keyLine{does: "The mouse"},
				keyLine{"click", "choose a row; twice to open it"}, keyLine{"wheel", "scroll"}), keyBoxKeys)
			dirty = true
		case k.Name == "q" || k.Name == "\x03":
			return 0, false
		}
		if dirty {
			draw(h, w)
		}
	}
}

// homeItems is the home list Run shows: the app's items and the Theme
// item.
func (a *App) homeItems() []HomeItem {
	if a.all != nil {
		return a.all
	}
	return a.items()
}

// Run takes over the terminal until the user quits. A panic anywhere in the
// app restores the terminal, prints the error and exits with status 1.
//
// Unless NoFlags is set, the first command-line argument may be one of
// Mint's flags: --help (-h), --man, --version (-v), --mint-info, or
// --screen NAME, which opens that home item straight away. --theme NAME
// may come before any of them and uses that theme for this run only. --help prints
// usage. --man opens the Manual screen, which is the full manual viewer.
func (a *App) Run() {
	// The screens run to the terminal's edges: the blank column each
	// keeps at its sides is outside the terminal (see term.Bleed).
	old := term.Bleed
	if term.Bleed = 1; a.Margins {
		term.Bleed = 0
	}
	defer func() { term.Bleed = old }()
	title := a.Title
	if title == "" {
		title = "◈ App"
	}
	crumb := a.Crumb
	if crumb == "" {
		crumb = a.Title
	}
	if crumb == "" {
		crumb = "App"
	}
	note := a.homeNote()
	a.all = a.items()
	hideKeys = a.HideKeys
	a.frameOptions()
	chipsOffered = a.Chips

	if a.Keys != "" {
		SetKeyProfile(a.Keys)
	}
	profileFromEnv()
	startLook(a.Look)

	start := 0 // 1-based home item to open first
	if !a.NoFlags && len(os.Args) > 1 {
		done, item := a.handleFlags(title, crumb, note)
		if done {
			return
		}
		start = item
	}

	if !isInteractive() {
		fmt.Fprintf(os.Stderr, "%s needs an interactive terminal. Run it from a terminal, or see %s --help.\n",
			crumb, os.Args[0])
		exitProcess(2)
	}

	term.ScreenEnter()
	failed := func() (msg string) {
		defer func() {
			if p := recover(); p != nil && p != term.ErrHangup {
				msg = fmt.Sprintf("%v\n%s", p, debug.Stack())
			}
		}()
		startRecovery(a.Recovery)
		defer stopRecovery()
		a.showQuickStart()
		var stack []*Screen
		sel := 1
		saved := -1 // the page last written to the session
		a.parked = nil
		// everything is every open screen: the parked pages', then the
		// page's on show.
		everything := func() []*Screen {
			var all []*Screen
			for i := 1; i <= len(a.all); i++ {
				all = append(all, a.parked[i]...)
			}
			return append(all, stack...)
		}
		open := func(choice int) {
			sel = choice
			delete(a.reopen, choice)
			if kept := a.parked[choice]; len(kept) > 0 {
				// The page is open: bring it back as it was.
				delete(a.parked, choice)
				stack = append(stack[:0], kept...)
				return
			}
			if item := a.all[choice-1]; item.Open != nil {
				var scr *Screen
				if p := withLoading("Loading "+item.Label+"…", func() { scr = item.Open() }); p != nil {
					panic(p)
				}
				if scr != nil {
					// A page is called what the launch menu and the rail
					// call it, whatever the screen it opens calls itself.
					if item.Label != "" {
						scr.Title = item.Label
					}
					if item.Icon != "" {
						scr.Icon = item.Icon
					}
					if a.Remember {
						// The pane sizes the person left this page with.
						if was := a.splits[item.Label]; len(was) > 0 && scr.bias == nil {
							scr.bias = map[int]int{}
							for pane, rows := range was {
								scr.bias[pane] = rows
							}
						}
						if a.roots == nil {
							a.roots = map[int]*Screen{}
						}
						a.roots[choice] = scr
					}
					stack = append(stack, scr)
				}
			}
		}
		if start == 0 {
			start = a.Start
		}
		a.reopen, a.splits, a.roots = nil, nil, nil
		if a.Remember {
			was, others := a.loadSession()
			a.reopen = others
			if start == 0 {
				start = was
			} else {
				delete(a.reopen, start)
			}
		}
		if start == 0 && a.NoHome {
			start = 1
		}
		if start > 0 {
			open(start)
		}
		for {
			if len(stack) == 0 && a.NoHome {
				open(sel)
				if len(stack) == 0 {
					return ""
				}
			}
			if len(stack) == 0 {
				setStack(nil)
				a.saveSession(0)
				saved = 0
				choice, ok := runHome(a.all, sel, title, "Home", note, HomeHints, a.Status)
				if !ok {
					return ""
				}
				if choice < 0 {
					stack = append(stack, takePending()...)
					continue
				}
				open(choice)
				continue
			}
			scr := stack[len(stack)-1]
			a.prepare(scr, stack[:len(stack)-1], sel, crumb)
			setStack(everything())
			if sel != saved {
				// Written when the page changes, not only on leaving, so
				// a terminal that is closed loses nothing.
				a.saveSession(sel)
				saved = sel
			}
			res := scr.run()
			switch res.op {
			case "recover":
				stack = append(stack, takePending()...)
			case "quit":
				// The App's own work is asked about too, after the screens'.
				all := append([]*Screen{appWork}, everything()...)
				ok, keep := canLeave(scr, all)
				if !ok {
					continue
				}
				closeWork(all, keep)
				a.saveSession(sel) // with the pane sizes as they are now
				return ""
			case "back":
				if a.NoHome && len(stack) == 1 {
					continue // the first page has nothing under it
				}
				ok, keep := canLeave(scr, stack[len(stack)-1:])
				if !ok {
					continue
				}
				closeWork(stack[len(stack)-1:], keep)
				if scr.onLeave != nil {
					scr.onLeave()
				}
				stack = stack[:len(stack)-1]
			case "push":
				if res.screen != nil {
					stack = append(stack, res.screen)
				}
			case "page":
				if a.KeepPages {
					// Leave the page open and go to the other one.
					target := res.page + 1
					if target < 1 || target > len(a.all) || target == sel {
						continue
					}
					if a.parked == nil {
						a.parked = map[int][]*Screen{}
					}
					from := sel
					a.parked[from] = append([]*Screen(nil), stack...)
					stack = stack[:0]
					open(target)
					if len(stack) == 0 {
						// The item opened nothing (it only ran something):
						// stay where we were.
						open(from)
					}
					continue
				}
				ok, keep := canLeave(scr, stack)
				if !ok {
					continue
				}
				closeWork(stack, keep)
				for i := len(stack) - 1; i >= 0; i-- {
					if stack[i].onLeave != nil {
						stack[i].onLeave()
					}
				}
				stack = stack[:0]
				if res.page >= 0 && res.page < len(a.all) {
					open(res.page + 1)
				}
			}
		}
	}()
	term.ScreenLeave()
	if failed != "" {
		fmt.Fprint(os.Stderr, "error: "+strings.TrimRight(failed, "\n")+"\n")
		exitProcess(1)
	}
}

// canLeave asks each of the screens about to close whether it may, the one
// nearest the front first, and stops at the first that says no. front is
// the screen on show: a question is drawn over it. With recovery on, a
// screen with Work is asked instead whether to keep its unsaved work for
// later; keep says which said yes.
func canLeave(front *Screen, closing []*Screen) (ok bool, keep map[*Screen]bool) {
	prev := activeScreen
	activeScreen = front
	defer func() { activeScreen = prev }()
	keep = map[*Screen]bool{}
	for i := len(closing) - 1; i >= 0; i-- {
		if asked, stay, k := leaveWork(closing[i]); asked {
			if !stay {
				return false, nil
			}
			keep[closing[i]] = k
			continue
		}
		if closing[i] == appWork {
			continue
		}
		ask := closing[i].CanLeave
		if ask == nil {
			continue
		}
		ok := false
		// A Ctx of its own, whose requests to move are never read. A panic
		// leaves ok false: better to stay than to lose work.
		protect(func() { ok = ask(&Ctx{nav: &navReq{}}) })
		if !ok {
			return false, nil
		}
	}
	return true, keep
}

// missingTools lists the Require entries that are not on PATH.
func (a *App) missingTools() []string {
	var missing []string
	for _, bin := range a.Require {
		if _, err := exec.LookPath(bin); err != nil {
			missing = append(missing, bin)
		}
	}
	return missing
}

// homeNote is the app's Note, preceded by a warning about missing tools.
func (a *App) homeNote() string {
	var warn string
	switch m := a.missingTools(); len(m) {
	case 0:
	case 1:
		warn = m[0] + " is not installed or not on PATH; actions that use it will fail."
	default:
		warn = "Not installed or not on PATH: " + strings.Join(m, ", ") + "."
	}
	switch {
	case warn == "":
		return a.Note
	case a.Note == "":
		return warn
	}
	return warn + " " + a.Note
}

// findItem returns the 1-based home item whose label matches name
// (ignoring case and surrounding space), or 0.
func (a *App) findItem(name string) int {
	name = strings.TrimSpace(name)
	for i, it := range a.homeItems() {
		if strings.EqualFold(strings.TrimSpace(it.Label), name) {
			return i + 1
		}
	}
	return 0
}

// handleFlags looks at the first argument only. It returns done=true when
// a flag printed something and the app should exit, or the home item that
// --screen asked for.
func (a *App) handleFlags(title, crumb, note string) (done bool, item int) {
	return a.handleArgs(os.Args[1:], title, crumb, note)
}

// handleArgs is handleFlags for args (the arguments after the program
// name). --theme NAME and --look NAME may come first, before one of the
// other flags.
func (a *App) handleArgs(args []string, title, crumb, note string) (done bool, item int) {
	prog := filepath.Base(os.Args[0])
	// --theme and --look may come first, in either order.
	for {
		if name, rest, ok := themeFlag(args); ok {
			if !applyTheme(name) {
				if name == "" {
					fmt.Fprintf(os.Stderr, "%s: --theme needs a name. Themes: %s\n", prog, strings.Join(theme.Names, ", "))
				} else {
					fmt.Fprintf(os.Stderr, "%s: no theme named %q. Themes: %s\n", prog, name, strings.Join(theme.Names, ", "))
				}
				exitProcess(2)
			}
			args = rest
			continue
		}
		if name, rest, ok := lookFlag(args); ok {
			if !applyLook(name) {
				if name == "" {
					fmt.Fprintf(os.Stderr, "%s: --look needs a name. Looks: %s\n", prog, strings.Join(LookNames(), ", "))
				} else {
					fmt.Fprintf(os.Stderr, "%s: no look named %q. Looks: %s\n", prog, name, strings.Join(LookNames(), ", "))
				}
				exitProcess(2)
			}
			args = rest
			continue
		}
		break
	}
	if len(args) == 0 {
		return false, 0
	}
	switch arg := args[0]; {
	case arg == "-v" || arg == "--version":
		if a.Version != "" {
			fmt.Printf("%s %s (mint-kit %s)\n", crumb, a.Version, Version)
		} else {
			fmt.Printf("%s (mint-kit %s)\n", crumb, Version)
		}
		return true, 0
	case arg == "-h" || arg == "--help":
		fmt.Println(title)
		if note != "" {
			fmt.Println(note)
		}
		fmt.Println()
		fmt.Println("Usage:")
		fmt.Printf("  %-28s open the interface\n", prog)
		fmt.Printf("  %-28s open one screen directly\n", prog+" --screen NAME")
		fmt.Printf("  %-28s and start on that row there\n", "    … --select TEXT")
		fmt.Printf("  %-28s or print it as plain text and stop\n", "    … --text")
		fmt.Printf("  %-28s use a theme for this run (%s)\n", prog+" --theme NAME", strings.Join(theme.Names, ", "))
		fmt.Printf("  %-28s use a look for this run (%s)\n", prog+" --look NAME", strings.Join(LookNames(), ", "))
		fmt.Printf("  %-28s print the version\n", prog+" --version")
		fmt.Printf("  %-28s print a description as JSON, for launchers\n", prog+" --mint-info")
		fmt.Printf("  %-28s show this help\n", prog+" --help")
		fmt.Printf("  %-28s open the manual\n", prog+" --man")
		if len(a.homeItems()) > 0 {
			fmt.Println()
			fmt.Println("Screens:")
			for _, it := range a.homeItems() {
				fmt.Printf("  %-26s %s\n", it.Label, it.Desc)
			}
		}
		fmt.Println()
		fmt.Println("Keys: set MIN_KEYS to default, emacs or vim (now: " + keyProfile + ").")
		fmt.Println("See `min-g --help` for a guide.")
		return true, 0
	case arg == "--man":
		if i := a.findItem("Manual"); i > 0 {
			return false, i
		}
		fmt.Fprintf(os.Stderr, "%s: no Manual screen. Screens:", prog)
		for _, it := range a.homeItems() {
			fmt.Fprintf(os.Stderr, " %q", it.Label)
		}
		fmt.Fprintln(os.Stderr)
		exitProcess(2)
	case arg == "--mint-info":
		type itemInfo struct {
			Icon  string `json:"icon,omitempty"`
			Label string `json:"label"`
			Desc  string `json:"desc,omitempty"`
		}
		items := make([]itemInfo, len(a.homeItems()))
		for i, it := range a.homeItems() {
			items[i] = itemInfo{Icon: it.Icon, Label: it.Label, Desc: it.Desc}
		}
		info := struct {
			Title   string     `json:"title"`
			Crumb   string     `json:"crumb"`
			Version string     `json:"version,omitempty"`
			Mint    string     `json:"mint"`
			Note    string     `json:"note,omitempty"`
			Group   string     `json:"group,omitempty"`
			Require []string   `json:"require,omitempty"`
			Missing []string   `json:"missing,omitempty"`
			Items   []itemInfo `json:"items"`
		}{title, crumb, a.Version, Version, note, a.Group, a.Require, a.missingTools(), items}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(info)
		return true, 0
	case arg == "--screen" || strings.HasPrefix(arg, "--screen="):
		name := strings.TrimPrefix(strings.TrimPrefix(arg, "--screen"), "=")
		if name == "" && len(args) > 1 {
			name = args[1]
		}
		// --select TEXT may follow: what to have selected there.
		for i := 1; i < len(args); i++ {
			if args[i] == "--select" && i+1 < len(args) {
				startSelection = args[i+1]
			} else if v, ok := strings.CutPrefix(args[i], "--select="); ok {
				startSelection = v
			}
		}
		if i := a.findItem(name); i > 0 {
			// --text: print the screen as plain text and stop.
			for _, x := range args[1:] {
				if x == "--text" {
					a.printText(i)
					return true, 0
				}
			}
			return false, i
		}
		fmt.Fprintf(os.Stderr, "%s: no screen named %q. Screens:", prog, name)
		for _, it := range a.homeItems() {
			fmt.Fprintf(os.Stderr, " %q", it.Label)
		}
		fmt.Fprintln(os.Stderr)
		exitProcess(2)
	}
	return false, 0
}

// frameOptions takes the App's choices about the frame every screen draws.
func (a *App) frameOptions() {
	noFooter = a.NoFooter
	banded = a.Banded
	minTermW, minTermH = 48, 12
	if a.MinWidth > 0 {
		minTermW = max(16, a.MinWidth)
	}
	if a.MinHeight > 0 {
		minTermH = max(4, a.MinHeight)
	}
}
