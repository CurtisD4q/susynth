package modwire

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// aSet is a text of about n bytes, with what a set may have in it.
func aSet(n int) string {
	return strings.Repeat("// \"swing\" 56 \\ é 𝄞\t<&>\r\nbass: seq 60 _ >> sawsynth 0.1 0.2\n", n/60+1)
}

// A question and an answer with long texts say what encoding/json has them
// say, whoever is on the other side.
func TestLongTextsCrossAsTheyAre(t *testing.T) {
	odd := []string{"", "short", aSet(300), aSet(5000), strings.Repeat("x", long), strings.Repeat("\x01\x7f\u2028", 400), strings.Repeat("\\", 1001) + "\"", "\x000", strings.Repeat("a", 900) + "\x00"}
	for i, a := range odd {
		b, c := odd[(i+1)%len(odd)], odd[(i+2)%len(odd)]
		q := Question{Ask: AskReady, Code: a, Into: b, Before: c, Take: a, Name: b, Effects: []string{"echo"}, Conduct: &Conduct{
			Asked: &lang.Asked{Set: b, Code: c, Before: lang.Readied{Made: true, Code: a, State: b}}, Tried: []lang.Tried{{Code: a}, {Code: b, Refused: c}},
			Readied: &lang.Readied{Code: c, State: a}, Was: &lang.Readied{Code: b, State: c}, Old: a, Plan: b, Said: c}}
		wire, err := json.Marshal(q)
		if err != nil {
			t.Fatal(err)
		}
		got, err := readQuestion(wire)
		if err != nil || !reflect.DeepEqual(got, q) {
			t.Errorf("%d: the question is read as another (%v)", i, err)
		}
		ans := Answer{Text: a, Names: []string{b}, Conducted: &Conducted{
			Ready: &lang.Ready{Try: a, Played: b, Readied: lang.Readied{Code: c, State: a}}, Readied: &lang.Readied{Code: b, State: c}, Parts: []string{a, b, c, ""}, Failed: c}}
		was := *ans.Conducted.Ready
		out, err := writeAnswer(ans)
		var back Answer
		if err != nil || json.Unmarshal(out, &back) != nil || !reflect.DeepEqual(back, ans) {
			t.Errorf("%d: the answer is read as another (%v)", i, err)
		}
		if !reflect.DeepEqual(was, *ans.Conducted.Ready) {
			t.Errorf("%d: the answer that was written is changed", i)
		}
	}
	// what is no character crosses as encoding/json has it
	bad := strings.Repeat("ab\xff", 300)
	out, _ := writeAnswer(Answer{Text: bad})
	want, _ := json.Marshal(Answer{Text: bad})
	var a, b Answer
	if json.Unmarshal(out, &a) != nil || json.Unmarshal(want, &b) != nil || a.Text != b.Text {
		t.Error("a text that is no characters is read as another")
	}
}

// fill gives every field of v, and of what is in it, a value of its own.
func fill(v reflect.Value, n *int) {
	*n++
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			fill(v.Field(i), n)
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 3, 3))
		for i := range v.Len() {
			fill(v.Index(i), n)
		}
	case reflect.String:
		v.SetString(strings.Repeat("é\"<", *n%4+1))
	case reflect.Int:
		v.SetInt(int64(*n))
	case reflect.Float64:
		v.SetFloat(float64(*n) / 7e9)
	default:
		panic(v.Kind())
	}
}

// Steps say what encoding/json has them say, every field of them.
func TestStepsCrossAsTheyAre(t *testing.T) {
	var parts []lang.PartSteps
	n := 0
	fill(reflect.ValueOf(&parts).Elem(), &n)
	parts = append(parts, lang.PartSteps{Part: "none"}, lang.PartSteps{Part: "empty", Steps: lang.Steps{Steps: []lang.Step{}}}, lang.PartSteps{Steps: lang.Steps{Steps: make([]lang.Step, 2)}})
	b, ok := writeSteps(parts)
	var got Answer
	if err := json.Unmarshal(b, &got); !ok || err != nil || !reflect.DeepEqual(got, Answer{Conducted: &Conducted{Steps: parts}}) {
		t.Errorf("%v: they are read as others: %s", err, b)
	}
	if out, err := writeAnswer(Answer{Conducted: &Conducted{Steps: parts}}); err != nil || string(out) != string(b) {
		t.Errorf("an answer of steps is written another way (%v)", err)
	}
	parts[0].Steps.Speed = math.Inf(1)
	if _, err := writeAnswer(Answer{Conducted: &Conducted{Steps: parts}}); err == nil {
		t.Error("a number without end is written")
	}
}

func FuzzReadQuestion(f *testing.F) {
	for _, q := range []string{`{"ask":"read","code":"` + strings.Repeat(`a\n\u003e\"`, 100) + `"}`, `{"ask":"read","code":"` + strings.Repeat("a", 600) + `\ud834\udd1e"}`,
		`{"ask":1}`, `{"` + strings.Repeat("k", 600) + `":"` + strings.Repeat("v", 600) + `"}`, `{"name":"` + strings.Repeat("n", 600) + `"}`, `{"code":"\u00000","take":"` + strings.Repeat("n", 600) + `"}`, `["`, `{"code":"` + strings.Repeat("n", 600) + "\n" + `"}`} {
		f.Add([]byte(q))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		var want Question
		wantErr := json.Unmarshal(b, &want)
		got, err := readQuestion(b)
		if (err == nil) != (wantErr == nil) || err == nil && !reflect.DeepEqual(got, want) {
			t.Errorf("%q is read as %+v (%v), and encoding/json has %+v (%v)", b, got, err, want, wantErr)
		}
	})
}

// What a module from before interface 1 answers is read as what it answers now: its
// names began with capitals.
func TestTheNamesFromBeforeAreRead(t *testing.T) {
	const was = `{"wire":1,"description":{"Name":"taps","Kind":"notes","CommentMark":"#","PartWord":"door","NotesWord":"knocks","MinTempo":20,"MaxTempo":400,"Words":[{"Text":"x","Group":"g"}]},` +
		`"reading":{"Parts":[{"Name":"a","First":1,"Last":2,"Heard":true}],"Mistakes":[{"Line":3,"From":1,"To":2,"Text":"no","Warning":true,"Absent":true}]},` +
		`"edits":[{"First":1,"Last":2,"Lines":["x"]}],"takes":[{"N":2,"Notes":"60","Line":4,"VelLine":5,"LenLine":6}]}`
	want := Answer{Wire: 1, Description: &lang.Description{Name: "taps", Kind: lang.Notes, CommentMark: "#", PartWord: "door", NotesWord: "knocks", MinTempo: 20, MaxTempo: 400, Words: []lang.Word{{Text: "x", Group: "g"}}},
		Reading: &lang.Reading{Parts: []lang.Part{{Name: "a", First: 1, Last: 2, Heard: true}}, Mistakes: []lang.Mistake{{Line: 3, From: 1, To: 2, Text: "no", Warning: true, Absent: true}}},
		Edits:   []lang.Edit{{First: 1, Last: 2, Lines: []string{"x"}}}, Takes: []lang.KeptTake{{N: 2, Notes: "60", Line: 4, VelLine: 5, LenLine: 6}}}
	var got Answer
	if err := json.Unmarshal([]byte(was), &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("read as %+v, %+v (%v)", got, got.Description, err)
	}
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var again Answer
	if err := json.Unmarshal(b, &again); err != nil || !reflect.DeepEqual(again, want) || strings.Contains(string(b), "CommentMark") {
		t.Errorf("as it is now it is %s (%v)", b, err)
	}
}
