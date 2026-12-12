//go:build linux && (amd64 || arm64)

package vst3

import (
	"runtime"
	"sort"
	"sync"
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego"
)

// What a plug-in expects of its host, made in Go.
//
// Each is an object the plug-in holds a pointer to: its first word points
// to a table of functions, as with the plug-in's own. A Go function can
// only be turned into a C one a limited number of times in a program's
// life, so the tables are made once and shared by every plug-in; each
// object carries the number of the instance it belongs to, and the
// functions look the instance up by it.

// The kinds of host object, each answering to its own interface.
// IComponentHandler::restartComponent's flags that need the plug-in
// switched off and on.
const (
	restartReload  = 1 << 0 // kReloadComponent
	restartIO      = 1 << 1 // kIoChanged
	restartLatency = 1 << 3 // kLatencyChanged
)

const (
	kindApp = iota
	kindHandler
	kindEvents
	kindChanges
	kindQueue
	kindStream
	numKinds
)

const (
	maxEvents = 1024 // notes one block can carry
	maxQueues = 256  // different parameters one block can change
)

// hostObj is the object as the plug-in sees it.
type hostObj struct {
	table uintptr
	inst  uintptr // which Instance
	kind  uintptr
	index uintptr // for a queue: which one
}

type point struct {
	offset int32
	value  float64
}

// hostObjects is one instance's set.
type hostObjects struct {
	id     uintptr
	in     *Instance
	objs   *[numKinds]hostObj
	queues *[maxQueues]hostObj
	pin    runtime.Pinner

	evs  *[maxEvents]cEvent
	nEvs int
	qIDs [maxQueues]uint32
	qPts [maxQueues][]point
	nQ   int

	streamBuf []byte
	streamPos int
}

var (
	tablesOnce sync.Once
	tables     *[numKinds][8]uintptr
	kindIID    = [numKinds]*tuid{&iidHostApplication, &iidComponentHandler, &iidEventList, &iidParameterChanges, &iidParamValueQueue, &iidBStream}

	liveMu sync.Mutex
	live   = map[uintptr]*hostObjects{}
	nextID uintptr
)

func objFor(this uintptr) (*hostObjects, *hostObj) {
	o := (*hostObj)(cptr(this))
	liveMu.Lock()
	h := live[o.inst]
	liveMu.Unlock()
	return h, o
}

