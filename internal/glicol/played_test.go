package glicol

import (
	"strings"
	"testing"
)

func TestWhatIsPlayedIsWrittenAsATake(t *testing.T) {
	// each note on its nearest sixteenth; one played just before the end is the first step
	notes := []HandNote{{0.02, 60, 100}, {0.98, 64, 80}, {1.6, 67, 127}, {3.95, 72, 50}, {1.01, 65, 90}}
	seq, vel, lost := TakeSeq(notes, 1)
	if seq != "seq 72 _ _ _ 65 _ 67 _ _ _ _ _ _ _ _ _" || lost != 2 || len(vel) != 3 || vel[0] != 50 || vel[1] != 90 || vel[2] != 127 {
		t.Errorf("one bar: %q %v, %d lost", seq, vel, lost)
	}
	seq, vel, lost = TakeSeq(notes, 2)
	if !strings.HasPrefix(seq, "speed 0.5 >> seq 60 _ _ _ 65 _ 67 _ _ _ _ _ _ _ _ _ 72 _ ") || strings.Count(seq, " ") != 3+32 || lost != 1 || len(vel) != 4 {
		t.Errorf("two bars: %q %v, %d lost", seq, vel, lost)
	}
	for beats, want := range map[float64]int{0.5: 1, 4: 1, 4.1: 1, 4.5: 2, 8: 2, 9: 4, 17: 8, 100: 8} {
		if got := TakeBars(beats); got != want {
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
