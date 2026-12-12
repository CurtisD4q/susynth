package glicoljs

import (
	"strings"
	"testing"
	"time"
)

var samples = []string{"808bd", "808sd", "blip", "guitar", "sid", "tink"}

func TestRunsAsGlicolOrgDoes(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"o: sin 440", "o: sin 440"},
		// an expression: its value in its place
		{"o: sin ##Math.pow(2, (60-69)/12) * 440#", "o: sin 261.6255653005986"},
		{"o: sin ##220*2# >> mul ##1/10#", "o: sin 440 >> mul 0.1"},
		{"o: sin ##1e-7#", "o: sin 1e-7"},
		// with ; it is a function body: no return, no value
		{"o: sin 440 >> mul ##let a = 1; a#", "o: sin 440 >> mul "},
		{"o: sin 440 >> mul ##let a = 1; return a/2#", "o: sin 440 >> mul 0.5"},
		// it runs in comments too (an assignment's value is what it set), and a
		// value set there is read further down
		{"// ##window.mix=0.1#\no: sin 440 >> mul ##mix# >> add ##1-mix#", "// 0.1\no: sin 440 >> mul 0.1 >> add 0.9"},
		// one that fails is left out
		{"o: sin 440 >> mul ##nosuch()#", "o: sin 440 >> mul "},
		// a script that writes the code
		{"##\nvar s = \"\"\nfor (let i=0; i<2; i++) { s += `t${i}: sin ${(i+1)*100}\\n` }\nreturn s\n#",
			"t0: sin 100\nt1: sin 200\n"},
		// ## with no closing # is not JavaScript yet: left for Glicol to refuse
		{"o: sin ##440", "o: sin ##440"},
	} {
		if got := Run(c.in, samples).Code; got != c.want {
			t.Errorf("%q:\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}

// glicol.org's "mix js 2", as written: ten random sine waves.
func TestMixJS2(t *testing.T) {
	code := "##\n// generate 10 random sine wave oscillators\nvar s = \"\"\nfor (let i=0; i<10; i++) {\n    s += `track${i}: sin ${Math.random()*1000+200}\n    >> mul ${Math.random()/100};\\n`\n}\nconsole.log(s)\nreturn s\n#"
	r := Run(code, samples)
	if n := strings.Count(r.Code, ">> mul"); n != 10 {
		t.Fatalf("%d chains:\n%s", n, r.Code)
	}
	if !strings.HasPrefix(r.Code, "track0: sin ") || strings.Contains(r.Code, "#") {
		t.Fatalf("%q", r.Code)
	}
	if again := Run(code, samples).Code; again == r.Code {
		t.Error("the same random numbers twice: each run is fresh, as on glicol.org")
	}
}

func TestSetBPM(t *testing.T) {
	r := Run("// ##setBPM(66)#\no: sin 440", samples)
	if r.BPM != 66 || !strings.HasSuffix(r.Code, "\n// bpm 66\n") || !strings.HasPrefix(r.Code, "// \no: sin 440") {
		t.Fatalf("%v %q", r.BPM, r.Code)
	}
	if r := Run("##setBPM('fast')#\no: sin 440", samples); r.BPM != 0 || len(r.Notes) == 0 || !r.Notes[0].Warn {
		t.Fatalf("%+v", r)
	}
	if r := Run("##setBPM(90)#\n##setBPM(100)#", samples); r.BPM != 100 {
		t.Fatalf("%v", r.BPM)
	}
}

func TestPickSample(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`sp \##s(0)#`, `sp \808bd`},
		{`sp \##s(8)#`, `sp \blip`}, // wraps round, as % does: 8 % 6
		{`sp \##s("gui")#`, `sp \guitar`},
		{`sp \##s("i", "d")#`, `sp \sid`},
		{`sp \##s("nosuch")#`, `sp \`},
	} {
		if got := Run(c.in, samples).Code; got != c.want {
			t.Errorf("%s: %q, want %q", c.in, got, c.want)
		}
	}
	for range 20 {
		got := strings.TrimPrefix(Run(`\##s()#`, samples).Code, `\`)
		ok := false
		for _, s := range samples {
			ok = ok || s == got
		}
		if !ok {
			t.Fatalf("s() gave %q", got)
		}
		r := strings.TrimPrefix(Run(`\##s(2, 3)#`, samples).Code, `\`)
		if r != "blip" && r != "guitar" {
			t.Fatalf("s(2, 3) gave %q", r)
		}
	}
}

func TestWarnsWithTheLine(t *testing.T) {
	r := Run("o: sin 440\n\np: sin ##nosuch#", samples)
	if len(r.Notes) != 1 || !r.Notes[0].Warn || r.Notes[0].Line != 3 || !strings.Contains(r.Notes[0].Text, "nosuch") {
		t.Fatalf("%+v", r.Notes)
	}
}

func TestALoopIsStopped(t *testing.T) {
	start := time.Now()
	r := Run("o: sin ##while(true){};#\np: sin ##440#", samples)
	if took := time.Since(start); took > Limit+2*time.Second {
		t.Fatalf("took %v", took)
	}
	if len(r.Notes) == 0 || !strings.Contains(r.Notes[0].Text, "stopped") {
		t.Fatalf("%+v", r.Notes)
	}
}

// The JavaScript makes code and nothing else.
func TestNoWayOut(t *testing.T) {
	for _, js := range []string{"require('fs')", "fetch('https://example.com')", "process.exit(1)", "new XMLHttpRequest()"} {
		if got := Run("o: ##"+js+"#", samples).Code; got != "o: " {
			t.Errorf("%s gave %q", js, got)
		}
	}
}
