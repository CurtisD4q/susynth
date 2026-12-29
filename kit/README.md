# The kit

What a language for susynth is built with. A language lives in a repository of its own,
imports these packages, and is built into a WebAssembly file that susynth runs, shut in, as
a module. The rest of susynth is `internal` and is not for a language to use.

| Package | What it is |
| --- | --- |
| `kit/lang` | what susynth asks of a language: a `Reader` reads a set's text, a `Checker` says more of what is wrong in it, a `PartWriter` writes notes as code; and the abilities a language may have beyond those (`abilities.go`) |
| `kit/lang/langtest` | tests every language must pass (`langtest.Check`, and `langtest.CheckNotes` for one that gives notes ahead of time), and a toy language |
| `kit/score` | the notes of a part, and the lines of a song that are the same in every language |
| `kit/music` | notes, scales and chords by name |
| `kit/plan` | a plan of a song in words, read into what a language writes a set from |
| `kit/voice` | the grammar of the two instruments susynth makes itself (`plays voice ah oo`, `plays tone bell`) and the figures of the singer's vowels, for a language to read such a line and to write the singer in its own words |
| `kit/songmodel` | the song a set's comments make, the same in every language (sections, mix, plug-ins, takes), and a change to a set as edits of its lines (`Rewrite`) |
| `kit/modguest` | makes a reader a module: `modguest.Serve(reader)` |
| `kit/modwire` | the questions and answers that cross between susynth and a module, as JSON |
| `kit/beside` | how susynth and a program that runs beside it hand a block of sound over and back in time: the plug-in host uses it, and a module's helper will |
| `kit/fpu` | has the thread that makes sound treat numbers too small to matter as zero, as susynth's own does |
| `kit/fx` | what the engine asks of an effect, and of where effects come from |
| `kit/fxhelp` | what an effects helper is built with: a program beside susynth that makes the sound of a module's effects (`fxhelp.Serve(source, os.Stdin, os.Stdout)`) |
| `kit/langhelp` | what a language is built with that a module runs in its helper, beside susynth and not inside it (`langhelp.Serve(open, os.Stdin, os.Stdout)`), and susynth's end of the same lines. Shutting a set in is then the helper's to do: `docs/modules.md`, *A language in a helper* |
| `kit/voicehelp` | what the voices of a language are built with, that sound its notes in the module's helper (`voicehelp.Serve(source, os.Stdin, os.Stdout)`), and susynth's end of the same talk. `docs/voices.md` has all that such a helper must answer |
| `kit/audiotest` | measures sound for tests: how clean a tone is, how much it distorts or aliases, whether a change clicks, how a reverb decays, how a filter responds |

`kit/example/knock` is a whole language in one file. `kit/example/rounds` is a small one that
also plays: it gives notes, ahead of time (below), and `kit/example/rounds/voices` is what can sound
them.

## A language in four steps

1. In a repository of your own: `go mod init`, then `go get github.com/CurtisD4q/susynth@main`
   (with `@main` until a release holds the kit: the releases before it are not at this address).
2. Write a type with `Describe` and `Read` (a `lang.Reader`), and a `main` package that
   serves it: `func init() { modguest.Serve(myReader{}) }` and an empty `func main() {}`.