func makeTables() {
	// every host object: which interfaces it is, and counting that does
	// nothing (the instance owns them)
	queryInterface := purego.NewCallback(func(this, id, out uintptr) uintptr {
		o := (*hostObj)(cptr(this))
		want := *(*tuid)(cptr(id))
		if out == 0 {
			return noInterface
		}
		if o.kind < numKinds && (want == iidFUnknown || want == *kindIID[o.kind]) {
			*(*uintptr)(cptr(out)) = this
			return resultOK
		}
		*(*uintptr)(cptr(out)) = 0
		return noInterface
	})
	count := purego.NewCallback(func(this uintptr) uintptr { return 1 })
	ok := func() uintptr { return resultOK }
	t := new([numKinds][8]uintptr)
	for k := range t {
		t[k][0], t[k][1], t[k][2] = queryInterface, count, count
	}

	// IHostApplication: getName, createInstance
	t[kindApp][3] = purego.NewCallback(func(this, name uintptr) uintptr {
		if name == 0 {
			return resultFalse
		}
		out := unsafe.Slice((*uint16)(cptr(name)), 128)
		n := copy(out[:127], utf16.Encode([]rune("susynth-sonicpi")))
		out[n] = 0
		return resultOK
	})
	t[kindApp][4] = purego.NewCallback(func(this, cid, id, out uintptr) uintptr {
		if out != 0 {
			*(*uintptr)(cptr(out)) = 0
		}
		return resultFalse // no messages or attribute lists to hand out
	})

	// IComponentHandler: beginEdit, performEdit, endEdit, restartComponent.
	// The plug-in telling us of its own changes; there is no window, so
	// nothing follows from them.
	t[kindHandler][3] = purego.NewCallback(func(this uintptr, id uint32) uintptr { return ok() })
	t[kindHandler][4] = purego.NewCallback(func(this uintptr, id uint32, value float64) uintptr { return ok() })
	t[kindHandler][5] = purego.NewCallback(func(this uintptr, id uint32) uintptr { return ok() })
	// restartComponent is how a plug-in says its delay has changed (or its
	// buses, or that it must be loaded afresh): the host is to switch it
	// off and on again and ask the delay anew. It may be called from any
	// thread, so it leaves a note for the host's own (Instance.Restart).
	t[kindHandler][6] = purego.NewCallback(func(this uintptr, flags int32) uintptr {
		if h, _ := objFor(this); h != nil && h.in != nil && flags&(restartReload|restartIO|restartLatency) != 0 {
			h.in.wantRestart.Store(true)
		}
		return ok()
	})

	// IEventList: getEventCount, getEvent, addEvent
	t[kindEvents][3] = purego.NewCallback(func(this uintptr) uintptr {
		h, _ := objFor(this)
		if h == nil {
			return 0
		}
		return uintptr(h.nEvs)
	})
	t[kindEvents][4] = purego.NewCallback(func(this uintptr, index int32, out uintptr) uintptr {
		h, _ := objFor(this)
		if h == nil || index < 0 || int(index) >= h.nEvs || out == 0 {
			return resultFalse
		}
		*(*cEvent)(cptr(out)) = h.evs[index]
		return resultOK
	})
	t[kindEvents][5] = purego.NewCallback(func(this, event uintptr) uintptr { return resultFalse })

	// IParameterChanges: getParameterCount, getParameterData, addParameterData
	t[kindChanges][3] = purego.NewCallback(func(this uintptr) uintptr {
		h, _ := objFor(this)
		if h == nil {
			return 0
		}
		return uintptr(h.nQ)
	})
	t[kindChanges][4] = purego.NewCallback(func(this uintptr, index int32) uintptr {
		h, _ := objFor(this)
		if h == nil || index < 0 || int(index) >= h.nQ {
			return 0
		}
		return uintptr(unsafe.Pointer(&h.queues[index]))
	})
	t[kindChanges][5] = purego.NewCallback(func(this, id, index uintptr) uintptr { return 0 })

	// IParamValueQueue: getParameterId, getPointCount, getPoint, addPoint
	t[kindQueue][3] = purego.NewCallback(func(this uintptr) uintptr {
		h, o := objFor(this)
		if h == nil || o.index >= uintptr(h.nQ) {
			return 0
		}
		return uintptr(h.qIDs[o.index])
	})
	t[kindQueue][4] = purego.NewCallback(func(this uintptr) uintptr {
		h, o := objFor(this)
		if h == nil || o.index >= uintptr(h.nQ) {
			return 0
		}
		return uintptr(len(h.qPts[o.index]))
	})
	t[kindQueue][5] = purego.NewCallback(func(this uintptr, index int32, offset, value uintptr) uintptr {
		h, o := objFor(this)
		if h == nil || o.index >= uintptr(h.nQ) || index < 0 || int(index) >= len(h.qPts[o.index]) || offset == 0 || value == 0 {
			return resultFalse
		}
		p := h.qPts[o.index][index]
		*(*int32)(cptr(offset)) = p.offset
		*(*float64)(cptr(value)) = p.value
		return resultOK
	})
	t[kindQueue][6] = purego.NewCallback(func(this uintptr, offset int32, value float64, index uintptr) uintptr { return resultFalse })

	// IBStream: read, write, seek, tell
	t[kindStream][3] = purego.NewCallback(func(this, buf uintptr, n int32, got uintptr) uintptr {
		h, _ := objFor(this)
		if h == nil || n < 0 || buf == 0 {
			return resultFalse
		}
		k := copy(unsafe.Slice((*byte)(cptr(buf)), n), h.streamBuf[min(h.streamPos, len(h.streamBuf)):])
		h.streamPos += k
		if got != 0 {
			*(*int32)(cptr(got)) = int32(k)
		}
		return resultOK
	})
	t[kindStream][4] = purego.NewCallback(func(this, buf uintptr, n int32, wrote uintptr) uintptr {
		h, _ := objFor(this)
		if h == nil || n < 0 || buf == 0 || h.streamPos+int(n) > 256<<20 {
			return resultFalse
		}
		if end := h.streamPos + int(n); end > len(h.streamBuf) {
			h.streamBuf = append(h.streamBuf, make([]byte, end-len(h.streamBuf))...)
		}
		copy(h.streamBuf[h.streamPos:], unsafe.Slice((*byte)(cptr(buf)), n))
		h.streamPos += int(n)
		if wrote != 0 {
			*(*int32)(cptr(wrote)) = n
		}
		return resultOK
	})
	t[kindStream][5] = purego.NewCallback(func(this uintptr, pos int64, mode int32, result uintptr) uintptr {
		h, _ := objFor(this)
		if h == nil {
			return resultFalse
		}
		switch mode {
		case 0: // from the start
		case 1: // from here
			pos += int64(h.streamPos)
		case 2: // from the end
			pos += int64(len(h.streamBuf))
		default:
			return resultFalse
		}
		if pos < 0 || pos > 256<<20 {
			return resultFalse
		}
		h.streamPos = int(pos)
		if result != 0 {
			*(*int64)(cptr(result)) = pos
		}
		return resultOK
	})
	t[kindStream][6] = purego.NewCallback(func(this, pos uintptr) uintptr {
		h, _ := objFor(this)
		if h == nil || pos == 0 {
			return resultFalse
		}
		*(*int64)(cptr(pos)) = int64(h.streamPos)
		return resultOK
	})
	tables = t
}

