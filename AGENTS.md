# For AI agents

**Making music with susynth-glicol?** Before you write anything, run

```
susynth-glicol guide agents
```

and read all of it. It is also here: [cmd/susynth-glicol/agents.txt](cmd/susynth-glicol/agents.txt).
It says what the tools do, how to build a song and its code together a part at a time, what
trips agents up, and what tends to work in each style. If you have its tools over MCP
(`susynth-glicol mcp`), call `start` instead: it is
shorter, and made for one song.

**Working on susynth-glicol's own code?** It is Go 1.26 with everything vendored: `make build`,
`go test ./...`, `golangci-lint run ./...`. A change must not alter how a set that exists sounds:
`internal/live/testdata/sound.txt` holds that, and is not recorded again without its owner's word.
New features belong in the layers that know no language (`internal/score`, `internal/plan`,
`internal/hear`, `internal/roll`, `internal/find`, `internal/mcp`); only what writes or reads Glicol goes in `internal/glicol`.

The editor (`internal/ui`) and the commands (`cmd`) reach a set's language through an interface, and
name Glicol in one file each (`lang.go`), which says which language is compiled in; a test in
`internal/ui` holds this. So do not add a call to `internal/glicol` there. Ask the song model for
the set (`a.song()`, `songOf(code)`: `internal/songmodel` reads, models and edits what a set's
comments say, in any language), or ask the language for an ability: `internal/lang` has the ones
for reading, checking and playing, and `internal/songmodel/abilities.go` the ones a pane or a
command needs (steps, notes, takes, presets, writing a set). What a feature needs from a language
that no ability gives yet is a new method on one, or a new ability, with Glicol's answer in
`internal/glicol/aslang.go` and, where a test needs a second language, the toy language's in
`internal/lang/langtest`. A pane or command says so when a language has no such ability.
