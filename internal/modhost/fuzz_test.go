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
