package roll

import "strings"

// taste is what chance is like in a style of song: what it may touch, how
// often, and in what way. A thing a style has at 0 is never rolled for it.
type taste struct {
	odds map[string]float64 // by aspect: how likely it is to be the one, against the others
	many []int              // how many chords a progression has
	ext  []int              // how thick they are: 3 notes, 4 or 5
	rest float64            // how likely a chord is to stay two bars
	turn []string           // the chords from outside the key it leans to
	bars []int              // the lengths of a section that is not square
	drop []float64          // beats everything stops for
	bpm  [2]float64         // the tempos most of its songs are at; 0: not known
}

// The aspects of a song that chance can touch.
const (
	home     = "key"      // the note the song is home on, not its scale; always tried
	speed    = "tempo"    // a little faster or slower
	chords   = "chords"   // a section's progression
	turn     = "turn"     // one chord from outside the key
	pace     = "pace"     // chords that do not change every bar
	order    = "order"    // the sections' order
	length   = "length"   // a section that is not 8 bars or 16
	pause    = "break"    // a stretch with almost everyone gone
	drop     = "drop"     // everything stops before a section
	late     = "late"     // a part comes in partway
	contrast = "contrast" // a section far quieter than the rest
	ending   = "ending"   // how it stops
)

var aspects = []string{home, speed, chords, turn, pace, order, length, pause, drop, late, contrast, ending}

func with(base map[string]float64, change map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range change {
		out[k] = v
	}
	return out
}

var even = map[string]float64{speed: 1.4, chords: 1.4, turn: 1, pace: 1, order: 1, length: .7, pause: 1, drop: 1, late: 1, contrast: .7, ending: .8}

// The chords from outside a key, by name (outside in chords.go).
var tastes = map[string]taste{
	"":          {even, []int{3, 4, 4, 5}, []int{3, 4}, .2, []string{"bVII", "iv", "V", "bVI"}, []int{6, 10, 12}, []float64{1, 2}, [2]float64{}},
	"drill":     {with(even, map[string]float64{length: .3, drop: 1.8, late: 1.3, pause: .7}), []int{2, 3, 4}, []int{3, 3, 4}, .35, []string{"bII", "V"}, []int{12}, []float64{1, 1, 2}, [2]float64{138, 146}},
	"trap":      {with(even, map[string]float64{length: .4, drop: 1.6}), []int{2, 3, 4}, []int{3, 3, 4}, .35, []string{"bII", "V"}, []int{12, 6}, []float64{1, 2, 3}, [2]float64{130, 160}},
	"boombap":   {with(even, map[string]float64{pace: 1.4, drop: 1.4, contrast: .3}), []int{2, 3, 4}, []int{4, 5}, .3, []string{"IV", "bII", "bVI"}, []int{12, 6}, []float64{1, 2}, [2]float64{82, 96}},
	"lofi":      {with(even, map[string]float64{turn: 1.6, drop: .5, ending: 1.2}), []int{3, 4, 4, 6}, []int{4, 5, 5}, .2, []string{"iv", "bVII", "II", "bIII"}, []int{6, 10}, []float64{1, 2}, [2]float64{68, 90}},
	"house":     {with(even, map[string]float64{length: 0, order: .5, late: 1.8, pause: 1.6, contrast: .4}), []int{2, 4, 4}, []int{4, 5}, .4, []string{"iv", "bVII", "IV"}, []int{24}, []float64{1, 2, 4}, [2]float64{118, 128}},
	"garage":    {with(even, map[string]float64{length: .1, drop: 1.5, turn: 1.3}), []int{2, 4}, []int{4, 5}, .25, []string{"iv", "bII", "bVI"}, []int{12}, []float64{1, 1.5, 2}, [2]float64{128, 136}},
	"techno":    {with(even, map[string]float64{chords: .3, turn: .5, pace: .3, length: .1, late: 2, pause: 1.6, drop: 1.4}), []int{1, 2}, []int{3}, .6, []string{"bII"}, []int{24}, []float64{1, 2, 4}, [2]float64{126, 140}},
	"dnb":       {with(even, map[string]float64{length: .2, drop: 1.7, pause: 1.5, contrast: 1.2}), []int{2, 4}, []int{3, 4, 5}, .4, []string{"bII", "IV", "bVI"}, []int{12, 24}, []float64{1, 2, 4}, [2]float64{170, 178}},
	"halftime":  {with(even, map[string]float64{drop: 1.7, contrast: 1.1}), []int{2, 3, 4}, []int{3, 4}, .4, []string{"bII", "V"}, []int{12, 6}, []float64{1, 2, 3}, [2]float64{130, 172}},
	"funk":      {with(even, map[string]float64{chords: 1, drop: 1.8, contrast: .3}), []int{1, 2, 4}, []int{4, 5}, .4, []string{"IV", "bVII", "bIII"}, []int{6, 12}, []float64{1, 2, 3}, [2]float64{96, 118}},
	"afrobeats": {with(even, map[string]float64{length: .3, late: 1.6}), []int{3, 4, 4}, []int{3, 4}, .2, []string{"bVII", "iv", "IV"}, []int{12}, []float64{1, 2}, [2]float64{98, 112}},
	"reggaeton": {with(even, map[string]float64{length: .3, drop: 1.6}), []int{4, 4, 3}, []int{3, 4}, .15, []string{"V", "bII"}, []int{12}, []float64{1, 2}, [2]float64{88, 100}},
	"rock":      {with(even, map[string]float64{length: 1, contrast: 1.4, turn: 1.3}), []int{3, 4, 4, 5}, []int{3}, .2, []string{"bVII", "bVI", "bIII", "IV"}, []int{6, 7, 10}, []float64{1, 2}, [2]float64{105, 150}},
	"ambient":   {with(even, map[string]float64{drop: 0, pace: 1.8, length: 1.6, late: 1.5, contrast: 1.2}), []int{2, 3, 5}, []int{4, 5}, .8, []string{"bVII", "II", "bVI", "iv"}, []int{7, 10, 12, 14}, []float64{4}, [2]float64{60, 90}},
}

