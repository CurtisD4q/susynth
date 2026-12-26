# The kit

What a language for susynth is built with. A language lives in a repository of its own,
imports these packages, and is built into a WebAssembly file that susynth runs, shut in, as
a module. The rest of susynth is `internal` and is not for a language to use.

| Package | What it is |
| --- | --- |
| `kit/lang` | what susynth asks of a language: a `Reader` reads a set's text, a `Checker` says more of what is wrong in it, a `PartWriter` writes notes as code; and the abilities a language may have beyond those (`abilities.go`) |
| `kit/lang/langtest` | tests every language must pass (`langtest.Check`), and a toy language |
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
| `kit/audiotest` | measures sound for tests: how clean a tone is, how much it distorts or aliases, whether a change clicks, how a reverb decays, how a filter responds |

`kit/example/knock` is a whole language in one file.

## A language in four steps

1. In a repository of your own: `go mod init`, then `go get github.com/CurtisD4q/susynth@main`
   (with `@main` until a release holds the kit: the releases before it are not at this address).
2. Write a type with `Describe` and `Read` (a `lang.Reader`), and a `main` package that
   serves it: `func init() { modguest.Serve(myReader{}) }` and an empty `func main() {}`.
3. Build it: `GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o reader.wasm .`
4. Beside it, write a `module.json` (susynth's README, *Modules*, shows one), then
   `susynth modules add FOLDER` and `susynth modules check NAME SET`.

## What is not here yet

- The engine, the half of a language that plays: a module is a reader only for now.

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
| `lang.SetWriter` | a whole set, or a part, written from a plan (given as it is written: `kit/plan` reads it) or from a song of notes |
| `lang.SetTeller` | what it says of a set's parts beyond their names: why one is missing, its own words for one, whether a key fits |
| `lang.Conductor` | how a set is made ready for its engine: the code the engine is given, in a section and a key, its steps, its samples, how it is shared among engines. A step that must be tried on an engine is asked for, and the question asked again with what the engine said |
| `lang.Turner` | the parts of a set that is mixed out begun part-way through what they play, so that a loop longer than a bar goes on from where it was |
| `lang.Expander` | what a set carries that is run before it is read (Glicol's JavaScript). A module may keep it in a file of its own (the role `expander`), loaded only for a set that has any |
| `lang.Exampler` | lines of its own code for where susynth explains itself: an empty pane, the guide |

An ability is asked about a set by its text, and gives a change back as line edits
(`lang.Edit`), numbered as that text has its lines.
Nothing is declared: `modguest.Serve` finds what the reader answers,
and susynth asks a language for an ability with `lang.As[lang.Catalog](language)`.

These packages can still change: the kit has no version of its own yet. A reader says the
form of questions it answers (`modwire.Wire`), and susynth refuses one that answers in
another, so a reader built against an older kit is refused and not misread.
