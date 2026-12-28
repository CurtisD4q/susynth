package config

import (
	"encoding/json"
	"maps"
	"slices"
)

// merged is the settings there, with what was changed here: each setting
// that differs in mine from what it was. Of the three that are lists, what
// was put in and taken out here is, and the rest is as it is there.
func merged(was, mine, there Config) Config {
	w, m, out := was.fields(), mine.fields(), there.fields()
	for _, name := range slices.Concat(slices.Collect(maps.Keys(w)), slices.Collect(maps.Keys(m))) {
		if string(w[name]) == string(m[name]) {
			continue
		}
		if v, ok := m[name]; ok {
			out[name] = v
		} else { // one left out is nothing: off, none
			delete(out, name)
		}
	}
	b, _ := json.Marshal(out)
	var c Config
	if json.Unmarshal(b, &c) != nil {
		return mine
	}
	c.FetchHosts = mergedList(was.FetchHosts, mine.FetchHosts, there.FetchHosts, func(a, b string) bool { return a == b })
	// a control moves one thing, and a thing is moved by one control
	c.MidiMap = mergedList(was.MidiMap, mine.MidiMap, there.MidiMap, func(a, b MidiBinding) bool {
		return a.Target == b.Target || a.Channel == b.Channel && a.Control == b.Control
	})
	c.OutputDelay = maps.Clone(there.OutputDelay)
	for _, o := range slices.Concat(slices.Collect(maps.Keys(was.OutputDelay)), slices.Collect(maps.Keys(mine.OutputDelay))) {
		old, had := was.OutputDelay[o]
		now, has := mine.OutputDelay[o]
		switch {
		case had == has && old == now:
		case !has:
			delete(c.OutputDelay, o)
		default:
			if c.OutputDelay == nil {
				c.OutputDelay = map[string]int{}
			}
			c.OutputDelay[o] = now
		}
	}
	return c
}

// mergedList is there without what was taken out here, and with what was
// put in, which takes the place of any it cannot be beside.
func mergedList[T comparable](was, mine, there []T, instead func(a, b T) bool) []T {
	var out, added []T
	for _, x := range mine {
		if !slices.Contains(was, x) {
			added = append(added, x)
		}
	}
	for _, x := range there {
		gone := slices.Contains(was, x) && !slices.Contains(mine, x)
		if !gone && !slices.ContainsFunc(added, func(a T) bool { return instead(a, x) }) {
			out = append(out, x)
		}
	}
	return append(out, added...)
}

// with is the settings with those named as other has them.
func (c Config) with(other Config, names []string) Config {
	f, o := c.fields(), other.fields()
	for _, name := range names {
		delete(f, name)
		if v, ok := o[name]; ok {
			f[name] = v
		}
	}
	b, _ := json.Marshal(f)
	var out Config
	if json.Unmarshal(b, &out) != nil {
		return c
	}
	return out
}

// fields are the settings by their names in the file.
func (c Config) fields() map[string]json.RawMessage {
	b, _ := json.Marshal(c)
	out := map[string]json.RawMessage{}
	_ = json.Unmarshal(b, &out)
	return out
}

// copied is the settings with nothing shared with these.
func (c Config) copied() *Config {
	b, _ := json.Marshal(c)
	out := &Config{}
	_ = json.Unmarshal(b, out)
	return out
}
