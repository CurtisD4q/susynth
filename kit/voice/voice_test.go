package voice

import "testing"

func TestTheLinesAreRead(t *testing.T) {
	v, err := Parse("ah oo tenor choir")
	if err != nil || len(v.Vowels) != 2 || v.Vowels[1] != 4 || v.Kind != 3 || !v.Choir {
		t.Errorf("a voice line: %+v, %v", v, err)
	}
	if _, err := Parse("zz"); err == nil {
		t.Error("a word that is no vowel was read")
	}
	tone, err := ParseTone("bell attack 2")
	if err != nil || tone.Wave != "bell" || tone.Decay != 3 || tone.Attack != 0.002 {
		t.Errorf("a tone line: %+v, %v", tone, err)
	}
	if !IsVowel("OO") || Vowel("ee") != 2 || VowelName(4) != "oo" || Kind(-1, 40) != 4 || Kind(2, 40) != 2 {
		t.Error("the vowels and the voices are not as they were")
	}
	if f := Formants(0, 4, []int{48}); len(f) != 3 || f[0].Hz != 600 {
		t.Errorf("a bass's ah: %v", f)
	}
	if c := ChoirCents(); len(c) != 4 || c[0] != -7 {
		t.Errorf("a choir: %v", c)
	}
}
