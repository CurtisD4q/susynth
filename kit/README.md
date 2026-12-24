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
| `kit/modguest` | makes a reader a module: `modguest.Serve(reader)` |
| `kit/modwire` | the questions and answers that cross between susynth and a module, as JSON |
| `kit/beside` | how susynth and a program that runs beside it hand a block of sound over and back in time: the plug-in host uses it, and a module's helper will |
| `kit/fpu` | has the thread that makes sound treat numbers too small to matter as zero, as susynth's own does |
| `kit/fx` | what the engine asks of an effect, and of where effects come from |
| `kit/fxhelp` | what an effects helper is built with: a program beside susynth that makes the sound of a module's effects (`fxhelp.Serve(source, os.Stdin, os.Stdout)`) |

`kit/example/knock` is a whole language in one file.

## A language in four steps

1. In a repository of your own: `go mod init`, then `go get github.com/CurtisD4q/susynth`.
2. Write a type with `Describe` and `Read` (a `lang.Reader`), and a `main` package that
   serves it: `func init() { modguest.Serve(myReader{}) }` and an empty `func main() {}`.
3. Build it: `GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o reader.wasm .`
4. Beside it, write a `module.json` (susynth's README, *Modules*, shows one), then
   `susynth modules add FOLDER` and `susynth modules check NAME SET`.

## What is not here yet

- The engine, the half of a language that plays: a module is a reader only for now.
- The abilities that change a set (its steps, its notes, its takes, a part taken out or put
  in), which the editor's panes ask of a language. They come as each is made to take a
  set's text and give line edits.

## Abilities

Beyond reading, a language answers what it can: a reader that also has the methods of a
`lang.Catalog` (what it has to show, with an example of each), a `lang.Shelf` (its presets),
a `lang.FXNamer`, a `lang.SiteWriter` or a `lang.Varier` is asked those too, and one
without them is not. Nothing is declared: `modguest.Serve` finds what the reader answers,
and susynth asks a language for an ability with `lang.As[lang.Catalog](language)`.

These packages can still change: the kit has no version of its own yet. A reader says the
form of questions it answers (`modwire.Wire`), and susynth refuses one that answers in
another, so a reader built against an older kit is refused and not misread.
