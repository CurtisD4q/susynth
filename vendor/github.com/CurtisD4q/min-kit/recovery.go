package mint

import (
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"time"

	"github.com/CurtisD4q/min-base/recovery"
)

// Recovery, set on an App, keeps a copy of the unsaved work its screens
// hold (see Screen.Work), and offers it back the next time the program
// starts if the program crashed, was killed or lost its terminal.
//
// Nil means off: nothing is written. A program leaves it nil for work
// that is sensitive, such as work under an industry framework that sets
// NoRecovery.
type Recovery struct {
	// Store is where the copies go (see min-base/recovery).
	Store *recovery.Store
	// Restore brings back a copy, by its Kind: it returns the screen to
	// show the work on, with its unsaved changes in place and its Work
	// set. A kind with no entry is not offered. For the app-wide Work it
	// puts the work back where it was and returns no screen.
	Restore map[string]func(c recovery.Copy) (*Screen, error)
	// Work, optional, is work that belongs to the whole program rather
	// than to one screen, such as an editor every page shares. It is kept
	// like a screen's, but moving between screens neither asks about it
	// nor drops it: only quitting asks.
	Work *Work
	// Idle and Every, optional, say when a copy is kept: once the work has
	// not changed for Idle (2 seconds), and at least every Every (15
	// seconds) while it keeps changing.
	Idle, Every time.Duration
}

// Work is the unsaved work a screen holds. Snapshot is called on the
// screen's loop, so it may read the screen's state; it returns the work as
// a recovery.Copy (Kind, Work and, where they apply, Path, Title and
// Original), and whether any of it is unsaved. It must be quick.
type Work struct {
	Snapshot func() (c recovery.Copy, unsaved bool)
}

// appWork stands for the App's own Work among the screens' copies.
var appWork = &Screen{}

// How often Snapshot is called while a screen with Work is open.
var snapshotEvery = 250 * time.Millisecond

// kept is the recovery state of a running App. One App runs at a time.
var kept struct {
	sync.Mutex
	r      *Recovery
	stack  []*Screen
	tracks map[*Screen]*track
	last   time.Time
	busy   bool
	// pending are recovered screens waiting to be shown.
	pending []*Screen
	// start runs once, on the first screen's first idle moment.
	start func() bool
}

// track is one screen's copy.
type track struct {
	ss *recovery.Session
	// seen is the hash of the work last looked at, saved that of the work
	// last kept; changed is when seen last changed and first when the
	// changes not yet kept began.
	seen, saved    string
	changed, first time.Time
	warned         bool
	// lost is why the work as it is now has no copy: nil when it has one,
	// or when none was due yet.
	lost error
}

func (r *Recovery) idle() time.Duration {
	if r.Idle > 0 {
		return r.Idle
	}
	return 2 * time.Second
}

func (r *Recovery) every() time.Duration {
	if r.Every > 0 {
		return r.Every
	}
	return 15 * time.Second
}

// startRecovery is called by App.Run before its loop.
func startRecovery(r *Recovery) {
	kept.Lock()
	defer kept.Unlock()
	kept.r, kept.stack, kept.tracks, kept.pending, kept.start = r, nil, map[*Screen]*track{}, nil, nil
	if r == nil || r.Store == nil {
		kept.r = nil
		return
	}
	kept.start = offerRecovery
}

// stopRecovery is called when App.Run ends. A copy whose screen is still
// open is left, to be offered again.
func stopRecovery() {
	kept.Lock()
	defer kept.Unlock()
	for _, t := range kept.tracks {
		if t.ss != nil {
			t.ss.Close()
		}
	}
	kept.r, kept.stack, kept.tracks, kept.pending, kept.start = nil, nil, nil, nil, nil
}

// setStack tells the recovery which screens are open.
func setStack(stack []*Screen) {
	kept.Lock()
	kept.stack = stack
	kept.Unlock()
}

// runStartHook offers copies from an earlier run, once, from the first
// loop's first idle moment, so the question is drawn over what the program
// shows first. It returns true when screens were recovered: the loop
// returns so App.Run can show them.
func runStartHook() bool {
	kept.Lock()
	h := kept.start
	kept.start = nil
	kept.Unlock()
	if h == nil {
		return false
	}
	ok := false
	protect(func() { ok = h() })
	return ok
}

// takePending returns the recovered screens to show.
func takePending() []*Screen {
	kept.Lock()
	defer kept.Unlock()
	p := kept.pending
	kept.pending = nil
	return p
}

