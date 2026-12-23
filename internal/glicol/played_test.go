package glicol

import (
	"strings"
	"testing"
)

func TestWhatIsPlayedIsWrittenAsATake(t *testing.T) {
	// each note on its nearest sixteenth; one played just before the end is the first step
	notes := []HandNote{{Beat: 0.02, Note: 60, Velocity: 100}, {Beat: 0.98, Note: 64, Velocity: 80}, {Beat: 1.6, Note: 67, Velocity: 127}, {Beat: 3.95, Note: 72, Velocity: 50}, {Beat: 1.01, Note: 65, Velocity: 90}}
	// two notes on a step are a chord: the first played is the seq's, the other a voice after a |
	seq, vel, lost := TakeSeq(notes, 1, 4)
	if seq != "seq 60 _ _ _ 64 _ 67 _ _ _ _ _ _ _ _ _ | seq 72 _ _ _ 65 _ _ _ _ _ _ _ _ _ _ _" || lost != 0 || len(vel) != 3 || vel[0] != 100 || vel[1] != 80 || vel[2] != 127 || TakeNotes(seq) != 5 {
		t.Errorf("one bar: %q %v, %d lost", seq, vel, lost)
	}
	seq, vel, lost = TakeSeq(notes, 2, 4)
	if !strings.HasPrefix(seq, "speed 0.5 >> seq 60 _ _ _ 64 _ 67 _ _ _ _ _ _ _ _ _ 72 _ ") || !strings.Contains(seq, " | speed 0.5 >> seq _ _ _ _ 65 _ ") || strings.Count(seq, " ") != 2*(3+32)+2 || lost != 0 || len(vel) != 4 {
		t.Errorf("two bars: %q %v, %d lost", seq, vel, lost)
	}
	// no two notes on a step: one seq, as a take always was
	if seq, vel, lost = TakeSeq(notes[:4], 2, 4); strings.Contains(seq, "|") || !strings.HasPrefix(seq, "speed 0.5 >> seq 60 _ _ _ 64 _ 67 _ ") || len(vel) != 4 || lost != 0 {
		t.Errorf("no chord: %q %v, %d lost", seq, vel, lost)
	}
	// a note twice on a step, and a sixth note of a chord, are lost
	var many []HandNote
	for _, n := range []int{60, 64, 67, 71, 74, 60} {
		many = append(many, HandNote{Beat: 0, Note: n, Velocity: 90})
	}
	if seq, _, lost = TakeSeq(many, 1, 4); strings.Count(seq, "|") != TakeVoices-1 || lost != 2 || TakeNotes(seq) != 4 {
		t.Errorf("a chord of six: %q, %d lost", seq, lost)
	}
	for beats, want := range map[float64]int{0.5: 1, 4: 1, 4.1: 1, 4.5: 2, 8: 2, 9: 4, 17: 8, 100: 8} {
		if got := TakeBars(beats, 4); got != want {
			t.Errorf("%v beats: %d bars, want %d", beats, got, want)
		}
	}

	code := "// bpm 120\n// midi notes play lead\n// lead vel 100 60\nlead: speed 2 >> seq 60 _ 62 _ >> sawsynth 0.01 0.2 >> mul 0.3 // mine\n\nkick: seq 60 60 >> bd 0.2\n"
	s := Parse(code)
	r, n, err := s.AddTake("lead", "seq 64 _ 67 _", []int{90, 70}, 2)
	got := apply(t, r, err)
	want := "// bpm 120\n// midi notes play lead\n// lead vel 90 70\n// lead take 0: speed 2 >> seq 60 _ 62 _\n// lead take 0 vel 100 60\n// lead take 1: seq 64 _ 67 _\n// lead take 1 vel 90 70\n// lead take 1 len 2\n// lead len 2\nlead: seq 64 _ 67 _ >> sawsynth 0.01 0.2 >> mul 0.3 // mine\n\nkick: seq 60 60 >> bd 0.2\n"
	if n != 1 || got != want {
		t.Fatalf("the first take (%d):\n%s\nwant:\n%s", n, got, want)
	}
	if ms := Mistakes(got); len(ms) != 0 {
		t.Errorf("mistakes: %+v", ms)
	}
	// the chain plays the take's notes, at the take's levels and lengths
	st := SeqStepsAt(got, 120)["lead"]
	if len(st.Steps) != 2 || st.Steps[0].Note != 64 || st.Steps[0].Level != 90.0/127 || st.Steps[1].Level != 70.0/127 || st.Steps[0].Beats != 2 {
		t.Errorf("the take's steps: %+v", st.Steps)
	}
	// a second take beside the first; then back to the notes it had
	s = Parse(got)
	r, n, err = s.AddTake("lead", "seq 72", nil, 0)
	got = apply(t, r, err)
	if n != 2 || !strings.Contains(got, "\n// lead take 2: seq 72\nlead: seq 72 >> sawsynth 0.01 0.2 >> mul 0.3 // mine\n") || strings.Contains(got, "// lead vel") || strings.Contains(got, "// lead len") || strings.Count(got, "take 0:") != 1 {
		t.Fatalf("the second take (%d):\n%s", n, got)
	}
	s = Parse(got)
	takes, now := s.PlayedTakes("lead")
	if len(takes) != 3 || takes[1].Notes != "seq 64 _ 67 _" || takes[1].Vel != "90 70" || takes[1].Len != "2" || takes[0].Vel != "100 60" || now != 2 {
		t.Errorf("takes: %+v, now %d", takes, now)
	}
	r, err = s.UseTake("lead", 0)
	got = apply(t, r, err)
	if st := SeqStepsAt(got, 120)["lead"]; len(st.Steps) != 2 || st.Steps[0].Note != 60 || st.Steps[0].Level != 100.0/127 || st.Speed != 2 || st.Steps[0].Beats != 0 {
		t.Errorf("back to what it had: %+v", st)
	}
	if _, now := Parse(got).PlayedTakes("lead"); now != 0 {
		t.Errorf("now %d, want take 0", now)
	}
	r, err = Parse(got).UseTake("lead", 1)
	if got1 := apply(t, r, err); !strings.Contains(got1, "// lead vel 90 70\n") || !strings.Contains(got1, "// lead len 2\n") || !strings.Contains(got1, "lead: seq 64 _ 67 _ >> sawsynth") {
		t.Errorf("take 1 again:\n%s", got1)
	}
	if _, err := s.UseTake("lead", 9); err == nil {
		t.Error("a take that is not there was used")
	}
	// notes changed by hand since are none of the takes
	if _, now := Parse(strings.Replace(got, "lead: speed 2 >> seq 60 _ 62 _", "lead: seq 61", 1)).PlayedTakes("lead"); now != -1 {
		t.Errorf("notes of no take: now %d", now)
	}
	for _, bad := range []string{"tone: sin 440 >> mul 0.1", "hit: bd 0.2", "~quiet: seq 60 >> sawsynth 0.01 0.1"} {
		name := strings.TrimPrefix(bad[:strings.Index(bad, ":")], "~")
		if _, _, err := Parse(bad+"\n").AddTake(name, "seq 60", nil, 0); err == nil {
			t.Errorf("a take was written for %q", bad)
		}
	}
}

