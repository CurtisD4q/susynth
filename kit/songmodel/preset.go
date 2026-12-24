package songmodel

import "strings"

// A preset is a sound ready to put into a set: a few lines of a
// language's code, whose first line, a comment, may say what it is. Its
// text is read and written the same in every language, by the mark its
// comments start with.

// Preset is one sound.
type Preset struct {
	Name  string // bass-acid
	About string // its first comment: what it is
	Code  string // the parts, and the comments about them
	Own   bool   // the person's, in their presets folder
}

// ReadPreset parts a preset's text into what it says it is and its code,
// in a language whose comments start with mark.
func ReadPreset(mark, name, text string, own bool) Preset {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	p := Preset{Name: name, Own: own}
	if len(lines) > 0 {
		if about, ok := strings.CutPrefix(strings.TrimSpace(lines[0]), mark); ok && mark != "" && !saysOfAPart(about) {
			p.About = strings.TrimSpace(about)
			lines = lines[1:]
		}
	}
	p.Code = strings.Trim(strings.Join(lines, "\n"), "\n")
	return p
}

// saysOfAPart reports whether a first comment is one a set reads (lead
// plays…, lead vel…) and not a line about the preset.
func saysOfAPart(about string) bool {
	f := strings.Fields(about)
	if len(f) < 2 {
		return false
	}
	switch f[1] {
	case "plays", "through", "vel", "len", "sends", "ducks", "swing", "humanise", "humanize":
		return true
	}
	return false
}

// Text is the preset as its file has it and as it goes into a set: what
// it is, as a comment that starts with mark, and its code.
func (p Preset) Text(mark string) string {
	if p.About == "" {
		return p.Code
	}
	return mark + " " + p.About + "\n" + p.Code
}
