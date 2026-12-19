package ui

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	mint "github.com/CurtisD4q/min-kit"
	"github.com/susynth/susynth-glicol/internal/config"
)

// View runs `susynth-glicol view PAGE`: page in a window of its own, from the
// susynth-glicol with process number to (0: the newest running). It waits for
// one to start, and joins it again when it comes back after stopping.
func View(page string, to int, socket string) error {
	p, ok := viewPageNamed(page)
	if !ok {
		return fmt.Errorf("there is no page %q to view: try %s", page, viewPageNames())
	}
	if !mint.Interactive() {
		return errors.New("susynth-glicol view needs an interactive terminal")
	}
	cfg, _ := config.Load()
	cl := &viewClient{theme: cfg.Theme, hz: max(cfg.FrameHz, 15), page: p, dir: viewDir(), to: to, socket: socket, status: "looking for susynth-glicol…"}
	(&App{th: themeByName(cl.theme)}).usePalette() // the main window's colours
	go cl.connect()
	fmt.Fprintf(os.Stdout, "\x1b]2;susynth-glicol · %s\x07", p.title) // the window's title
	icon := pageIcons[pagePlay]
	if p.name == "mixer" {
		icon = pageIcons[pageMixer]
	}
	if strings.HasPrefix(p.name, plugViewPrefix) {
		icon = pageIcons[pagePlugins]
	}
	app := &mint.App{
		Title: "◇ susynth-glicol", Crumb: "◇ susynth-glicol",
		NoFlags: true, NoHome: true, NoThemeItem: true, Start: 1,
		Items:    []mint.HomeItem{{Icon: icon, Label: p.title, Open: cl.screen}},
		Context:  cl.info, // after the trail: "◇ susynth-glicol › ▶ Tracks · 4 playing"
		HideKeys: true,    // as in susynth-glicol itself: the keys are on its Help page
		// A window shows one tool: it has no footer, so the tool runs to
		// the last row, and it may be small, where the tool's tiny layout
		// is what fits (sizes.go).
		NoFooter: true, MinWidth: 20, MinHeight: 6,
		NoRail: true, // one page: no icon down the left, the tool has every column
		Banded: true, // its heading is a band on the first row, as in susynth-glicol itself
	}
	app.Run()
	cl.close()
	return nil
}

// viewClient is the viewer's end: the newest frame, and the connection
// it came on.
type viewClient struct {
	hz     int // the Screen refresh setting
	page   viewPage
	dir    string
	to     int
	socket string // the socket of the susynth-glicol to join, when it says (Alt+v)

	mu     sync.Mutex
	conn   *viewConn
	frame  *viewMsg
	status string // shown in place of the page: "waiting for susynth-glicol…"
	sentW  int    // the size susynth-glicol was last told
	sentH  int
	done   bool
	theme  string // the theme the window's frame is drawn in
}

func (cl *viewClient) screen() *mint.Screen {
	s := &mint.Screen{
		Boxed:    true,
		Every:    time.Second / time.Duration(cl.hz), // as often as the main window draws
		TopTitle: cl.bandTitle(),
		TopInfo:  cl.info, // beside the name: "tracks  4 playing"
		Poll:     func(*mint.Screen) bool { return true },
		Grab:     cl.grab,
		Draw:     cl.draw,
	}
	s.Refresh = func(s *mint.Screen) {
		cl.mu.Lock()
		defer cl.mu.Unlock()
		if cl.frame != nil && cl.status == "" {
			cl.followTheme(cl.frame.Theme)
		}
	}
	return s
}

// followTheme takes susynth-glicol's theme when it changes, so the window's
// lines, title and key line match the page drawn inside them.
func (cl *viewClient) followTheme(name string) {
	if name == "" || name == cl.theme {
		return
	}
	cl.theme = name
	(&App{th: themeByName(name)}).usePalette()
}

// info is the line beside the page's name: what susynth-glicol says of it.
func (cl *viewClient) info() string {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if cl.frame == nil || cl.status != "" {
		return ""
	}
	return cl.frame.Info
}

