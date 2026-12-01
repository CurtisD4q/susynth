package vst3

import (
	"bytes"
	"errors"
	"testing"
)

func TestPresetFile(t *testing.T) {
	id := "737573796E7468207465737473796E31"
	comp, ctrl := []byte("the component's settings"), []byte("the controller's")
	file, err := WritePreset(id, comp, ctrl)
	if err != nil {
		t.Fatal(err)
	}
	if string(file[:4]) != "VST3" || string(file[8:40]) != id {
		t.Fatalf("header % x", file[:48])
	}
	gotID, c, k, err := ParsePreset(file)
	if err != nil || gotID != id || !bytes.Equal(c, comp) || !bytes.Equal(k, ctrl) {
		t.Fatalf("%q %q %q %v", gotID, c, k, err)
	}
	st, err := PresetState(file, "737573796e7468207465737473796e31") // case does not matter
	if err != nil {
		t.Fatal(err)
	}
	if c, k, err := SplitState(st); err != nil || !bytes.Equal(c, comp) || !bytes.Equal(k, ctrl) {
		t.Fatalf("%q %q %v", c, k, err)
	}
	if _, err := PresetState(file, "00000000000000000000000000000000"); err == nil {
		t.Error("a preset for another plug-in should be refused")
	}
	// a file cut short anywhere, or scribbled on, is refused and never read past its end
	for n := 0; n < len(file); n++ {
		if _, _, _, err := ParsePreset(file[:n]); err == nil {
			t.Fatalf("a file cut to %d bytes was accepted", n)
		}
	}
	bad := append([]byte(nil), file...)
	bad[len(bad)-8] = 0xff // a chunk said to be far longer than the file
	if _, _, _, err := ParsePreset(bad); !errors.Is(err, ErrPreset) {
		t.Errorf("a chunk past the end: %v", err)
	}
	if _, _, err := SplitState([]byte{9, 0, 0, 0, 1}); err == nil {
		t.Error("a state shorter than it says should be refused")
	}
	if _, err := WritePreset("short", nil, nil); err == nil {
		t.Error("a class id must be 32 letters")
	}
}

func FuzzParsePreset(f *testing.F) {
	file, _ := WritePreset("737573796E7468207465737473796E31", []byte("abc"), []byte("de"))
	f.Add(file)
	f.Fuzz(func(t *testing.T, b []byte) {
		ParsePreset(b)
	})
}