// recoveryTick keeps copies of open screens' work. ReadKey calls it, so it
// runs while any loop waits for a key, dialogs and viewers included.
func recoveryTick() {
	kept.Lock()
	if kept.r == nil || kept.busy || time.Since(kept.last) < snapshotEvery {
		kept.Unlock()
		return
	}
	kept.busy, kept.last = true, time.Now()
	r, stack := kept.r, kept.stack
	kept.Unlock()
	defer func() {
		kept.Lock()
		kept.busy = false
		kept.Unlock()
	}()
	if r.Work != nil && r.Work.Snapshot != nil {
		keepWork(r, appWork, r.Work, false)
	}
	for _, scr := range stack {
		if scr.Work == nil || scr.Work.Snapshot == nil {
			continue
		}
		keepWork(r, scr, scr.Work, false)
	}
}

// keepWork looks at a screen's work and keeps a copy when it is time to,
// or at once when now is set. It returns the work as last looked at.
func keepWork(r *Recovery, scr *Screen, w *Work, now bool) (c recovery.Copy, unsaved bool) {
	var ok bool
	protect(func() { c, unsaved = w.Snapshot(); ok = true })
	if !ok {
		return c, false
	}
	kept.Lock()
	t := kept.tracks[scr]
	if t == nil {
		t = &track{}
		kept.tracks[scr] = t
	}
	kept.Unlock()
	if !unsaved {
		if t.ss != nil && t.saved != "" {
			t.ss.Remove()
		}
		t.seen, t.saved, t.first, t.lost = "", "", time.Time{}, nil
		return c, false
	}
	at := time.Now()
	h := recovery.Hash(append([]byte(c.Kind+"\x00"+c.Path+"\x00"+c.Original+"\x00"), c.Work...))
	if h != t.seen {
		t.seen, t.changed = h, at
		if t.first.IsZero() {
			t.first = at
		}
	}
	if t.seen == t.saved {
		return c, true
	}
	if !now && at.Sub(t.changed) < r.idle() && at.Sub(t.first) < r.every() {
		return c, true
	}
	if t.ss == nil {
		ss, err := r.Store.Begin()
		if err != nil {
			t.lost = err
			warnOnce(t, "A recovery copy of your work could not be kept: "+err.Error())
			return c, true
		}
		t.ss = ss
	}
	err := t.ss.Save(c)
	t.lost = err
	switch {
	case errors.Is(err, recovery.ErrTooBig):
		warnOnce(t, "This work is too big to keep a recovery copy of. Save it to keep it.")
		t.saved = t.seen
	case err != nil:
		warnOnce(t, "A recovery copy of your work could not be kept: "+err.Error())
	default:
		t.saved, t.first = t.seen, time.Time{}
	}
	return c, true
}

func warnOnce(t *track, msg string) {
	if !t.warned {
		t.warned = true
		ToastWarn(msg)
	}
}

// leaveWork is asked, when recovery is on, before a screen with unsaved
// work closes, or with scr appWork before the program quits: keep a copy
// for later, throw the work away, or stay. Later is offered only when there
// is a copy: when none could be written (a full disk), that is said, and
// the work is not lost to an answer that says keep. It returns false to
// stay; keep says whether the copy stays.
func leaveWork(scr *Screen) (asked, ok, keep bool) {
	kept.Lock()
	r := kept.r
	kept.Unlock()
	if r == nil {
		return false, true, false
	}
	w := scr.Work
	if scr == appWork {
		w = r.Work
	}
	if w == nil || w.Snapshot == nil {
		return false, true, false
	}
	for {
		c, unsaved := keepWork(r, scr, w, true)
		if !unsaved {
			return true, true, false
		}
		name := c.Title
		if name == "" {
			name = scr.Title
		}
		if name == "" {
			name = "your work"
		}
		kept.Lock()
		var lost error
		if t := kept.tracks[scr]; t != nil {
			lost = t.lost
		}
		kept.Unlock()
		if file := (*fs.PathError)(nil); errors.As(lost, &file) {
			lost = file.Err // what is wrong, without the name of a file nobody knows
		}
		if lost == nil {
			switch Ask("Keep your unsaved work?",
				fmt.Sprintf("Your changes to %s are not saved. Keep them for later, and they are offered back the next time this program starts; discard them, and they are lost.", name),
				[]string{"Keep for later", "Discard", "Stay"}, 0) {
			case 0:
				return true, true, true
			case 1:
				return true, true, false
			default:
				return true, false, false
			}
		}
		switch Ask("Your work could not be kept",
			fmt.Sprintf("Your changes to %s are not saved, and no copy of them could be kept for later: %v. Stay, and save them; or make room, and try again. Discard them, and they are lost.", name, lost),
			[]string{"Stay", "Try again", "Discard"}, 0) {
		case 1: // and round again
		case 2:
			return true, true, false
		default:
			return true, false, false
		}
	}
}

