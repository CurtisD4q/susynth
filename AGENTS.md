# For AI agents

**Making music with susynth?** Before you write anything, run

```
susynth guide agents
```

and read all of it. It is also here: [cmd/susynth/agents.txt](cmd/susynth/agents.txt).
It says what the tools do, how to build a song and its code together a part at a time, what
trips agents up, and what tends to work in each style. If you have its tools over MCP
(`susynth mcp`), call `start` instead: it is
shorter, and made for one song.

**Working on susynth's own code?** It is Go 1.26 with everything vendored: `make build`,
`go test ./... ./kit/...`, `golangci-lint run ./...` (and again in `kit`, which is a Go module of its own: `go.work` joins the two, and
`./...` at the top passes it by; what is added to `vendor/` is put there with `go work vendor`). A change must not alter how a set that exists sounds:
`internal/live/testdata/sound.txt` holds that, and is not recorded again without its owner's word.
New features belong in the layers that know no language (`kit/score`, `kit/plan`,
`internal/hear`, `internal/roll`, `internal/find`, `internal/mcp`). susynth holds no language: what writes
or reads Glicol, and its engine, are the Glicol module's (`CurtisD4q/susynth-glicol-module`).

The editor (`internal/ui`) and the commands (`cmd`) reach a set's language through an interface, and
name it in one file each (`lang.go`), which asks `internal/chosen` for it; a test in
`internal/ui` holds this. Ask the song model for
the set (`a.song()`, `songOf(code)`: `kit/songmodel` reads, models and edits what a set's
comments say, in any language), or ask the language for an ability: `kit/lang` has the ones
for reading, checking and playing, and those a pane or a command needs
(`kit/lang/abilities.go`: what a language shows, steps, notes, takes, a part moved, a section
alone, a set written from a plan, a set made ready for its engine), which its module answers.
Which language that is, the added Glicol module (`SUSYNTH_GLICOL=module:FOLDER` names another),
is chosen in one place, `internal/chosen`: each `lang.go` asks there. Other languages that were
added are on its shelf, by their files' endings (`chosen.For`): `susynth check` and the
editor read their sets. The editor plays one that its module runs in a helper program, beside susynth
(a module of kind `both`: `internal/langhost`, asked by `internal/modhost` as the sandbox is), and that
gives notes (`internal/ahead`); the commands do not yet. What ends a set's file, what a set is called
and what is kept beside it are asked of `chosen` too (`endings.go`): write no `.glicol` in code. A module answers in a sandbox
and may take its time: never ask it on the thread that renders, nor with a lock held.
Samples are not a language's: the program finds them (`internal/synth`), and a language only
names them. Ask for one with `lang.As[lang.Catalog](language)`, not with a type
assertion: a module's abilities are found only that way. An ability is given a set as its text and gives a change back as line edits
(`lang.Edit`), never a `*Set` or a `*Rewrite`: `Rewrite.Edit` takes them into a change, and
`Rewrite.Edits` gives a change as them. What a feature needs from a language
that no ability gives yet is a new method on one, or a new ability, with Glicol's answer in
the module's `glicol/aslang.go` (then the pin in `internal/modtest` moves) and, where a test needs a second language, the toy language's in
`kit/lang/langtest`. A pane or command says so when a language has no such ability. Nor does a pane or a
command hold a line of a language's code to show as an example: it asks the language for one
(`lang.Exampler`; `a.example(kind, name)`, `exampleOf(kind, name)`), and shows none where the
language gives none.

susynth holds no effect that changes sound. The effects a set is written with (`// keys through
reverb`) are the Sonic Pi module's, in `CurtisD4q/susynth-sonicpi-module`, and run in that module's
helper program; the engine takes them from a source (`kit/fx`, `internal/engine/effects.go`). Do not
add an effect's code here. A test that plays a set through an effect gets the module's helper from
`internal/fxtest` (its package's `TestMain` calls `fxtest.Main`), which builds it from the module's
source at the commit pinned there, against the kit in this tree. No module brings samples, and
no sound plays under the name of another: a sample there is none of is silent, and said. A test
that needs a sample plays one of `internal/testsamples`, which `fxtest.Main` gives a package's tests too. `internal/modtest` is where the pinned commits are.
A checkout of a module that lies beside this repository (`../susynth-sonicpi-module`,
`../susynth-glicol-module`) is used only at the pinned commit and with nothing changed in it. Any other is refused,
and the tests fail. To test with it, name it: `SUSYNTH_TEST_FX_SOURCE=$PWD/../susynth-sonicpi-module go test ./...`, the whole path
(`SUSYNTH_TEST_GLICOL_SOURCE` for the Glicol module).

`kit/` is public: a language in a repository of its own imports it and is built into a module
(`kit/README.md`). The song model (`kit/songmodel`) is part of it: what it gives a language
must stay free of `internal/`. Nothing under `kit/` may import `internal/`; a test in `kit` holds this. A change
to `kit/lang` or `kit/modwire` changes what every language module is built against.
