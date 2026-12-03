package mint

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/CurtisD4q/pmin-kit/term"
)

// Background tasks.
//
// A task is work that carries on while the person does something else: a
// copy, a scan, a download. StartTask runs it on its own goroutine. While
// it runs, every screen's footer shows it with how far it has got; when
// it ends, the footer says so, and if the terminal is not the window in
// front the terminal is asked to notify the person. TasksPane lists the
// tasks, and Enter on a running one stops it.
//
// The work itself checks t.Context() and returns when it is done: a task
// is stopped by asking, never by force.

// TaskState is where a task is.
type TaskState int

const (
	TaskRunning TaskState = iota
	TaskDone
	TaskFailed
	TaskStopped // the person stopped it
)

func (s TaskState) String() string {
	return [...]string{"running", "done", "failed", "stopped"}[s]
}

// Task is one piece of background work.
type Task struct {
	title  string
	ctx    context.Context
	cancel context.CancelFunc

	mu          sync.Mutex
	done, total int
	note        string
	state       TaskState
	err         error
	started     time.Time
	ended       time.Time
	announced   bool
}

var tasks struct {
	sync.Mutex
	all []*Task
}

// tasksKept is how many finished tasks stay in the list.
const tasksKept = 20

// StartTask starts run in the background under title and returns at once.
// run reports how far it has got with t.Progress, and returns when
// t.Context() is done. Its error, if any, is shown when it ends.
func StartTask(title string, run func(t *Task) error) *Task {
	ctx, cancel := context.WithCancel(context.Background())
	t := &Task{title: CleanLine(title), ctx: ctx, cancel: cancel, started: time.Now()}
	tasks.Lock()
	tasks.all = append(tasks.all, t)
	// Drop the oldest finished ones past the number kept.
	finished := 0
	for _, x := range tasks.all {
		if !x.Running() {
			finished++
		}
	}
	for i := 0; i < len(tasks.all) && finished > tasksKept; {
		if !tasks.all[i].Running() {
			tasks.all = append(tasks.all[:i], tasks.all[i+1:]...)
			finished--
			continue
		}
		i++
	}
	tasks.Unlock()
	go func() {
		var err error
		func() {
			defer func() {
				if p := recover(); p != nil {
					err = fmt.Errorf("%v", p)
				}
			}()
			err = run(t)
		}()
		t.mu.Lock()
		t.ended, t.err = time.Now(), err
		switch {
		case ctx.Err() != nil:
			t.state = TaskStopped
		case err != nil:
			t.state = TaskFailed
		default:
			t.state = TaskDone
		}
		t.mu.Unlock()
		cancel()
	}()
	return t
}

// Title is the task's name.
func (t *Task) Title() string { return t.title }

// Context is done when the task has been asked to stop.
func (t *Task) Context() context.Context { return t.ctx }

// Progress says how far the task has got: done of total. A total of 0
// means how much there is to do is not known.
func (t *Task) Progress(done, total int) {
	t.mu.Lock()
	t.done, t.total = done, total
	t.mu.Unlock()
}

// Note says what the task is doing now, in a few words.
func (t *Task) Note(text string) {
	t.mu.Lock()
	t.note = CleanLine(text)
	t.mu.Unlock()
}

// Stop asks the task to stop.
func (t *Task) Stop() { t.cancel() }

// Running reports whether the task has not ended yet.
func (t *Task) Running() bool { return t.State() == TaskRunning }

// State is where the task is.
func (t *Task) State() TaskState {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state
}

// Err is what the task failed with, once it has ended.
func (t *Task) Err() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.err
}

// Percent is how far the task has got, 0 to 100, and whether that is
// known.
func (t *Task) Percent() (int, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.total <= 0 {
		return 0, false
	}
	return clampInt(t.done*100/t.total, 0, 100), true
}

// summary is the task in a few words: "40%", "copying a.iso", "done in 3 s".
func (t *Task) summary() string {
	pct, known := t.Percent()
	t.mu.Lock()
	defer t.mu.Unlock()
	switch t.state {
	case TaskRunning:
		var parts []string
		if known {
			parts = append(parts, fmt.Sprintf("%d%%", pct))
		}
		if t.note != "" {
			parts = append(parts, t.note)
		}
		if len(parts) == 0 {
			return "running"
		}
		return strings.Join(parts, " · ")
	case TaskFailed:
		return "failed: " + CleanLine(t.err.Error())
	case TaskStopped:
		return "stopped"
	}
	return "done in " + roughly(t.ended.Sub(t.started))
}

