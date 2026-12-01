// Package journal keeps a short record of what was sent to each target
// (later, each plug-in) and a saved copy of its state now and then, so a
// target that has to be started again can be put back as it was: load the
// last saved state, then send again what came after it (the Command and
// Memento patterns). The same record will let parameter moves be written
// back as code, and undone.
//
// Nothing uses it yet.
package journal

import (
	"sync"
	"time"
)

// Command is one thing sent to a target.
type Command struct {
	// Seq numbers commands in the order they were added, across targets.
	Seq uint64
	// Beat is where in the music it happened; At is when, by the clock.
	Beat float64
	At   time.Time
	// Op is what was done ("note", "param", "preset") and Args its words.
	Op   string
	Args []string
}

// Snapshot is a target's state saved at one moment (the Memento).
type Snapshot struct {
	Seq   uint64 // the last command it already includes
	Beat  float64
	State []byte
}

type target struct {
	snap *Snapshot
	cmds []Command // after snap
}

// Journal is safe for use from several goroutines.
type Journal struct {
	mu sync.Mutex
	// Max is how many commands one target keeps after its last snapshot;
	// older ones are dropped and a replay starts from what is left. 0
	// means 10000.
	Max     int
	seq     uint64
	targets map[string]*target
	now     func() time.Time
}

// New returns an empty journal.
func New() *Journal { return &Journal{targets: map[string]*target{}, now: time.Now} }

func (j *Journal) get(name string) *target {
	t := j.targets[name]
	if t == nil {
		t = &target{}
		j.targets[name] = t
	}
	return t
}

// Add records a command sent to a target and returns it with its number.
func (j *Journal) Add(name string, beat float64, op string, args ...string) Command {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.seq++
	c := Command{Seq: j.seq, Beat: beat, At: j.now(), Op: op, Args: append([]string(nil), args...)}
	t := j.get(name)
	t.cmds = append(t.cmds, c)
	max := j.Max
	if max <= 0 {
		max = 10000
	}
	if over := len(t.cmds) - max; over > 0 {
		t.cmds = append(t.cmds[:0:0], t.cmds[over:]...)
	}
	return c
}

// Save keeps a target's state as of now. The commands it already includes
// are dropped.
func (j *Journal) Save(name string, beat float64, state []byte) Snapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	t := j.get(name)
	s := Snapshot{Seq: j.seq, Beat: beat, State: append([]byte(nil), state...)}
	t.snap = &s
	t.cmds = nil
	return s
}

// Replay is what puts a target back as it was: its last snapshot (nil if
// none was saved) and the commands since, oldest first.
func (j *Journal) Replay(name string) (*Snapshot, []Command) {
	j.mu.Lock()
	defer j.mu.Unlock()
	t := j.targets[name]
	if t == nil {
		return nil, nil
	}
	var snap *Snapshot
	if t.snap != nil {
		s := *t.snap
		s.State = append([]byte(nil), s.State...)
		snap = &s
	}
	return snap, append([]Command(nil), t.cmds...)
}

// Forget drops everything kept for a target.
func (j *Journal) Forget(name string) {
	j.mu.Lock()
	delete(j.targets, name)
	j.mu.Unlock()
}

// Targets lists the targets with anything kept.
func (j *Journal) Targets() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]string, 0, len(j.targets))
	for n := range j.targets {
		out = append(out, n)
	}
	return out
}
