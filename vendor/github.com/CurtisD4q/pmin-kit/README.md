# pmin-kit

A lightweight, zero-dependency Go library for building terminal interfaces on Linux: screens, panes, widgets, themes and looks, plus the seven base template layouts ready to assemble.

Kit is the screens layer (3 of 5) of the pmin foundation. What it used to hold has moved: `util` and `clean` to [pmin-base](https://github.com/CurtisD4q/pmin-base); `findings`, `fileplan`, `procnet`, `helprun` and diff reading to [pmin-sys](https://github.com/CurtisD4q/pmin-sys); `reorder` and `secure` to [pmin-tools](https://github.com/CurtisD4q/pmin-tools).

pmin-kit is the interface library that used to live inside [Mint-Interfaces](https://github.com/CurtisD4q/mint-interfaces) (`mint/`), moved here with its history so that programs can use it without the generator, the archetypes or the generated apps. Mint-Interfaces now uses it too.

## Install

```
go get github.com/CurtisD4q/pmin-kit
```

It needs Go 1.21 or newer and nothing else: no cgo, no terminfo, no third-party modules. The repository is private for now, so tell Go to fetch it directly: `export GOPRIVATE='github.com/CurtisD4q/*'`.

## A screen in a few lines

```go
package main

import (
	mint "github.com/CurtisD4q/pmin-kit"
	"github.com/CurtisD4q/pmin-kit/layouts"
)

func main() {
	cfg := layouts.NewConfig(layouts.ConfigOpts{
		Title:   "Service settings",
		Explain: []string{"Change how the service listens. Nothing changes until you choose Apply."},
		Load: func() ([]layouts.Setting, error) {
			return []layouts.Setting{{Key: "port", Label: "Port", Current: "8080"}}, nil
		},
		Apply: func(ctx *mint.Ctx, changes []layouts.Change) error { return nil },
	})
	layouts.Home(layouts.HomeOpts{
		Title: "◈ Example",
		Look:  "square",
		Entries: []layouts.Entry{{Label: "Settings", Desc: "Change the port", Open: cfg.Screen}},
	}).Run()
}
```

## What is in it

| Package | What it gives you |
|---|---|
| `mint` (the module root) | The runtime: screens, panes side by side or stacked, a docked bar, rows (text, picker, toggle, slider, stepper, checkbox, radio, value, action, table, log, progress, collapsible), dialogs (confirm, type-to-confirm, choose, prompt, password, message, toast), a home list, keys (default, emacs, vim), mouse, themes, looks. The terminal names (`Key`, `ReadKey`, `TermSize`, …) are kept here too, so a program needs one import |
| `term` | The terminal layer, under the screens: raw mode, key and mouse input, terminal detection with fallbacks to 256 colours, 16 colours, no colour and ASCII, and writing frames that send only the rows that changed. It knows nothing about screens; the root tells it what to do on focus, pointer and idle through `SetHooks`. Use it on its own for terminal work without Mint's screens |
| `layouts` | The seven base template shapes as ready screens: **Config** (read, edit, see the difference, apply), **Runner** (inputs, the exact command, run once, output), **Scanner** (run, then one result per row), **Monitor** (a live list with actions on each row and details beside it), **Explorer** (query, matches, context beside them), **Suite** (tabs on the left, the open tab beside them), **Home** (a multi-screen program). Also `Wrap` and `Paragraphs` for readable text in panes. |
| `runner` | Runs a program in the background for a screen: never through a shell, with a timeout, an output cap, cancellation and live lines |
| `theme` | The colour roles and the seventeen themes, the theme file, and `look = NAME` |
| `follow` | Keeps the recent lines of a log as they arrive, with level filters |
| `diff` | Drawing a diff side by side or unified (`Layout`). Reading diff and cmp output moved to [pmin-sys](https://github.com/CurtisD4q/pmin-sys) `diff`; those names forward from here | v0 |
| `transcript` | Drives an interactive program (gdb, psql, sqlite3, …) as a transcript |
| `eventcache` | Polls a background stream without blocking the screen |

### Lines that fit their pane

A note or a label that is too wide wraps by itself, so pass long text whole. For a line
drawn to measure, such as a chart's bar or axis, use `Fit`: it is called as the screen is
drawn, with the columns the line has inside its pane, beside the page icons.

```go
mint.Note("").Fit(func(cols int) string { return strings.Repeat("-", cols) })
```

### Following the cursor

`Screen.Selected` is the row under the cursor, on a screen with one pane as on a split
one, so a `Refresh` can describe it. A folding group's heading is known by its name.
`Screen.MoveCursor` moves the cursor, for a key that reorders a list and should stay on
the row it moved.

### Work that is not saved

A screen that holds work sets `CanLeave`. Mint asks it before back, quit or a change of
page closes the screen, even when another screen is over it, and stays if it says no.

```go
scr.CanLeave = func(c *mint.Ctx) bool {
	return !unsaved() || c.Confirm("Leave without saving?", "Leaving now loses your changes.")
}
```

It cannot be asked when the program is killed or the terminal closes.

### Recovering work after a crash

A screen describes its work with `Work`, and a program turns recovery on with
`App.Recovery` (a store from pmin-base `recovery`, and how to bring each kind back):

```go
scr.Work = &mint.Work{Snapshot: func() (recovery.Copy, bool) {
	return recovery.Copy{Kind: "notes.doc", Title: name, Work: []byte(text)}, text != saved
}}
app.Recovery = &mint.Recovery{Store: store, Restore: map[string]func(recovery.Copy) (*mint.Screen, error){
	"notes.doc": reopen,
}}
```

While the work has unsaved changes Mint keeps a copy, 2 seconds after it stops changing and
at least every 15 seconds while it keeps changing; saving or discarding removes it. Leaving
with unsaved work asks **Keep for later / Discard / Stay** in place of `CanLeave`. At the
next start, copies left by a crash or a kept quit are offered over the first screen:
**Recover / Not now / Discard**. Recovered work opens unsaved and the copy stays until it is
saved or discarded. Leave `Recovery` nil for sensitive work: nothing is written.

Work that belongs to the whole program rather than one screen, such as an editor every page
shares, goes in `Recovery.Work`: moving between screens neither asks about it nor drops it,
only quitting asks, and its `Restore` puts it back in place and returns no screen.

`layouts.Config` keeps copies of changes not yet applied when `ConfigOpts.Kind` is set (pass
`Config.Restore` for that kind). A `Setting` marked `Secret` is never written to a copy, and
its value is not shown in "What will change".

`Ask` (and `Ctx.Ask`) is the question with a row of buttons that these use.

### Screens a program draws itself

Most screens are rows. A pane that is not, such as a code editor, a piano roll or a level
meter, sets `Draw` (on the `Screen` for its first pane, or on a `Pane`) and paints a `Paint`
grid cell by cell. `Ink` gives a cell its own colours and `SetCursor` shows the terminal's
cursor. Mint still draws everything around it: the trail, the page icons and pop-up, the
pane's title and rule, the footer and the pop-ups. `Grab` sees every key before Mint does,
so a screen you type into keeps its own keys, and `Ctx.Page` and `Ctx.OpenPages` change
page from it. `Every` redraws the screen on a timer, sending only the rows that changed, for
something that moves while nobody types. `App.NoHome` and `App.Start` open a program on a
page instead of the launch menu, and `App.FrameText` draws a page as the program shows it,
for tests and pictures. [susynth](https://github.com/susynth/susynth) is built this way.

## Themes and looks

Seventeen colour themes (`default`, `terminal`, `nord`, `gruvbox`, `dracula`, `catppuccin`, `solarized-dark`, `solarized-light`, `tokyo-night`, `rose-pine`, `everforest`, `one-dark`, `high-contrast`, `high-contrast-light`, `calm`, `amber`, `custom`) and seven looks for the shapes (`rounded`, `square`, `double`, `heavy`, `dashed`, `minimal`, `ascii`). Every app gets a Theme item on its home list to choose both. A person's own choice (`--theme`, `--look`, or the saved one) always wins over the app's default (`App.Look`). Every glyph of every look is one cell wide, so a look never moves anything, and each has an ASCII fallback.

## Rules the library keeps

- Programs are run directly, never through a shell. A test walks the source and fails if any library code starts one.
- State is written in words; colour is never the only signal.
- Nothing is painted that a person did not ask for: redraws are dirty-gated, so an idle screen does not repaint. A screen with `Every` is the exception, and it sends only the rows that changed.

## Examples, Emacs and static builds

```
go run ./examples/example   # a small program on pmin-kit
go run ./examples/demo      # every widget and dialog
go run ./examples/features  # the additions, including a background job
go run ./examples/columns   # panes side by side
```

`emacs/mint.el` launches any Mint program from Emacs, with Emacs keys and the Emacs theme's colours; see [emacs/README.md](emacs/README.md). `tools/build.sh <package> [binary]` builds a Mint program into one static executable that runs on any Linux machine without Go.

These came from pmin-wrap when it became a library.

## Versions

pmin-kit starts at v0 so the new `layouts` package can settle with real programs; the rest is mature code that came from Mint-Interfaces 1.4. Pull requests that change the public API in a breaking way fail CI unless they carry the `breaking` label (`scripts/apicheck.sh`, which uses `apidiff`).

## Licence

Apache-2.0.
