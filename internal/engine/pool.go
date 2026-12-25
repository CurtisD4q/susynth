package engine

import (
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/CurtisD4q/susynth/internal/rt"
	"github.com/CurtisD4q/susynth/kit/fpu"
)

// The render shares its work out over the machine's processor cores: each
// voice's sound, and the effects at one depth of nesting, are made side by
// side, then added together in the order they always were, so a set
// renders bit for bit as it did on one core.
//
// The workers are threads of their own, with denormal numbers off, at
// real-time priority while the render that gives them work is (so they
// cannot hold it up), at ordinary priority otherwise (an offline render
// must not take the machine). One pool serves every engine.

// maxWorkers is the most threads that help the render: past a few, the
// work of a block is too small to share further.
const maxWorkers = 7

// cores is how many processor cores the program has, as it starts: the
// editor asks for more of Go's slots than that later (internal/ui), and
// they are not for the render.
var cores = runtime.GOMAXPROCS(0)

// liveCores is the fewest processor cores on which a live render shares
// its work. Playing live, Glicol, the plug-ins' helpers, the screen and the
// sound server need cores too; with fewer than this the helpers only wait
// their turn for one (measured on two cores: four milliseconds of work
// shared two ways took three, and a helper woke up to milliseconds late),
// and the render does better alone. An offline render always shares.
const liveCores = 4

// Share says whether a render shares its work over the cores: ShareAuto
// (offline always, live with liveCores or more), or always, or never.
type Share int

const (
	ShareAuto Share = iota
	ShareAlways
	ShareNever
)

type pool struct {
	once    sync.Once
	workers int
	wake    chan *job
}

var workPool pool

// job is a block's share-out: items 0 to n-1, each done by whichever
// thread takes it first.
type job struct {
	n        int64
	next     atomic.Int64
	do       func(i int)
	realtime bool
	shared   bool // false: the caller does it all, on its own thread
	helpers  sync.WaitGroup
}

func (p *pool) start() {
	p.once.Do(func() {
		p.workers = min(cores-1, maxWorkers)
		p.wake = make(chan *job, maxWorkers)
		for range p.workers {
			go p.work()
		}
	})
}

func (p *pool) work() {
	runtime.LockOSThread()
	defer fpu.NoDenormals()()
	drop, isRT := func() {}, false
	for j := range p.wake {
		if j.realtime != isRT {
			drop()
			drop, isRT = func() {}, false
			if j.realtime {
				if d, err := rt.Realtime(rt.Render); err == nil {
					drop, isRT = d, true
				}
			}
		}
		j.take()
		j.helpers.Done()
	}
}

// take does items until there are none left.
func (j *job) take() {
	for {
		i := j.next.Add(1) - 1
		if i >= j.n {
			return
		}
		j.do(int(i))
	}
}

// share does do(0) to do(n-1), on as many threads as help, the caller's
// among them, and returns when all are done. first, if not nil, is done
// by the caller before it joins in: work that waits (for plug-ins, say)
// while the others make sound.
func (p *pool) share(j *job, n int, realtime bool, first func(), do func(i int)) {
	p.start()
	if !j.shared {
		if first != nil {
			first()
		}
		for i := range n {
			do(i)
		}
		return
	}
	j.n, j.do, j.realtime = int64(n), do, realtime
	j.next.Store(0)
	helpers := 0
	if n > 1 || (n == 1 && first != nil) {
		helpers = min(p.workers, n)
	}
	j.helpers.Add(helpers)
	for range helpers {
		p.wake <- j
	}
	if first != nil {
		first()
	}
	j.take()
	j.helpers.Wait()
	j.do = nil
}
