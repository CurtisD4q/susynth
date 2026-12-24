package glicolrun

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/lang"
)

// cache is where the compiled engine is kept between the tests.
var cache = filepath.Join(os.TempDir(), "susynth-glicol-test-cache")

func opts() lang.Options {
	return lang.Options{Version: glicol.DefaultVersion, SampleRate: 44100, CacheDir: cache}
}

// Glicol plays as the interface's Player does: each heard chain's sound,
// and its notes with the drum each strikes.
func TestThePlayerPlays(t *testing.T) {
	p, err := Start(opts(), 120, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var (
		_ lang.HandPlayer = p
		_ lang.Sender     = p
		_ lang.Restarter  = p
	)
	if have, busy := p.Engines(); have != 2 || busy != 0 {
		t.Errorf("engines %d, busy %d", have, busy)
	}
	code := "lead: seq 60 62 >> sawsynth 0.01 0.1 >> mul 0.2\nkick: seq 60 _ >> bd 0.1"
	if err := p.SetTempo(120); err != nil {
		t.Fatal(err)
	}
	if err := p.Update(code); err != nil {
		t.Fatal(err)
	}
	var parts []string
	loud, notes, drums := false, 0, 0
	for i := 0; i < 200; i++ { // about a second
		b, err := p.Render(256)
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts[:0], b.Parts...)
		for _, s := range b.Sound {
			for _, v := range s {
				loud = loud || v > 0.01 || v < -0.01
			}
		}
		for _, n := range b.Notes {
			notes++
			if n.Part == "kick" && n.Drum != "" {
				drums++
			}
		}
	}
	if len(parts) != 2 || !loud || notes < 3 || drums == 0 {
		t.Errorf("parts %v, loud %v, %d notes, %d of them a drum", parts, loud, notes, drums)
	}
	if err := p.Send("lead", 2, 0, 0.1); err != nil {
		t.Errorf("a number sent to lead's mul: %v", err)
	}
	if err := p.Restart(); err != nil {
		t.Error(err)
	}
}

// The trial Glicol takes code first: what it refuses is said in plain
// words with its line, and it goes on trying after.
func TestTheTrialSaysWhatGlicolRefuses(t *testing.T) {
	tr, err := StartTrial(opts(), 120)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	if err := tr.Try("o: sin 440 >> mul 0.1", true, nil); err != nil {
		t.Fatalf("good code: %v", err)
	}
	bad := "o: sin 440\n  >> nosuchnode 1"
	err = tr.Try(bad, true, nil)
	line, _, _, refused := Refused(err)
	if err == nil || !refused || line != 2 {
		t.Fatalf("bad code: %v (refused %v, line %d)", err, refused, line)
	}
	if at, text, ok := Explain(bad, err); !ok || at != 2 || strings.TrimSpace(text) == "" {
		t.Errorf("explained: line %d, %q, %v", at, text, ok)
	}
	if _, _, ok := Explain(bad, os.ErrClosed); ok {
		t.Error("an error that is no refusal is explained as one")
	}
	given := 0
	err = tr.Try("o: sin 440 >> mul 0.1", false, func(has map[string]bool, add AddSample) error {
		given++
		has["x"] = true
		return nil
	})
	if err != nil || given != 1 {
		t.Errorf("after a refusal: %v, asked for samples %d times", err, given)
	}
	var none *Trial
	if err := none.Try("o: sin 440", false, nil); err == nil {
		t.Error("no trial Glicol, and code is taken")
	}
	none.Close()
}