3. Build it: `GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o reader.wasm .`
4. Beside it, write a `module.json` (susynth's README, *Modules*, shows one), then
   `susynth modules add FOLDER` and `susynth modules check NAME SET`.

## What is not here yet

- The engine of a language that makes its own sound, as Glicol does: nothing in the kit builds one.
- A `reader` that gives notes is read, and not played: only a language that runs in its module's
  helper is (`kit/langhelp`). susynth's voices and samples play its notes, or voices of the module's
  own (`kit/voicehelp`).

## A language that gives notes

A language may make no sound, and give notes for susynth's voices to play. Then it is a
`lang.NotePlayer` (`kit/lang/ahead.go`), an ability of its reader like those below, and is asked
four things:

| Asked | With | Gives |
| --- | --- | --- |
| `Run` | a set, and the time it is heard from | its mistakes. With one that is not a warning, what plays goes on |
| `Until` | a time, and how many events at most | what plays before then and was not given yet, and the time that is complete up to |
| `Came` | a cue, a key or a knob that came in, and when | nothing |
| `Stop` | a time, and a part or all of them | nothing |

- **The language has no clock and never waits.** susynth keeps the time and asks a little ahead of
  it. Times are seconds from the start of the set.
- **The same set gives the same notes, to the last bit,** however it is asked for: in one piece or
  a thousand, each asked once or ten times, all at once or a few at a time. So work each time out
  from the set, and never from how far a question asked.
- **What was asked for is settled.** What is told of a time already asked for happens at the
  furthest time asked for. What is told of a time to come waits for it.
- **An answer may stop short,** when there are more events than were asked for or much to work out.
  Its `UpTo` says how far it got, and the same question again goes on from there.

`langtest.CheckNotes` holds a language to this, by some fifteen thousand questions for each song. In
Go it is given the language itself:

```go
langtest.CheckNotes(t, func() (lang.Reader, error) { return mylanguage.New(), nil },
	langtest.Song{Code: "…", Change: "…", Wrong: "…", Came: []lang.Came{…}})
```

A module written in something else is asked through its `reader.wasm`. Open it with a WebAssembly
runtime, write `call`, which hands `susynth_call` the bytes of a question and gives back those of
the answer, and give `CheckNotes` a function that returns
`modwire.Asked{Ask: modwire.Asker(call)}`, from a new instance each time.
`kit/modwire/ahead.go` shows the questions as they cross.

## Abilities

Beyond reading, a language answers what it can. Each ability is an interface in
`kit/lang/abilities.go`, and a reader that has its methods is asked them; one without is not,
and susynth then offers a person only what the language can do.

| Ability | What it is |
| --- | --- |
| `lang.Catalog` | what the language has to show, with an example of each |
| `lang.Shelf` | its presets |
| `lang.FXNamer` | the effects its sets may name |
| `lang.SiteWriter` | a set written for the language's own site |
| `lang.Varier` | a part that plays otherwise on every Nth bar |
| `lang.Stepper` | a part's notes as steps a grid shows and changes |
| `lang.NoteWriter` | notes typed, slid and transposed in the code |
| `lang.TakeKeeper` | what is played by hand written as a part's notes, and the takes kept |
| `lang.PartMover` | a part taken out whole, or put into another set |
| `lang.Soloist` | a set as one of its sections alone |
| `lang.Starter` | the sets it comes with, which susynth puts into a new sets folder |
| `lang.DrumNamer` | which of its engine's voices are drums, and what each is called: given once, as data, and used for every note |
| `lang.PlanDrummer` | the drums it has of its own for the plain words of a plan (kick, snare, closed hat), and where to get other sounds. A word it has none for is refused, unless the person has a sample by that name |
| `lang.SetWriter` | a whole set, or a part, written from a plan (given as it is written: `kit/plan` reads it) or from a song of notes |
| `lang.SetTeller` | what it says of a set's parts beyond their names: why one is missing, its own words for one, whether a key fits |
| `lang.Conductor` | how a set is made ready for its engine: the code the engine is given, in a section and a key, its steps, its samples, how it is shared among engines. A step that must be tried on an engine is asked for, and the question asked again with what the engine said |
| `lang.Turner` | the parts of a set that is mixed out begun part-way through what they play, so that a loop longer than a bar goes on from where it was |
| `lang.Expander` | what a set carries that is run before it is read (Glicol's JavaScript). A module may keep it in a file of its own (the role `expander`), loaded only for a set that has any |
| `lang.NotePlayer` | the notes of a set, ahead of time (above) |
| `lang.Exampler` | lines of its own code for where susynth explains itself: an empty pane, the guide |

An ability is asked about a set by its text, and gives a change back as line edits
(`lang.Edit`), numbered as that text has its lines.
Nothing is declared: `modguest.Serve` finds what the reader answers,
and susynth asks a language for an ability with `lang.As[lang.Catalog](language)`.

These packages can still change: the kit has no version of its own yet. A reader says the
form of questions it answers (`modwire.Wire`), and susynth refuses one that answers in
another, so a reader built against an older kit is refused and not misread.
