package langtest

import "github.com/CurtisD4q/susynth/kit/lang"

// Rounds are songs in kit/example/rounds, for CheckNotes: what holds that
// language to it, in Go and as a module, and what a language of one's own
// may take its songs from.
var Rounds = []Song{
	{Name: "one round", Code: "lead:\n  play 60\n  rest 1", Seconds: 4},
	{
		Name: "two and a change",
		Code: `# two rounds
tempo 97

lead:
  pick 60 64 67 71 for 0.5 level 0.8 cutoff 80
  rest 0.33

  # a rest that no number of pieces divides
kick:
  hit bd
  rest 1
  pick 36 38
  rest 0.7
`,
		Change: `tempo 131
kick:
  hit bd
  rest 0.5
lead:
  pick 72 74 76 on piano
  rest 0.21
  say again
hat:
  hit hh level 0.3
  rest 0.25
`,
		Wrong: "lead:\n  play sixty\n  rest 1",
	},
	{
		Name: "what comes in",
		Code: `tempo 120
answer:
  hear go
  play it for 2
  rest 0.1
  play 60
keys:
  hear key
  play it
knob:
  hear knob
  play it level 0.5
beat:
  hit bd
  rest 0.5
  say boom
`,
		Change: "answer:\n  hear stop\n  play it\nkeys:\n  hear key\n  play it\n  play 40\nbeat:\n  hit sn\n  rest 1",
		Wrong:  "beat:\n  hit bd",
		Came: []lang.Came{
			{At: 0.5, Kind: lang.CameCue, Name: "go", Values: []lang.Value{{Number: 64}, {Text: "loud"}}}, // as a beat falls
			{At: 0.51, Kind: lang.CameCue, Name: "go", Values: []lang.Value{{Number: 65}}},                // not heard: it rests
			{At: 1.2345, Kind: lang.CameNote, Name: "keyboard", Channel: 1, Number: 72, Level: 0.7},
			{At: 1.4, Kind: lang.CameNote, Name: "keyboard", Channel: 1, Number: 72}, // let go
			{At: 2, Kind: lang.CameControl, Name: "keyboard", Channel: 1, Number: 7, Level: 0.4},
			{At: 2, Kind: lang.CameCue, Name: "go", Values: []lang.Value{{Number: 67}}},
			{At: 2, Kind: "a kind to come"},
			{At: 3.9, Kind: lang.CameCue, Name: "stop", Values: []lang.Value{{Number: 300}}},
			{At: 7.77, Kind: lang.CameCue, Name: "stop", Values: []lang.Value{{Number: 300}}}, // no note's number
			{At: 8, Kind: lang.CameNote, Number: 50, Level: 1},
		},
	},
	{
		Name: "effects and changes",
		Code: `tempo 120
lead:
  through tremble depth 0.5 rate 4
  play 60 for 2
  rest 0.5
  turn level 0.2 level_slide 0.5
  turn it all depth 0
  rest 0.5
  dry
  play 62
  rest 0.25
kick:
  turn level 1
  hit bd
  through echo time 0.25
  rest 1
`,
		Change: "kick:\n  through hall\n  hit bd\n  rest 0.75\n  through echo\n  hit bd\n  rest 0.25",
		Wrong:  "lead:\n  through",
	},
	{Name: "a great many", Code: "tempo 300\nflood:\n  pick 60 61 62\n  rest 0.004", Seconds: 1},
}
