package songmodel

import (
	"reflect"
	"testing"

	"github.com/susynth/susynth-glicol/internal/score"
)

// A set in a language that is not Glicol has the same song: its comments
// are sorted and read with its own mark and its own word for a part.
func TestModelOfAnyLanguage(t *testing.T) {
	isFX := func(name string) bool { return name == "reverb" }
	names := map[string]bool{"lead": true, "hat": true, "pad": true, "hall": true}
	for _, mark := range marks {
		code := []string{
			mark + " bpm 96", mark + " time 3/4", mark + " bpm link",
			mark + " section intro 4 bars: lead hat", mark + " section verse 8 bars: all", mark + " verse tempo 120",
			mark + " bus hall reverb room 0.8", mark + " lead hat sends 0.3 to hall", mark + " pad ducks under hat",
			mark + " lead pad plays Kars", mark + " set \"Kars\" \"Mix\" 0.5", mark + " lfo \"Kars\" \"Mix\" sine 4 beats depth 0.2",
			mark + " midi cc 7 master", mark + " midi notes play lead", mark + " master -14 lufs",
			mark + " lead swing 60%", mark + " lead vel 100 80", mark + " record \\take 4 beats", mark + " the bass plays loud",
			"lead: 60 62", "  " + mark + " hat gain -3 dB",
		}
		said, words := Sort(score.Comments(code, mark), Kinds(), names, isFX)
		m := Read(said, words, Words{Mark: mark, Part: "loop"}, isFX)
		if m.Tempo != 96 || m.Num != 3 || m.Den != 4 || !m.FollowsLink || m.Song.Bar != 3 {
			t.Errorf("%s: tempo %v, time %d/%d, link %v, bar %v", mark, m.Tempo, m.Num, m.Den, m.FollowsLink, m.Song.Bar)
		}
		if len(m.Song.Sections) != 2 || m.Song.Sections[1].Tempo != 120 || m.Song.Bars() != 12 {
			t.Errorf("%s: song %+v", mark, m.Song)
		}
		if len(m.Buses) != 1 || len(m.Sends) != 2 || m.Sends[1].Part != "hat" || len(m.Ducks) != 1 {
			t.Errorf("%s: buses %+v, sends %+v, ducks %+v", mark, m.Buses, m.Sends, m.Ducks)
		}
		if len(m.Plugs) != 2 || m.Plugs[1].Part != "pad" || m.Plugs[1].Name != "Kars#2" || !reflect.DeepEqual(m.Copies, map[string][]string{"kars": {"Kars#2"}}) {
			t.Errorf("%s: plugs %+v, copies %v", mark, m.Plugs, m.Copies)
		}
		if len(m.PlugSets) != 1 || len(m.LFOs) != 1 || len(m.MidiMaps) != 1 || len(m.MidiPlays) != 1 || m.Master == nil || len(m.Takes) != 1 {
			t.Errorf("%s: sets %d, lfos %d, midi %d and %d, master %v, takes %d", mark, len(m.PlugSets), len(m.LFOs), len(m.MidiMaps), len(m.MidiPlays), m.Master, len(m.Takes))
		}
		if g := m.Grooves.Of("lead"); g.Swing != 60 || len(m.Vels["lead"]) != 2 {
			t.Errorf("%s: groove %+v, vels %v", mark, g, m.Vels)
		}
		if len(m.Words) != 1 || m.Words[0].Text != "the bass plays loud" || m.Words[0].Line != 19 {
			t.Errorf("%s: words %+v", mark, m.Words)
		}
		if got := m.Of(KindGain); !reflect.DeepEqual(got, []score.Line{{No: 21, Text: "hat gain -3 dB"}}) {
			t.Errorf("%s: gain lines %+v", mark, got)
		}
	}
}

// A language adds a kind of its own to the list its comments are sorted by.
func TestSortWithALanguagesOwnKind(t *testing.T) {
	own := KindOf{Kind: "engine", Find: func(text string) []string {
		if text == "engine fast" {
			return []string{text}
		}
		return nil
	}}
	said, words := Sort(score.Comments([]string{"# engine fast", "# bpm 100", "# hello"}, "#"), append(Kinds(), own), nil, func(string) bool { return false })
	if len(said) != 2 || said[0].Kind != "engine" || said[1].Kind != KindBPM || said[1].Fields[1] != "100" || len(words) != 1 {
		t.Errorf("said %+v, words %+v", said, words)
	}
}
