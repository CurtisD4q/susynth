package vst3

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// A .vstpreset file is how VST3 programs save a plug-in's sound: a host's
// "save preset" writes one, and many plug-ins come with a folder of them.
// It holds the plug-in's class id and its settings in named chunks: "Comp"
// for the component (the sound) and "Cont" for the controller.
//
//	"VST3"  version (int32)  class id (32 letters)  where the list is (int64)
//	... chunks ...
//	"List"  count (int32)  then for each: id (4 letters), where (int64), size (int64)
//
// Numbers are little-endian.

// ErrPreset means a file is not a .vstpreset this can read.
var ErrPreset = errors.New("vst3: not a .vstpreset file")

const presetHeader = 4 + 4 + 32 + 8

// ParsePreset reads a .vstpreset: the class id of the plug-in it is for (as
// plugin.Info.ID has it) and its two chunks. Either chunk may be missing.
func ParsePreset(b []byte) (classID string, comp, ctrl []byte, err error) {
	if len(b) < presetHeader || string(b[:4]) != "VST3" {
		return "", nil, nil, ErrPreset
	}
	classID = strings.ToUpper(string(b[8:40]))
	at := int64(binary.LittleEndian.Uint64(b[40:]))
	if at < presetHeader || at > int64(len(b))-8 || string(b[at:at+4]) != "List" {
		return "", nil, nil, ErrPreset
	}
	n := int64(binary.LittleEndian.Uint32(b[at+4:]))
	if n < 0 || n > 1024 || at+8+n*20 > int64(len(b)) {
		return "", nil, nil, ErrPreset
	}
	for i := int64(0); i < n; i++ {
		e := b[at+8+i*20:]
		off, size := int64(binary.LittleEndian.Uint64(e[4:])), int64(binary.LittleEndian.Uint64(e[12:]))
		if off < presetHeader || size < 0 || off > int64(len(b)) || size > int64(len(b))-off {
			return "", nil, nil, ErrPreset
		}
		switch string(e[:4]) {
		case "Comp":
			comp = b[off : off+size]
		case "Cont":
			ctrl = b[off : off+size]
		}
	}
	if comp == nil && ctrl == nil {
		return "", nil, nil, fmt.Errorf("%w: it holds no settings", ErrPreset)
	}
	return classID, comp, ctrl, nil
}

// WritePreset makes a .vstpreset from a plug-in's class id and chunks.
func WritePreset(classID string, comp, ctrl []byte) ([]byte, error) {
	if len(classID) != 32 {
		return nil, errors.New("vst3: a class id is 32 letters")
	}
	b := append(make([]byte, 0, presetHeader+len(comp)+len(ctrl)+64), "VST3"...)
	b = binary.LittleEndian.AppendUint32(b, 1)
	b = append(b, strings.ToUpper(classID)...)
	b = binary.LittleEndian.AppendUint64(b, uint64(presetHeader+len(comp)+len(ctrl)))
	compAt := len(b)
	b = append(b, comp...)
	ctrlAt := len(b)
	b = append(b, ctrl...)
	b = append(b, "List"...)
	b = binary.LittleEndian.AppendUint32(b, 2)
	for _, c := range []struct {
		id       string
		at, size int
	}{{"Comp", compAt, len(comp)}, {"Cont", ctrlAt, len(ctrl)}} {
		b = append(b, c.id...)
		b = binary.LittleEndian.AppendUint64(b, uint64(c.at))
		b = binary.LittleEndian.AppendUint64(b, uint64(c.size))
	}
	return b, nil
}

// PresetState turns a .vstpreset into the state Instance.LoadState takes,
// after checking it is for the plug-in with this class id.
func PresetState(file []byte, classID string) ([]byte, error) {
	id, comp, ctrl, err := ParsePreset(file)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(id, classID) {
		return nil, errors.New("vst3: that preset is for a different plug-in")
	}
	return JoinState(comp, ctrl), nil
}

// JoinState and SplitState are the form Instance.SaveState gives a
// plug-in's settings in: the component's, with its length before it, then
// the controller's.
func JoinState(comp, ctrl []byte) []byte {
	out := binary.LittleEndian.AppendUint32(make([]byte, 0, 4+len(comp)+len(ctrl)), uint32(len(comp)))
	return append(append(out, comp...), ctrl...)
}

// SplitState undoes JoinState.
func SplitState(state []byte) (comp, ctrl []byte, err error) {
	if len(state) < 4 || int(binary.LittleEndian.Uint32(state)) > len(state)-4 {
		return nil, nil, errors.New("vst3: that is not a saved VST3 state")
	}
	n := int(binary.LittleEndian.Uint32(state))
	return state[4 : 4+n], state[4+n:], nil
}
