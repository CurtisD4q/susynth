package modhost

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// Whatever a reader says of itself, what is kept of it is plain: no line
// breaks or control characters in what the program will show.
func FuzzDescribe(f *testing.F) {
	f.Add([]byte(`{"wire":1,"description":{"Name":"taps","Kind":"notes","Version":"1","Extensions":[".taps"],"CommentMark":"#","PartWord":"line","MinTempo":20,"MaxTempo":400}}`))
	f.Add([]byte(`{"wire":1,"description":{"Name":"taps","Kind":"notes","Version":"1\u001b[2J","Extensions":[".taps"],"CommentMark":"#","PartWord":"line","MinTempo":20,"MaxTempo":400,"Title":"a\nb","Groups":[{"Name":"\u0007","About":"x\ny"}]}}`))
	m := modules.Manifest{Name: "taps", Kind: modules.KindLanguage, Extensions: []string{".taps"}}
	f.Fuzz(func(t *testing.T, data []byte) {
		var a modwire.Answer
		if json.Unmarshal(data, &a) != nil || a.Description == nil {
			return
		}
		d, err := describe(*a.Description, m)
		if err != nil {
			return
		}
		shown := []string{d.Name, d.Title, d.NotesWord, d.Version, d.CommentMark, d.PartWord}
		shown = append(shown, d.Versions...)
		shown = append(shown, d.Cannot...)
		for _, g := range d.Groups {
			shown = append(shown, g.Name, g.About)
		}
		for _, w := range d.Words {
			shown = append(shown, w.Text, w.Group, w.About)
		}
		for _, s := range shown {
			if strings.ContainsAny(s, "\n\r\x1b\x00\x07") {
				t.Errorf("kept of a reader: %q", s)
			}
		}
	})
}

// Whatever question comes to a module's side, it answers and does not
// fall over.
func FuzzReply(f *testing.F) {
	f.Add([]byte(`{"wire":1,"ask":"describe"}`))
	f.Add([]byte(`{"wire":1,"ask":"read","code":"tune: 60 _ 62\n"}`))
	f.Add([]byte(`{"wire":99,"ask":"nothing","line":-5}`))
	f.Add([]byte(`[]`))
	var r lang.Reader = langtest.TapsShown
	f.Fuzz(func(t *testing.T, q []byte) {
		var a modwire.Answer
		if err := json.Unmarshal(modwire.Reply(r, q), &a); err != nil {
			t.Errorf("an answer that is not one: %v", err)
		}
	})
}

// Whatever a reader answers of a set, what is kept of it can be so: a
// tempo the language plays or none, every line one the text has, the
// characters of a mistake within its line, each sample named once.
func FuzzReading(f *testing.F) {
	f.Add([]byte(`{"Parts":[{"Name":"tune","First":1,"Last":1,"Heard":true}],"Tempo":120}`), "tune: 60 _ 62\n")
	f.Add([]byte(`{"Tempo":-12}`), "tune: 60\n")
	f.Add([]byte(`{"Tempo":1e300,"Parts":[{"Name":"a","First":-3,"Last":9}],"Comments":[{"Line":-1,"Text":"x"},{"Line":99}]}`), "a\nb")
	f.Add([]byte(`{"Mistakes":[{"Line":1,"From":4,"To":2,"Text":"backwards"},{"Line":1,"From":0,"To":400,"Text":"past the end"},{"Line":0,"From":3,"To":5,"Text":"of no line"},{"Line":-2,"Text":"no such line"},{"Line":2,"From":-1,"Text":"negative"}]}`), "tune: 60\n")
	f.Add([]byte(`{"Samples":["bd","bd","","a\nb","sn"],"Tempo":19.999}`), "")
	d := lang.Description{MinTempo: 20, MaxTempo: 400}
	f.Fuzz(func(t *testing.T, data []byte, code string) {
		var got lang.Reading
		if json.Unmarshal(data, &got) != nil {
			return
		}
		out := reading(got, code, d)
		text := strings.Split(code, "\n")
		n := len(text)
		if out.Tempo != 0 && !(out.Tempo >= d.MinTempo && out.Tempo <= d.MaxTempo) {
			t.Errorf("a tempo of %v was kept, and the language plays %v to %v", out.Tempo, d.MinTempo, d.MaxTempo)
		}
		for _, p := range out.Parts {
			if p.First < 1 || p.Last < p.First || p.Last > n || p.Name == "" || strings.ContainsAny(p.Name, "\n\r\x1b\x00") {
				t.Errorf("a part was kept that cannot be: %+v, in %d lines", p, n)
			}
		}
		for _, c := range out.Comments {
			if c.Line < 1 || c.Line > n {
				t.Errorf("a comment was kept on line %d of %d", c.Line, n)
			}
		}
		for _, m := range out.Mistakes {
			if m.Line < 0 || m.Line > n || m.From < 0 || m.To < 0 {
				t.Errorf("a mistake was kept that cannot be: %+v, in %d lines", m, n)
				continue
			}
			if m.From == 0 && m.To == 0 {
				continue
			}
			if m.Line == 0 {
				t.Errorf("a mistake of the whole set was kept with characters: %+v", m)
				continue
			}
			if w := len([]rune(text[m.Line-1])); m.From > w || m.To > w || (m.To != 0 && m.To < m.From) {
				t.Errorf("a mistake was kept at characters %d to %d of a line of %d", m.From, m.To, w)
			}
			if strings.ContainsAny(m.Text, "\n\r\x1b\x00") {
				t.Errorf("a mistake's words were kept as they came: %q", m.Text)
			}
		}
		seen := map[string]bool{}
		for _, s := range out.Samples {
			if s == "" || seen[s] || strings.ContainsAny(s, "\n\r\x1b\x00") {
				t.Errorf("a sample was kept that is empty, twice there, or not plain: %q", s)
			}
			seen[s] = true
		}
	})
}
