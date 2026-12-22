package synth

import (
	"math"
	"testing"
)

func TestParseVoice(t *testing.T) {
	v, err := ParseVoice("ah oo E alto choir")
	if err != nil || len(v.Vowels) != 3 || v.Vowels[2] != 1 || v.Kind != 1 || !v.Choir {
		t.Fatalf("%+v %v", v, err)
	}
	if v, _ := ParseVoice(""); len(v.Vowels) != 1 || v.Kind != -1 {
		t.Errorf("no words is ah, by pitch: %+v", v)
	}
	if _, err := ParseVoice("ah wibble"); err == nil {
		t.Error("an unknown word should be refused")
	}
}

// A held note goes round its turn with no seam, at the note asked for,
// and its vowels take turns across notes.
func TestVoiceSings(t *testing.T) {
	z, _, err := VoiceSFZ("ah ee tenor")
	if err != nil {
		t.Fatal(err)
	}
	notes := []SFZNote{z.Play(58, 0.8, 0.5)[0], z.Play(58, 0.8, 0.5)[0], z.Play(58, 0.8, 0.5)[0]}
	if notes[0].Word == notes[1].Word || notes[0].Word != notes[2].Word {
		t.Errorf("vowels should take turns, one a note: %v", notes)
	}
	name, idx := split(notes[0].Word)
	s := lookupSample(name, idx)
	if s == nil || len(s.Data) == 0 {
		t.Fatal("nothing sung")
	}
	n := notes[0]
	a, b := int(n.LoopA*float64(len(s.Data))+0.5), int(n.LoopB*float64(len(s.Data))+0.5)
	// the seam: the frames either side of b, followed round to a
	var jump, step float64
	for i := 1; i < 64; i++ {
		jump = math.Max(jump, math.Abs(float64(s.Data[a+i]-s.Data[b+i])))
		step = math.Max(step, math.Abs(float64(s.Data[a+i]-s.Data[a+i-1])))
	}
	if jump > step/20 {
		t.Errorf("the turn has a seam: %g against steps of %g", jump, step)
	}
	// its pitch: the turn's length over its cycles, with the speed it plays at
	p := planVoice(440*math.Pow(2, float64(58-69)/12), 5.4)
	got := p.f0 * n.Speed
	if want := 440 * math.Pow(2, float64(58-69)/12); math.Abs(1200*math.Log2(got/want)) > 0.5 {
		t.Errorf("sings %g Hz for %g", got, want)
	}
}

// The vowel effect's voice picks the voice's own formants: the bass's ah
// (first formant 600 Hz) and not, as it did, the soprano's oo (325 Hz).
func TestVowelEffectVoice(t *testing.T) {
	level := func(o map[string]float64, hz float64) float64 {
		f := NewFX("vowel", 48000, o)
		in := make([]float32, 2*48000)
		for i := 0; i < len(in); i += 2 { // a 100 Hz saw, both sides
			x := float32(2*math.Mod(float64(i/2)*100/48000, 1) - 1)
			in[i], in[i+1] = x, x
		}
		out := make([]float32, len(in))
		f.Process(out, in)
		var re, im float64
		for i := 24000; i < 48000; i++ {
			w := 2 * math.Pi * hz * float64(i) / 48000
			re += float64(out[2*i]) * math.Cos(w)
			im += float64(out[2*i]) * math.Sin(w)
		}
		return math.Hypot(re, im)
	}
	bass := map[string]float64{"voice": 4, "vowel_sound": 1}
	if a, b := level(bass, 600), level(bass, 300); a < b {
		t.Errorf("bass ah: 600 Hz %g should be over 300 Hz %g", a, b)
	}
}

// Two chains with the same words each start from the first vowel.
func TestVoiceOwnTurn(t *testing.T) {
	z, _, err := VoiceSFZ("ah ee oh alto")
	if err != nil {
		t.Fatal(err)
	}
	a, b := z.Own(), z.Own()
	first := a.Play(64, 0.8, 0.5)[0].Word
	a.Play(64, 0.8, 0.5)
	if got := b.Play(64, 0.8, 0.5)[0].Word; got != first {
		t.Errorf("the second chain starts at %s, not %s", got, first)
	}
}

// Each singer of a choir is as far out as its cents say, once.
func TestChoirCents(t *testing.T) {
	z, _, err := VoiceSFZ("ah choir")
	if err != nil {
		t.Fatal(err)
	}
	f := 440 * math.Pow(2, (60.0-69)/12)
	for i, n := range z.Play(60, 0.8, 0.5) {
		l := choirLayers[i]
		sung := planVoice(f*math.Pow(2, l.cents/1200), l.vib).f0 * n.Speed
		if got := 1200 * math.Log2(sung/f); math.Abs(got-l.cents) > 0.01 {
			t.Errorf("singer %d is %.2f cents out, not %g", i, got, l.cents)
		}
	}
}

// A note that names its word sings it, and the turns of the others go on
// as if it had not been.
func TestPlayWord(t *testing.T) {
	z, _, err := VoiceSFZ("ah ee oh tenor")
	if err != nil {
		t.Fatal(err)
	}
	z = z.Own()
	word := func(w string) string { return z.PlayWord(52, 0.8, 0.5, w)[0].Word }
	ah, oh := word("ah"), word("oh")
	if ah == oh || word("ah") != ah || word("O") != oh {
		t.Error("each word should be its own vowel")
	}
	if word("") != ah || word("") == ah {
		t.Error("the turns should begin at the first vowel, untouched by the words")
	}
	if got := VoiceWords("voice ah choir", []string{"oo", "ee", "oo"}); got != "voice choir oo ee" {
		t.Error(got)
	}
}

// A sample begins off its pitch by Bend, and is on it after Glide.
func TestSampleBends(t *testing.T) {
	z, _, err := VoiceSFZ("ah tenor")
	if err != nil {
		t.Fatal(err)
	}
	n := z.Play(58, 0.8, 0.5)[0]
	PreloadSample(n.Word)
	read := func(bend float64) (early, late float64) {
		v, err := New(n.Word, PlayRate, 0, 0, Params{Gain: 1, Speed: n.Speed, LoopA: n.LoopA, LoopB: n.LoopB, Held: 2, Bend: bend, Glide: 0.5}, 0)
		if err != nil {
			t.Fatal(err)
		}
		at := func(k int) float64 {
			from := v.pos
			for range k {
				v.sample()
				v.t++
			}
			return v.pos - from
		}
		early = at(2400)
		at(24000)
		return early, at(1000)
	}
	e0, l0 := read(0)
	e, l := read(-12)
	if e/e0 < 0.5 || e/e0 > 0.56 || math.Abs(l/l0-1) > 1e-6 {
		t.Errorf("at first %g of its speed (half, rising), then %g", e/e0, l/l0)
	}
}