func roughly(d time.Duration) string {
	switch {
	case d < time.Second:
		return "under a second"
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	}
	return fmt.Sprintf("%d h %d min", int(d.Hours()), int(d.Minutes())%60)
}

// Tasks is every task, the oldest first: those running, and the last few
// that ended.
func Tasks() []*Task {
	tasks.Lock()
	defer tasks.Unlock()
	return append([]*Task(nil), tasks.all...)
}

// taskBadges is what the footer shows while tasks run: the one task with
// how far it has got, or how many there are.
func taskBadges() []Badge {
	var running []*Task
	for _, t := range Tasks() {
		if t.Running() {
			running = append(running, t)
		}
	}
	switch len(running) {
	case 0:
		return nil
	case 1:
		t := running[0]
		text := t.title
		if pct, ok := t.Percent(); ok {
			if hideKeys {
				// With the keys out of the footer there is room for a bar.
				text = Truncate(text, 20) + " " + BarText(8, float64(pct)/100) + fmt.Sprintf(" %d%%", pct)
				return []Badge{{Text: text, Kind: BadgeInfo}}
			}
			text += fmt.Sprintf(" %d%%", pct)
		} else {
			text += " …"
		}
		return []Badge{{Text: Truncate(text, 32), Kind: BadgeInfo}}
	}
	return []Badge{{Text: fmt.Sprintf("%d tasks running", len(running)), Kind: BadgeInfo}}
}

// notify asks the terminal to tell the person something while its window
// is not in front: the bell, which most terminals show as a mark on the
// window or tab, and a desktop notification where the terminal has them
// (OSC 9). A test replaces it.
var notify = func(text string) {
	text = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, text)
	term.Out("\a\x1b]9;" + text + "\a")
}

// taskTick, from the screens' idle moment, says in the footer which tasks
// have ended since it last looked, and notifies when the window is not in
// front.
func taskTick() {
	for _, t := range Tasks() {
		t.mu.Lock()
		ended := t.state != TaskRunning && !t.announced
		if ended {
			t.announced = true
		}
		state := t.state
		t.mu.Unlock()
		if !ended {
			continue
		}
		msg := t.title + ": " + t.summary()
		switch state {
		case TaskFailed:
			ToastError(msg)
		case TaskStopped:
			ToastWarn(msg)
		default:
			Toast(msg)
		}
		if !term.Focused() && term.ScreenActive() {
			notify(msg)
		}
	}
}

// TasksPane is a pane listing the tasks, newest first, each with how far
// it has got or how it ended. Enter on a running task stops it. Show it
// on a screen or float it (Ctx.Float).
func TasksPane() *Pane {
	p := &Pane{Title: "Tasks"}
	p.Info = func() string {
		n := 0
		for _, t := range Tasks() {
			if t.Running() {
				n++
			}
		}
		if n == 0 {
			return "none running"
		}
		return fmt.Sprintf("%d running", n)
	}
	p.Refresh = func(p *Pane) {
		all := Tasks()
		if len(all) == 0 {
			p.Sections = []Section{{Rows: []Row{Note("Nothing has been started.")}}}
			return
		}
		var rows []Row
		for i := len(all) - 1; i >= 0; i-- {
			t := all[i]
			hint := ""
			if t.Running() {
				hint = "stop"
			}
			rows = append(rows, Action(ActionOpts{
				ID: fmt.Sprintf("task-%p", t), Label: t.title, Hint: hint,
				Get: func() string {
					if pct, ok := t.Percent(); ok && t.Running() {
						return BarText(6, float64(pct)/100) + " " + t.summary()
					}
					return t.summary()
				},
				Alert: t.State() == TaskFailed,
				Does: func() string {
					if t.Running() {
						return "stops " + t.title
					}
					return t.title + " has ended"
				},
				OnActivate: func(c *Ctx) {
					if !t.Running() {
						return
					}
					if c.Confirm("Stop "+t.title+"?", "It stops where it has got to. What it has already done stays done.") {
						t.Stop()
					}
				},
			}))
		}
		p.Sections = []Section{{Rows: rows}}
	}
	return p
}