// A chord played into a take keeps all its notes: the chain has the first
// of each step, and each further note a ~chain with the chain's synth,
// added to the chain after its synth. Going between takes puts the
// voices in and takes them out, and a take with no chord leaves the line
// as it was but for its notes.
func TestAChordInATakeKeepsItsNotes(t *testing.T) {
	code := "// bpm 120\nlead: seq 60 _ 62 _ >> sawsynth 0.01 0.2 >> lpf 900.0 1.0 >> mul 0.3 // mine\n\nkick: seq 60 60 >> bd 0.2\n"
	chord, vel, _ := TakeSeq([]HandNote{{Beat: 0, Note: 60, Velocity: 100}, {Beat: 0.01, Note: 64, Velocity: 90}, {Beat: 0.02, Note: 67, Velocity: 80}, {Beat: 2, Note: 62, Velocity: 70}}, 1, 4)
	r, n, err := Parse(code).AddTake("lead", chord, vel, 0)
	got := apply(t, r, err)
	want := "// bpm 120\n// lead take 0: seq 60 _ 62 _\n" +
		"// lead take 1: seq 60 _ _ _ _ _ _ _ 62 _ _ _ _ _ _ _ | seq 64 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ | seq 67 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _\n// lead take 1 vel 100 70\n// lead vel 100 70\n" +
		"lead: seq 60 _ _ _ _ _ _ _ 62 _ _ _ _ _ _ _ >> sawsynth 0.01 0.2 >> add ~leadv2 >> add ~leadv3 >> lpf 900.0 1.0 >> mul 0.3 // mine\n" +
		"~leadv2: seq 64 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ >> sawsynth 0.01 0.2\n~leadv3: seq 67 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ >> sawsynth 0.01 0.2\n\nkick: seq 60 60 >> bd 0.2\n"
	if n != 1 || got != want {
		t.Fatalf("a chord take (%d):\n%s\nwant:\n%s", n, got, want)
	}
	if ms := Mistakes(got); len(ms) != 0 {
		t.Errorf("mistakes: %+v", ms)
	}
	s := Parse(got)
	if takes, now := s.PlayedTakes("lead"); len(takes) != 2 || now != 1 {
		t.Errorf("the chain plays take 1 of two: %+v, now %d", takes, now)
	}
	// a second take, of two voices: the third voice's chain goes
	two, vel, _ := TakeSeq([]HandNote{{Beat: 0, Note: 48, Velocity: 100}, {Beat: 0, Note: 55, Velocity: 100}}, 1, 4)
	r, n, err = s.AddTake("lead", two, vel, 0)
	got2 := apply(t, r, err)
	if n != 2 || strings.Contains(got2, "leadv3") || !strings.Contains(got2, ">> sawsynth 0.01 0.2 >> add ~leadv2 >> lpf 900.0 1.0 >> mul 0.3 // mine\n~leadv2: seq 55 _ ") || len(Mistakes(got2)) != 0 {
		t.Errorf("a take of two voices (%d):\n%s\n%v", n, got2, Mistakes(got2))
	}
	// back to the notes it had: the line as it was, and no voices
	s = Parse(got2)
	r, err = s.UseTake("lead", 0)
	back := apply(t, r, err)
	if !strings.Contains(back, "\nlead: seq 60 _ 62 _ >> sawsynth 0.01 0.2 >> lpf 900.0 1.0 >> mul 0.3 // mine\n\nkick:") || strings.Contains(back, "~leadv") {
		t.Errorf("take 0 again:\n%s", back)
	}
	if _, now := Parse(back).PlayedTakes("lead"); now != 0 {
		t.Errorf("the chain plays take 0: %d", now)
	}
	// and to the chord of three again
	r, err = Parse(back).UseTake("lead", 1)
	again := apply(t, r, err)
	if !strings.Contains(again, ">> add ~leadv2 >> add ~leadv3 >> lpf 900.0 1.0 >> mul 0.3 // mine\n~leadv2: seq 64 ") || !strings.Contains(again, "\n~leadv3: seq 67 ") || len(Mistakes(again)) != 0 {
		t.Errorf("take 1 again:\n%s\n%v", again, Mistakes(again))
	}
	if _, now := Parse(again).PlayedTakes("lead"); now != 1 {
		t.Errorf("the chain plays take 1: %d", now)
	}
}