// near are the styles whose taste another shares.
var near = map[string]string{"pop": "", "hiphop": "boombap", "rnb": "lofi", "phonk": "trap", "dubstep": "halftime", "grime": "drill",
	"trance": "house", "disco": "house", "jungle": "dnb", "metal": "rock", "punk": "rock", "indie": "rock", "jazz": "lofi", "soul": "lofi",
	"synthwave": "house", "electro": "techno", "drone": "ambient", "cinematic": "ambient", "dancehall": "afrobeats", "amapiano": "house"}

// tasteOf is a style's; one it does not know has the even one. known says
// which was used.
func tasteOf(style string) (t taste, known string) {
	w := strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(style))
	for _, name := range append([]string{strings.ReplaceAll(w, " ", "")}, strings.Fields(w)...) {
		if n, ok := near[name]; ok {
			t := tastes[n]
			t.bpm = [2]float64{} // its chords, and not its speed
			return t, name
		}
		if t, ok := tastes[name]; ok && name != "" {
			return t, name
		}
	}
	return tastes[""], ""
}

// StyleIn is the style of ours that words name, or are near to; "" where
// they name none.
func StyleIn(words string) string {
	w := strings.Fields(strings.NewReplacer("-", "", "_", "", ",", " ", ".", " ", "&", "and", "'", "").Replace(strings.ToLower(words)))
	for n := min(3, len(w)); n > 0; n-- { // drum and bass, hip hop
		for i := 0; i+n <= len(w); i++ {
			one := strings.Join(w[i:i+n], "")
			if one == "drumandbass" || one == "drumnbass" {
				one = "dnb"
			}
			if to := near[one]; to != "" {
				return to
			}
			if _, ok := tastes[one]; ok && one != "" {
				return one
			}
		}
	}
	return ""
}
