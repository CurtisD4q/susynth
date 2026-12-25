# min-kit

A lightweight Go library for building terminal interfaces on Linux, with no third-party dependencies: screens, panes, widgets, themes and looks, plus the seven base template layouts ready to assemble.

Beyond the widgets it gives a program what a desktop toolkit would: pages that stay open like tabs, a pane zoomed to fill the page, a floating pane, the mouse (click, drag, scroll, right-click menus), work that carries on in the background, another program opened beside this one, charts and pictures drawn in characters, Markdown text, a start on use without seeing the screen, and the open pages remembered between runs. Each has a section below.

Kit is the screens layer (3 of 5) of the pmin foundation. What it used to hold has moved: `util` and `clean` to [min-base](https://github.com/CurtisD4q/min-base); `findings`, `fileplan`, `procnet`, `helprun` and diff reading to [min-sys](https://github.com/CurtisD4q/min-sys); `reorder` and `secure` to [min-tools](https://github.com/CurtisD4q/min-tools).

min-kit is the interface library that used to live inside [Mint-Interfaces](https://github.com/CurtisD4q/mint-interfaces) (`mint/`), moved here with its history so that programs can use it without the generator, the archetypes or the generated apps. Mint-Interfaces now uses it too.

## Install

```
go get github.com/CurtisD4q/min-kit
```

It needs Go 1.21 or newer, and the two foundation layers under it (min-base and min-sys), which Go fetches with it. Nothing else: no cgo, no terminfo, no third-party modules. The repository is private for now, so tell Go to fetch it directly: `export GOPRIVATE='github.com/CurtisD4q/*'`.

## A screen in a few lines

```go
package main

import (
	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/min-kit/layouts"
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
| `diff` | Drawing a diff side by side or unified (`Layout`). Reading diff and cmp output moved to [min-sys](https://github.com/CurtisD4q/min-sys) `diff`; those names forward from here | v0 |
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
`App.Recovery` (a store from min-base `recovery`, and how to bring each kind back):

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
page instead of the launch menu, `App.NoRail` leaves the page icons off the left (`m` then
opens the pages as a pop-up in the middle of the screen), `SizeOf` and `Paint.Fit` say which of a pane's four layouts fits its room (full, narrow, short, tiny), `Paint.Meter` and `Paint.MeterUp` draw a level meter on its side or upright, `Paint.FaderUp` a fader standing beside one, `Paint.CellInk` reads a cell back with its colours, `Timeline` draws spans that last (notes, jobs, requests) in rows, placed to an eighth of a cell, `Paint.Journal` draws a program's own log in a pane in those four layouts (the time, a mark for the kind, the words), `App.Banded` draws every screen in the banded frame (no title line at the top, each pane's heading a band with its name on a key colour, a line between panes side by side, the chosen row marked and not shaded, and a bottom band with the page's name, `Context` and the status badges over a row for messages; a `Badge` with `Lead` sits at the band's left and its `Short` words are used where the band is narrow), `App.NoFooter` leaves the footer off (for a small window that shows one thing), `App.MinWidth` and `App.MinHeight` let screens be drawn in a terminal smaller than 48 by 12, `Pane.MinWidth` and `Screen.TopMinWidth` keep a thin pane beside its neighbour on a narrow terminal, and `App.FrameText` draws a page as the program shows it,
for tests and pictures. [susynth](https://github.com/CurtisD4q/susynth) is built this way.

## Pages that stay open

`App.KeepPages` makes an app's pages behave as tabs. Moving to another page from the page pop-up (or `Ctx.Page`) leaves the page you were on open: its screens, selection, scroll and unsaved input are as they were when you come back, and nothing is asked on the way out. Open pages carry a `•` beside their icon and in the pop-up, and `,` and `.` step through them. Back on a page's first screen closes it, when there is a launch menu, and quitting asks about every open page. Without `KeepPages`, leaving a page closes it, as before.

`App.Remember` starts the program on the page that was on show when it was last closed, with the pages that were open then marked open again. Each is made afresh when first shown: what is remembered is which pages, not what was in them.

With `Remember`, the sizes a person has given a page's panes with `[` and `]` or by dragging are remembered too, and each page opens as it was left.

## Spacing, and a place with nothing in it

Named sections on a screen without panes have one blank row between them; set `SectionSpacing` for more, or below zero for none.

`mint.Empty(mint.EmptyOpts{Icon, Title, Text, Action, OnActivate})` is the rows for a list with nothing in it: a mark and a few words, a sentence under them, and the row that makes the first one.

## One pane, filling the page

On a screen with more than one pane, `z` shows the focused pane alone, the way a window is maximised, and `z` again (or back) returns to every pane. It is the same pane both ways round: its selection, scroll and anything typed into it carry over, the screen's own keys still work, and it keeps refreshing. A screen that takes its own keys (`Grab`) calls `Ctx.Zoom`. `[` `]` resize a pane and `|` hides one, as before.

## A pane that floats

`Screen.OpenFloat(pane, width, height)`, or `Ctx.Float` from a key, opens a pane floating over the screen: a box with a title, holding rows like any pane or a `Draw` of its own. Nothing is dimmed and nothing waits for it, so the person keeps working on the screen underneath with the float beside what they are doing: notes, a preview, a log to watch.

Tab reaches it like any pane. With the focus on it, its rows take the keys, Esc closes it, Alt+arrows move it and Alt+Shift+arrows resize it. With the mouse, its top edge drags it and its bottom edge resizes it, and a click on it does not reach what is under it. One floats at a time: opening another replaces it.

## The mouse

Clicks choose and open rows, the wheel scrolls, and rows show a hover and a pressed look. Holding the left button and moving does more, by where it went down:

- **on a pane's title line**, it resizes the panes either side;
- **on a scroll bar**, it scrolls;
- **on a floating pane's top or bottom edge**, it moves or resizes the pane;
- **on a row**, on a screen with `Drop` set, it carries the row to where the button is let go. `Drop` receives what was picked up and where it landed: on a row, or in a pane.

The right button opens a menu for the row under it, with what Enter, `y`, the screen's own keys, `z` and `?` do, by name. Everything the mouse does has a key, so nothing needs it.

A screen that draws itself (`Screen.Draw`, `Pane.Draw`) can take the mouse in its `Grab` too. `Paint.Origin` says which screen row and column its cell 0, 0 is shown at, so a click (counted from 1, as `Mouse.Row` and `Mouse.Col` are) can be found in what it drew; `Pointer` says where the pointer is and whether the left button is held, for following a drag from `Poll`. A click the `Grab` does not use (it returns false) goes on to Mint, which still moves the focus, resizes panes and opens the rail.

`SetMouse(false)` gives the mouse back to the terminal, so its own select and copy work, and `SetMouse(true)` takes it again; `MouseOn` says which. Many terminals also select with Shift held while a program has the mouse.

A theme that paints its own page (silver, sand, sky, cream…; `Palette.Page`) also asks the terminal to make its own background the page's while the program runs (OSC 11), and to put it back on leaving (OSC 111). A terminal's window is seldom a whole number of cells, and most add padding: without this, that strip round the edge frames the page in the terminal's colour. A terminal that does not know the request ignores it. `MIN_PAGE=0` turns it off. A program killed outright (`kill -9`) cannot put the colour back: `reset`, or a new tab, does.

## Work that carries on in the background

`StartTask(title, run)` runs work on its own goroutine while the person does something else. `run` reports how far it has got with `t.Progress(done, total)` and `t.Note`, and returns when `t.Context()` is done. While a task runs, every screen's footer shows it with its percentage (or how many are running); when it ends the footer says how, and if the terminal's window is not in front the terminal is asked to notify the person (its bell, and a desktop notification where it has them). `TasksPane()` lists the tasks, newest first; Enter on a running one asks, then stops it. Put it on a screen or float it with `Ctx.Float`.

## Programs side by side

`Ctx.OpenBeside(argv, dir)` opens another program in a new pane to the right of this one, using the terminal's own splitting: tmux, kitty (with remote control on) or WezTerm. Each program is its own process with its own keys, and the terminal draws both. Where the terminal cannot split, the program is handed the whole terminal until it ends, as `Handover` does. `BesideHow()` says which it would be.

A program is told where to open with `--screen NAME` and what to have selected with `--select TEXT`; the screen reads it with `StartSelection()`. `BesideArgs(screen, sel)` builds that command line for this same program, to show two of its pages side by side.

## Charts and pictures

Drawn with ordinary characters and the 256 colours, so they show in any terminal Mint runs in, over ssh and inside tmux:

- `Sparkline(values)` is one line of bars (`▁▂▃▅█`) to put in a label or beside a value.
- `Paint.Plot` is a line chart in braille dots, eight to a cell; `PlotPane(title, unit, get)` is a ready pane with its lowest and highest values named.
- `Paint.Bars` is a bar chart in eighth-of-a-cell steps.
- `Paint.Image` draws any `image.Image` in half-cell blocks, two pixels to a cell, keeping its shape; with no colour it falls back to shades of grey characters.

The pixel protocols some terminals have (kitty graphics, sixel) are not used: these are previews and trends, not photographs.

## Text to read

`mint.ViewMarkdown(title, text)` is a screen showing Markdown text: headings, paragraphs wrapped to the width, bullet and numbered lists, quotes, code blocks and rules, with **strong**, *emphasis*, `code` and links inside lines. `n` and `p` step between headings. `mint.Markdown(text, width)` gives the same as styled lines, to put in a screen of your own. It covers the Markdown people write by hand: no tables and no HTML.

## Without seeing the screen

Two things for a screen reader, a braille display or a magnifier that follows the cursor. Both are a start, not a full answer.

- `MIN_ACCESSIBLE=1` shows the terminal's own cursor at the start of the selected row, in every list. Without it Mint hides the cursor and marks the row with colour, which such tools do not follow. Hover is also off, so the screen changes only when a key is pressed.
- `PROGRAM --screen NAME --text` prints that screen as plain text and stops.

## Staying on the palette

Every theme is tested for readable contrast against the background it is made for: text and the state colours at 4.5 to 1, the quiet colour at 3 to 1, and the two high-contrast themes at 7 and 4.5. `theme.RGB(name)` gives a preset's colours, for a program that draws with its own inks, and `mint.RGB(r, g, b)` is an exact colour for an `Ink` (the nearest of 256 or 16 where the terminal has no more). A program keeps itself on the palette with one test:

```go
func TestPalette(t *testing.T) { palettetest.Check(t, "..") }
```

It fails on any colour written into the program as an escape code.

## Charts and drawings

Beside `Plot`, `Bars`, `Sparkline` and `Image`:

- `mint.NewBraille(w, h)` is a drawing in dots, two across and four down in each cell: `Dot`, `Line` and `Fill` put them on, each in a role, and `Paint.Braille` draws it.
- `Paint.PlotSeries` draws several lines to one scale, each in its own role.
- `mint.Levels{Warn, Bad}` says where a value starts to matter. `Paint.PlotLevels`, `Paint.BarsLevels`, `SparklineLevels` and `PlotLevelsPane` colour by it: green below Warn, amber from there, red from Bad.
- `Paint.Area` is a filled chart, a cell across for each column and its top in eighths of a cell.

## Tables

A column that holds only numbers (with a unit or a % sign) is set to the right, so the digits line up. A table's headings stay in view while its rows scroll under them. `TableOpts.Stripes` shades every other row faintly; a `Viewer` table of five columns or more is striped without asking. Themes with 16 colours or none have no stripes.

## Depth

A pop-up is drawn over a dimmed copy of the page and casts a thin shadow down and to the right, in themes that have one (not with 16 colours, and not in the ascii and minimal looks). A floating pane casts one too.

- `Screen.StackFloat(pane, w, h)` (`ctx.FloatOver`) opens a float over the one already open, set off from it. The newest has the keys; closing it gives them back to the one beneath. Four at most.
- `Screen.OpenDrawer(pane, width)` (`ctx.Drawer`) opens a pane over the right edge, the height of the page: the details of the row a person is on, say. Esc closes it; Alt+← and Alt+→ change its width.

## Showing progress and change

- `mint.Bar(width, frac)` is a bar that fills an eighth of a cell at a time; `BarText` is the same without colours. Progress rows use it, the task list does, and so does the footer's task badge where the footer has no key hints.
- `ValueOpts.Flash` marks a row's value in the accent colour for a moment after it changes.

## Footer badges: dots or chips

A badge is a dot and its text, or a chip: a block in a faint tint of the state's colour, holding the same dot and text. A program offers them with `App.Chips`: its Theme page then has the choice, kept in the theme file (`badges = chips`). Without `App.Chips` a program's badges are always dots. The dot stays in a chip, so on and off show by shape and not by colour alone.

## The footer

Every screen, the launch menu and the viewers included, shares one frame, and the page is spaced the same at the top and the bottom:

```
 App › Page · context          row 1: the title or trail
 ───────────────────────────   a rule
                               a blank row
 the page …
                               a blank row
 ───────────────────────────   a rule
  ● play   ○ rec off           the footer, on the last row
```

A boxed or live screen that shows its keys has a footer of two rows, the messages over the keys, so its rule is a row higher. With `App.HideKeys` every footer is one row. (`App.Compact`, which used to ask for this frame, does nothing now.)

### Without the keys

`App.HideKeys` leaves the key hints out of every footer and off the bottom edge of every pop-up. The rest of the footer stays: status badges, messages, the progress of background work and the filter being typed. Every key is in the list `?` opens, which the launch menu and the log, text and canvas viewers answer too. In a pop-up, Enter confirms and Esc cancels, as the list says.

## When a key or a click does nothing

Run the program with `MIN_INPUT_LOG` set to a file's path, do the thing that does nothing, and quit:

```
MIN_INPUT_LOG=/tmp/input.txt cairn
```

The file then holds every byte the terminal sent, every event Mint made of them, and what the screen did with a mouse event, each with its time. That shows whether the terminal sent anything, and what. It records everything typed, passwords too, so use it for a short run and delete the file afterwards. It is off unless the variable is set.

## Themes and looks

Eighteen colour themes (`default-dark`, `default-light`, `terminal`, `nord`, `gruvbox`, `dracula`, `catppuccin`, `solarized-dark`, `solarized-light`, `tokyo-night`, `rose-pine`, `everforest`, `one-dark`, `high-contrast`, `high-contrast-light`, `calm`, `amber`, `custom`) and seven looks for the shapes (`rounded`, `square`, `double`, `heavy`, `dashed`, `minimal`, `ascii`). Every app gets a Theme item on its home list to choose both. A person's own choice (`--theme`, `--look`, or the saved one) always wins over the app's default (`App.Look`). Every glyph of every look is one cell wide, so a look never moves anything, and each has an ASCII fallback.

## Rules the library keeps

- Programs are run directly, never through a shell. A test walks the source and fails if any library code starts one.
- State is written in words; colour is never the only signal.
- Nothing is painted that a person did not ask for: redraws are dirty-gated, so an idle screen does not repaint. A screen with `Every` is the exception, and it sends only the rows that changed.

## Examples, Emacs and static builds

```
go run ./examples/example   # a small program on min-kit
go run ./examples/demo      # every widget and dialog
go run ./examples/features  # the additions, including a background job
go run ./examples/columns   # panes side by side
```

`emacs/mint.el` launches any Mint program from Emacs, with Emacs keys and the Emacs theme's colours; see [emacs/README.md](emacs/README.md). `tools/build.sh <package> [binary]` builds a Mint program into one static executable that runs on any Linux machine without Go.

These came from min-wrap when it became a library.

## Versions

min-kit is at v0 and has no release tags yet: programs pin a commit on `main`, and each program's daily bump workflow moves it forward. The `layouts` package is still settling with real programs; the rest is mature code that came from Mint-Interfaces 1.4. Pull requests that change the public API in a breaking way fail CI unless they carry the `breaking` label (`scripts/apicheck.sh`, which uses `apidiff`).

## Licence

Apache-2.0.
