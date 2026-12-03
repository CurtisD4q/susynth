package mint

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/CurtisD4q/pmin-base/util"
)

// Picking up where the person left off.
//
// With App.Remember the program starts on the page that was on show when
// it was last closed and, with KeepPages, marks the pages that were open
// as open again. A page is made afresh when it is first shown: what is
// remembered is which pages, not what was in them. Unsaved work is the
// business of Recovery.
//
// How the person has resized each page's panes is remembered with them.
//
// It is kept in a small file of the person's own, under the config
// directory, holding the pages' names and those sizes and nothing else.

// session is what is remembered between runs.
type session struct {
	Pages   []string `json:"pages"`   // the open pages, by label
	Current string   `json:"current"` // the one on show
	// Splits is how the person has resized each page's panes: by page, the
	// rows each pane was grown (or, below zero, shrunk) by, under the
	// pane's number.
	Splits map[string]map[string]int `json:"splits,omitempty"`
}

// The most a session file may say about splits: more is not believed.
const (
	splitPagesMax = 64
	splitPanesMax = 32
	splitRowsMax  = 500
)

// sessionPath is where this program's session is kept. A variable so tests
// can point it elsewhere.
var sessionPath = func() string {
	name := strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r < ' ' {
			return '-'
		}
		return r
	}, filepath.Base(os.Args[0]))
	return filepath.Join(util.ConfigDir(), "session", name+".json")
}

// loadSession reads what was remembered: the page to start on and the
// other pages to mark as open, as home items (1 is the first). A file that
// is missing, damaged or names pages the program no longer has gives less,
// never an error.
func (a *App) loadSession() (start int, open map[int]bool) {
	a.splits = nil
	f, err := os.Open(sessionPath())
	if err != nil {
		return 0, nil
	}
	defer f.Close()
	var s session
	if json.NewDecoder(io.LimitReader(f, 64<<10)).Decode(&s) != nil {
		return 0, nil
	}
	find := func(label string) int {
		if label == "" {
			return 0
		}
		for i, it := range a.all {
			if it.Label == label && it.Open != nil {
				return i + 1
			}
		}
		return 0
	}
	start = find(s.Current)
	a.splits = map[string]map[int]int{}
	for label, panes := range s.Splits {
		if find(label) == 0 || len(a.splits) >= splitPagesMax {
			continue
		}
		kept := map[int]int{}
		for k, rows := range panes {
			n, err := strconv.Atoi(k)
			if err != nil || n < 0 || n >= splitPanesMax || rows == 0 || rows > splitRowsMax || rows < -splitRowsMax {
				continue
			}
			kept[n] = rows
		}
		if len(kept) > 0 {
			a.splits[label] = kept
		}
	}
	if !a.KeepPages {
		return start, nil
	}
	open = map[int]bool{}
	for _, p := range s.Pages {
		if i := find(p); i > 0 && i != start {
			open[i] = true
		}
	}
	return start, open
}

// saveSession writes down the open pages and the one on show (0 for
// none). It fails quietly: remembering is a convenience.
func (a *App) saveSession(current int) {
	if !a.Remember {
		return
	}
	var s session
	for i := 1; i <= len(a.all); i++ {
		if i == current || len(a.parked[i]) > 0 || a.reopen[i] {
			s.Pages = append(s.Pages, a.all[i-1].Label)
		}
	}
	if current >= 1 && current <= len(a.all) {
		s.Current = a.all[current-1].Label
	}
	// Each open page's pane sizes as they are now; a page not opened in
	// this run keeps what was remembered for it.
	for item, scr := range a.roots {
		if item < 1 || item > len(a.all) {
			continue
		}
		label := a.all[item-1].Label
		delete(a.splits, label)
		kept := map[int]int{}
		for pane, rows := range scr.bias {
			if rows != 0 && pane >= 0 && pane < splitPanesMax {
				kept[pane] = rows
			}
		}
		if len(kept) > 0 {
			if a.splits == nil {
				a.splits = map[string]map[int]int{}
			}
			a.splits[label] = kept
		}
	}
	for label, panes := range a.splits {
		if s.Splits == nil {
			s.Splits = map[string]map[string]int{}
		}
		out := map[string]int{}
		for pane, rows := range panes {
			out[strconv.Itoa(pane)] = rows
		}
		s.Splits[label] = out
	}
	b, err := json.Marshal(s)
	if err != nil {
		return
	}
	path := sessionPath()
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, append(b, '\n'), 0o600) != nil {
		return
	}
	if os.Rename(tmp, path) != nil {
		os.Remove(tmp)
	}
}