// closeWork ends the copies of screens that have closed: kept for later,
// or removed.
func closeWork(closed []*Screen, keep map[*Screen]bool) {
	kept.Lock()
	defer kept.Unlock()
	for _, scr := range closed {
		t := kept.tracks[scr]
		if t == nil {
			continue
		}
		delete(kept.tracks, scr)
		if t.ss == nil {
			continue
		}
		if !keep[scr] {
			t.ss.Remove()
		}
		t.ss.Close()
	}
}

// offerRecovery asks about the copies an earlier run left, and recovers
// those the person chooses.
func offerRecovery() bool {
	kept.Lock()
	r := kept.r
	kept.Unlock()
	if r == nil {
		return false
	}
	all, notes := r.Store.List()
	for _, n := range notes {
		ToastWarn(n)
	}
	var found []recovery.Found
	for _, f := range all {
		if r.Restore[f.Kind] != nil {
			found = append(found, f)
		}
	}
	recovered := false
	for len(found) > 0 {
		pick := 0
		if len(found) > 1 {
			items := make([]Choice, len(found))
			for i, f := range found {
				items[i] = Choice{Label: describeCopy(f), Value: f.ID}
			}
			ch, ok := ChooseItem("Recover unsaved work", items, "Choose one to recover or discard. Esc leaves them all for later.")
			if !ok {
				break
			}
			for i, f := range found {
				if f.ID == ch.Value {
					pick = i
				}
			}
		}
		f := found[pick]
		switch Ask("Recover unsaved work?",
			"Changes to "+describeCopy(f)+" were not saved when the program last closed. Recover them to check them and save; they open as unsaved changes, and nothing is written until you save.",
			[]string{"Recover", "Not now", "Discard"}, 0) {
		case 0:
			if scr, ok := recoverOne(r, f); ok {
				if scr != nil {
					kept.Lock()
					kept.pending = append(kept.pending, scr)
					kept.Unlock()
				}
				recovered = true
			}
		case 2:
			if !Confirm("Discard these changes?", "The changes to "+describeCopy(f)+" are deleted, and cannot be brought back.") {
				continue
			}
			if err := r.Store.Discard(f.ID); err != nil && !errors.Is(err, recovery.ErrGone) {
				ToastError("Could not discard it: " + err.Error())
			}
		default: // Not now, or Esc: kept until it expires
			if len(found) == 1 {
				Toast("Kept for later; it is offered again next time.")
			}
		}
		found = append(found[:pick:pick], found[pick+1:]...)
	}
	return recovered
}

// recoverOne takes a copy and opens it, or puts the App's work back in
// place (no screen), or says why it could not.
func recoverOne(r *Recovery, f recovery.Found) (*Screen, bool) {
	ss, c, err := r.Store.Take(f.ID)
	if err != nil {
		Message("Could not recover it", err.Error())
		return nil, false
	}
	kept.Lock()
	busy := kept.tracks[appWork] != nil && kept.tracks[appWork].ss != nil
	kept.Unlock()
	var scr *Screen
	protect(func() { scr, err = r.Restore[c.Kind](c) })
	switch {
	case err != nil:
	case scr == nil && r.Work == nil:
		err = errors.New("nothing to show it on")
	case scr == nil && busy:
		err = errors.New("other work was recovered in its place already")
	}
	if err != nil {
		ss.Close() // the copy stays, to be tried again
		Message("Could not recover it", err.Error()+"\n\nThe copy is kept, and offered again next time.")
		return nil, false
	}
	kept.Lock()
	if scr == nil {
		// Put back in place: the App's own work from now on.
		if old := kept.tracks[appWork]; old != nil && old.ss != nil {
			old.ss.Close()
		}
		kept.tracks[appWork] = &track{ss: ss}
	} else {
		kept.tracks[scr] = &track{ss: ss}
	}
	kept.Unlock()
	return scr, true
}

func describeCopy(f recovery.Found) string {
	name := f.Title
	if name == "" {
		name = f.Path
	}
	if name == "" {
		name = f.Kind
	}
	when := f.Saved.Local()
	stamp := when.Format("15:04")
	if y, m, d := when.Date(); y != time.Now().Year() || m != time.Now().Month() || d != time.Now().Day() {
		stamp = when.Format("2 Jan 15:04")
	}
	return name + " (" + stamp + ")"
}