func newHostObjects(in *Instance) *hostObjects {
	tablesOnce.Do(makeTables)
	h := &hostObjects{in: in, objs: new([numKinds]hostObj), queues: new([maxQueues]hostObj), evs: new([maxEvents]cEvent)}
	liveMu.Lock()
	nextID++
	h.id = nextID
	live[h.id] = h
	liveMu.Unlock()
	for k := range h.objs {
		h.objs[k] = hostObj{table: uintptr(unsafe.Pointer(&tables[k][0])), inst: h.id, kind: uintptr(k)}
	}
	for i := range h.queues {
		h.queues[i] = hostObj{table: uintptr(unsafe.Pointer(&tables[kindQueue][0])), inst: h.id, kind: kindQueue, index: uintptr(i)}
	}
	h.pin.Pin(h.objs)
	h.pin.Pin(h.queues)
	h.pin.Pin(h.evs)
	return h
}

func (h *hostObjects) obj(kind int) uintptr { return uintptr(unsafe.Pointer(&h.objs[kind])) }
func (h *hostObjects) app() uintptr         { return h.obj(kindApp) }
func (h *hostObjects) handler() uintptr     { return h.obj(kindHandler) }
func (h *hostObjects) events() uintptr      { return h.obj(kindEvents) }
func (h *hostObjects) changes() uintptr     { return h.obj(kindChanges) }
func (h *hostObjects) stream() uintptr      { return h.obj(kindStream) }

// addEvent queues a note for the next block; past the most a block can
// carry, notes are dropped.
func (h *hostObjects) addEvent(e cEvent) {
	if h.nEvs < maxEvents {
		h.evs[h.nEvs] = e
		h.nEvs++
	}
}

// sortEvents puts the block's notes in the order of their frames, as the
// plug-in expects, keeping the order they were given where frames tie.
func (h *hostObjects) sortEvents() {
	evs := h.evs[:h.nEvs]
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].sampleOffset < evs[j].sampleOffset })
	for i := 0; i < h.nQ; i++ {
		pts := h.qPts[i]
		sort.SliceStable(pts, func(a, b int) bool { return pts[a].offset < pts[b].offset })
	}
}

// addPoint queues a parameter change for the next block.
func (h *hostObjects) addPoint(id uint32, offset int32, value float64) {
	for i := 0; i < h.nQ; i++ {
		if h.qIDs[i] == id {
			h.qPts[i] = append(h.qPts[i], point{offset, value})
			return
		}
	}
	if h.nQ < maxQueues {
		h.qIDs[h.nQ] = id
		h.qPts[h.nQ] = append(h.qPts[h.nQ][:0], point{offset, value})
		h.nQ++
	}
}

func (h *hostObjects) clearBlock() {
	h.nEvs, h.nQ = 0, 0
}

func (h *hostObjects) close() {
	liveMu.Lock()
	delete(live, h.id)
	liveMu.Unlock()
	h.pin.Unpin()
}