// connect joins a susynth-glicol and reads its frames; when it goes, it waits
// and joins again.
func (cl *viewClient) connect() {
	for {
		cl.mu.Lock()
		done := cl.done
		cl.mu.Unlock()
		if done {
			return
		}
		conn, err := dialView(cl.dir, cl.to, cl.socket)
		if err != nil {
			cl.setStatus("waiting for susynth-glicol… (this window joins it when it starts)")
			time.Sleep(time.Second)
			continue
		}
		cl.mu.Lock()
		cl.conn, cl.sentW, cl.sentH = conn, 0, 0
		cl.mu.Unlock()
		if conn.send(viewMsg{Kind: "hello", Page: cl.page.name, Parts: true}) != nil {
			cl.lost()
			continue
		}
		cl.setStatus("")
		for {
			m, err := conn.recv()
			if err != nil {
				break
			}
			switch m.Kind {
			case "frame":
				cl.mu.Lock()
				cl.frame = &m
				cl.mu.Unlock()
			case "rows": // the frame before, with these rows changed
				cl.mu.Lock()
				if f := m.onto(cl.frame); f != nil {
					cl.frame = f
				}
				cl.mu.Unlock()
			case "bye":
				cl.setStatus(m.Text)
			}
		}
		cl.lost()
	}
}

func (cl *viewClient) lost() {
	cl.mu.Lock()
	if cl.conn != nil {
		cl.conn.c.Close()
		cl.conn = nil
	}
	cl.frame = nil
	cl.mu.Unlock()
	cl.setStatus("susynth-glicol has stopped: waiting for it to start again…")
	time.Sleep(time.Second)
}

func (cl *viewClient) setStatus(s string) {
	cl.mu.Lock()
	cl.status = s
	cl.mu.Unlock()
}

func (cl *viewClient) close() {
	cl.mu.Lock()
	cl.done = true
	if cl.conn != nil {
		cl.conn.c.Close()
	}
	cl.mu.Unlock()
}

// draw paints the newest frame, and tells susynth-glicol when the pane's size
// has changed.
func (cl *viewClient) draw(p *mint.Paint, _ bool) {
	w, h := p.Size()
	cl.mu.Lock()
	conn, fr, status := cl.conn, cl.frame, cl.status
	resize := conn != nil && (w != cl.sentW || h != cl.sentH)
	if resize {
		cl.sentW, cl.sentH = w, h
	}
	cl.mu.Unlock()
	if resize {
		conn.send(viewMsg{Kind: "size", W: w, H: h})
	}
	if status != "" || fr == nil {
		if status == "" {
			status = "joining susynth-glicol…"
		}
		p.Text(max(0, (w-len([]rune(status)))/2), h/2, status, mint.RoleMuted)
		return
	}
	for y := 0; y < min(h, fr.H); y++ {
		for x := 0; x < min(w, fr.W); x++ {
			c := fr.Cells[y*fr.W+x]
			p.SetInk(x, y, c.R, inkOf(c.style()))
		}
	}
}

// grab sends every key to susynth-glicol, but for q and ^C, which close this
// window.
func (cl *viewClient) grab(c *mint.Ctx, mk *mint.Key) bool {
	k, ok := keyFrom(mk)
	if !ok {
		return true
	}
	if (k.kind == kRune && k.r == 'q' && !k.alt) || (k.kind == kCtrl && (k.r == 'q' || k.r == 'c')) {
		c.Quit()
		return true
	}
	cl.mu.Lock()
	conn := cl.conn
	cl.mu.Unlock()
	if conn != nil {
		conn.send(viewMsg{Kind: "key", Key: toViewKey(k)}) // in order, so keys arrive as pressed
	}
	return true
}

// bandTitle is the window's name on its band: a tool's in small letters,
// as every pane's is; a plug-in's as its maker wrote it.
func (cl *viewClient) bandTitle() string {
	if strings.HasPrefix(cl.page.name, plugViewPrefix) {
		return cl.page.title
	}
	return strings.ToLower(cl.page.title)
}
