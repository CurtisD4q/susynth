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

The editor (`internal/ui`) and the commands (`cmd`) are being moved off `internal/glicol` and onto
`internal/lang`, the interface every language answers (its package comment says how). So in new
code there, do not add a call to `internal/glicol`: ask `internal/lang` or one of the layers above.
Where they lack what you need, add it to them (a language's answer to a new question goes in
`internal/lang`, with Glicol's in `internal/glicol/aslang.go` and the toy language's in
`internal/lang/langtest`), so that a second language gets the feature too.
