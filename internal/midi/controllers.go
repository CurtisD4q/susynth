package midi

import (
	"bufio"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/susynth/susynth-glicol/internal/paths"
)

// Controller is a MIDI controller whose controls are known by name: what
// each control (cc) or note sends as it leaves the factory, or as a file
// in the library says it is set up.
type Controller struct {
	Name     string
	Ports    []string // parts of a port's name that mean this controller, lowered
	Controls []Control
	From     string // where it was read: "" for the table built in, else the file
}

// Control is a control or note of a controller, and its name.
type Control struct {
	CC      bool
	Number  int
	Channel int // 0: any
	Name    string
}

//go:embed controllers.txt
var builtinControllers string

// ControllersDir is where files that name a controller's controls are
// looked for: a file there names a controller as it is set up, in place of
// the table built in.
func ControllersDir() string { return filepath.Join(paths.DataDir(), "library", "controllers") }

// ParseControllers reads controllers as controllers.txt has them. A line
// that cannot be read is an error, with its line.
func ParseControllers(r io.Reader, from string) ([]Controller, error) {
	var out []Controller
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if i := strings.Index(line, " #"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		bad := func(why string) error { return fmt.Errorf("%s line %d: %s", from, n, why) }
		word, rest, _ := strings.Cut(line, " ")
		rest = strings.TrimSpace(rest)
		if word == "controller" {
			if rest == "" {
				return nil, bad("a controller is named: controller NAME")
			}
			out = append(out, Controller{Name: rest, From: from})
			continue
		}
		if len(out) == 0 {
			return nil, bad("a controller is named first: controller NAME")
		}
		c := &out[len(out)-1]
		switch word {
		case "port":
			if rest == "" {
				return nil, bad("a port is part of the name its port has: port NAME")
			}
			c.Ports = append(c.Ports, strings.ToLower(rest))
		case "cc", "note":
			ctl, err := controlLine(word == "cc", rest)
			if err != nil {
				return nil, bad(err.Error())
			}
			c.Controls = append(c.Controls, ctl...)
		default:
			return nil, bad("a line is controller NAME, port NAME, cc N NAME or note N NAME")
		}
	}
	return out, sc.Err()
}

// controlLine reads what follows cc or note: a number or a run of them
// (16-23), a channel if the line is for one, and the name, which ends in a
// run as long (knob 1-8) when the numbers are a run.
func controlLine(cc bool, rest string) ([]Control, error) {
	f := strings.Fields(rest)
	if len(f) < 2 {
		return nil, fmt.Errorf("a control is a number and a name: cc 16 knob 1")
	}
	from, to, err := run(f[0])
	if err != nil || from < 0 || to > 127 {
		return nil, fmt.Errorf("%s is not a number from 0 to 127, or a run of them (16-23)", f[0])
	}
	f = f[1:]
	ch := 0
	if len(f) >= 3 && f[0] == "channel" {
		if ch, err = strconv.Atoi(f[1]); err != nil || ch < 1 || ch > 16 {
			return nil, fmt.Errorf("channel %s is not 1 to 16", f[1])
		}
		f = f[2:]
	}
	name := strings.Join(f, " ")
	if from == to {
		return []Control{{cc, from, ch, name}}, nil
	}
	// a run of numbers: the name ends in a run as long, or in a run's
	// first name only (pad B1-B8)
	last := f[len(f)-1]
	head := strings.Join(f[:len(f)-1], " ")
	a, b, _ := strings.Cut(last, "-")
	prefix := strings.TrimRightFunc(a, func(r rune) bool { return r >= '0' && r <= '9' })
	lo, e1 := strconv.Atoi(a[len(prefix):])
	hi, e2 := strconv.Atoi(strings.TrimPrefix(b, prefix))
	if e1 != nil || e2 != nil || hi-lo != to-from {
		return nil, fmt.Errorf("numbers %d-%d are named by a run as long: knob 1-%d", from, to, to-from+1)
	}
	var out []Control
	for i := 0; i <= to-from; i++ {
		n := prefix + strconv.Itoa(lo+i)
		if head != "" {
			n = head + " " + n
		}
		out = append(out, Control{cc, from + i, ch, n})
	}
	return out, nil
}

func run(s string) (from, to int, err error) {
	a, b, is := strings.Cut(s, "-")
	if from, err = strconv.Atoi(a); err != nil {
		return
	}
	to = from
	if is {
		to, err = strconv.Atoi(b)
		if err == nil && to < from {
			err = fmt.Errorf("a run goes up")
		}
	}
	return
}

var (
	ctlMu     sync.Mutex
	ctlLoaded []Controller
	ctlDir    string
	ctlProbs  []error
)

// Controllers are the controllers known: those the library's files name,
// then the table built in. They are read once, and again when the
// library's folder changes (Reload).
func Controllers() ([]Controller, []error) {
	ctlMu.Lock()
	defer ctlMu.Unlock()
	if dir := ControllersDir(); ctlLoaded == nil || dir != ctlDir {
		ctlDir = dir
		ctlLoaded, ctlProbs = loadControllers(dir)
	}
	return ctlLoaded, ctlProbs
}

// Reload has Controllers read the library's files again.
func Reload() {
	ctlMu.Lock()
	ctlLoaded = nil
	ctlMu.Unlock()
}

func loadControllers(dir string) (out []Controller, probs []error) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.txt"))
	sort.Strings(files)
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			probs = append(probs, err)
			continue
		}
		cs, err := ParseControllers(io.LimitReader(fh, 1<<20), f)
		fh.Close()
		if err != nil {
			probs = append(probs, err)
			continue
		}
		out = append(out, cs...)
	}
	cs, err := ParseControllers(strings.NewReader(builtinControllers), "controllers.txt")
	if err != nil {
		panic(err) // the table built in is read by a test
	}
	return append(out, cs...), probs
}

// ControllerOf is the controller a port is: the one with the longest part
// of the port's name, a library file's before the table's. ok is false
// for a port no controller knows.
func ControllerOf(port string) (c Controller, ok bool) {
	if port == DevicePort {
		return deviceController, true
	}
	p := strings.ToLower(port)
	cs, _ := Controllers()
	best, bestLib := -1, false
	for _, k := range cs {
		for _, part := range k.Ports {
			lib := k.From != "controllers.txt"
			if strings.Contains(p, part) && (len(part) > best || len(part) == best && lib && !bestLib) {
				c, best, bestLib, ok = k, len(part), lib, true
			}
		}
	}
	return c, ok
}

// deviceController is the MIDI device built in, as a controller.
var deviceController = func() Controller {
	c := Controller{Name: "MIDI device"}
	for i := range DevicePads {
		c.Controls = append(c.Controls, Control{false, DevicePadNote + i, 0, "pad " + strconv.Itoa(i+1)})
	}
	for i := range DeviceFaders {
		c.Controls = append(c.Controls, Control{true, DeviceFaderCC + i, 0, "fader " + strconv.Itoa(i+1)})
	}
	return c
}()

// Named is the name of a control (cc) or note on channel ch (0: any)
// of the controller, "" for one it does not name.
func (c Controller) Named(cc bool, number, ch int) string {
	for _, k := range c.Controls {
		if k.CC == cc && k.Number == number && (k.Channel == 0 || ch == 0 || k.Channel == ch) {
			return k.Name
		}
	}
	return ""
}
