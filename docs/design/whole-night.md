# Does it last a whole night?

Yes, as far as two hours can show. susynth was played twice on 25 December 2026: **before** Glicol
left the program, and **after**. This says what was seen, and how to do it again.

| | Before | After |
|---|---|---|
| Commit | `1907fda` | `82543ee` |
| Glicol | compiled in, and as a module (0.4.0) | the module only (0.4.0, `149860f`) |
| Effects | the Sonic Pi module, `a3fc879` | the same module, `8c10469` |
| Screen, while a set plays | about 10 drawings a second | as Settings says: 60 or 15 here |

The machine: Linux, two cores of a 2.3 GHz Xeon, 7 GB of memory, **no sound card**
(`-sink none`). "A core" is one of those. In the long plays two susynths ran at the same
time, on the same two cores.

## The short of it

- **Nothing grows without end while it plays**, before or after. Not the memory of susynth or of the
  effects helper, nor open files, nor threads.
- **No sound was lost in two hours of steady play**, at 60 or at 15. In an hour of 908 changes there was
  one dropout at 15 and none at 60. Before, there was none.
- **Drawing at 60 costs about 6% of a core more than at 15.** At 15 susynth takes what it took before.
- **Memory is about 7 MB more** than the module took before.
- **No race was found** with Go's race detector, before or after.
- **As much can be played at once as before.**

## After: Glicol only as a module, and the screen at 60

### What the drawing costs

Two hours of steady play, the same set, 60 and 15 side by side. Means of 124 minutes.

| | At 60 | At 15 | Before, with the module |
|---|---|---|---|
| Drawn in a second, counted | 53 | 14 | not counted |
| Processor, susynth, % of a core | **19.7** | **13.3** | 16.7 |
| Processor, helper, % of a core | 11.1 | 11.2 | 12.5 |
| susynth's for each 1 of the helper's | 1.77 | 1.19 | 1.34 |
| Dropouts | 0 | 0 | 0 |

The third line is there because this machine is not always as fast: it is a rented one, and the same
work took it up to twice the time in one minute as in another. The helper does the same work in each
trial, so what susynth takes beside it can be compared.

To be sure of it, the build of before and the new one were run in turn, two minutes each and twice
over, within a quarter of an hour. For each 1 of the helper's: before 1.23 and 1.32, at 15 1.21 and
1.30, at 60 1.76 and 1.82.

What the terminal itself takes to show 60 drawings is not in these figures.

### Two hours of steady play

| | At 60: at 2 min | at 125 min | least to most | At 15: at 2 min | at 125 min | least to most |
|---|---|---|---|---|---|---|
| Memory, MB | 189 | 199 | 189 to 202 | 188 | 198 | 188 to 202 |
| Go's live memory, MB | 51 | 55 | 51 to 56 | 52 | 55 | 51 to 56 |
| Helper's memory, MB | 11.0 | 11.4 | 11.0 to 11.6 | 10.9 | 11.4 | 10.9 to 11.4 |
| Threads, susynth and helper | 12 + 13 | 13 + 15 | | 12 + 13 | 12 + 14 | |
| Open files, susynth and helper | 12 + 7 | 12 + 7 | no change | 12 + 7 | 12 + 7 | no change |
| Processor, susynth, % of a core | 25 | 24 | 15 to 25 | 16 | 16 | 10 to 17 |
| Collections of memory | | 9,008 | | | 3,033 | |

In the second hour memory stayed within 4 MB. In the hour of changes that followed it stayed
within 4 MB too, so it is a store that fills and not a leak.

### An hour of changes

The same list as before.

| | At 60 | At 15 | Before, with the module |
|---|---|---|---|
| Changes | 907 | 908 | 908 |
| Memory at 2 min, at 62 min | 203, 202 MB | 202, 202 MB | 195, 195 MB |
| Helper's memory, least to most | 11 to 18 MB | 10 to 18 MB | 11 to 18 MB |
| Helper's threads, at the end | 27 | 28 | 27 |
| Open files | 12 + 7, no change | 12 + 7, no change | 12 + 7, no change |
| Processor, susynth, % of a core | 20.8 | 14.6 | 18.5 |
| Processor, helper, % of a core | 13.2 | 13.3 | 15.3 |
| Dropouts | 0 | **1** | 0 |

The one dropout came in the ninth minute, at 15. One in four plays, six hours in all, on a machine
that is not always as fast, does not say what caused it. There were 22 goroutines at the end of three of the plays
and 23 at the end of the fourth.

### With the race detector

Two lists of changes, 12 minutes each, with a change every 1.8 seconds: 798 in all. **No race, no
panic.** It is less time than before and about as many changes. The helper was again not built with
the detector.

### The limit

| | After: good, late | Before, with the module: good, late |
|---|---|---|
| Parts | 512, 576 | 320, 352 (at `6bccc6f`) |
| Effects of eight kinds, on 8 parts | 56, 60 | 32, 36 |
| Reverbs, on 8 parts | 88, 96 | 30, 32 |
| Notes in a bar, in each of 8 parts | 640, 704 | 640, 704 |

**Do not read this as susynth being faster.** The machine was, while this ran: the
effects' own code is no faster than it was. Run in turn just after, three times each, 256 parts
took 73 to 76% of a core in the build of before and 76 to 78% in the new one, which is the same.

`susynth soak` for five minutes of `night.glicol`: no dropout, 12% of a core, the longest block 8 ms
of its 10.

## Before: Glicol compiled in, and as a module

From here to "To run it again" is what was found at `1907fda`, in the early morning.

- **The limit** was about 320 simple parts, or 30 effects.
- **One fault in how it played**: with the module, a set of 33 parts or more lost most of its
  sound. Main had mended it before this was written (`d87d50e`).
- **Two faults in what it says** when there is too much to play, both mended since.

## Two hours of steady play

`night.glicol`: eight parts, seven effects (two of them on buses), sections that repeat. 125
minutes in the editor, looked at each minute. The first two minutes are left out of "least"
and "most".

| | Compiled in: at 2 min | at 125 min | least to most | Module: at 2 min | at 125 min | least to most |
|---|---|---|---|---|---|---|
| Memory, MB | 106 | 107 | 106 to 108 | 179 | 191 | 179 to 193 |
| Go's live memory, MB | 24 | 23 | 23 to 24 | 46 | 49 | 45 to 50 |
| Helper's memory, MB | 11.2 | 11.4 | 11.2 to 11.4 | 11.3 | 11.4 | 11.3 to 11.4 |
| Threads, susynth and helper | 11 + 14 | 12 + 14 | | 11 + 14 | 12 + 14 | |
| Open files, susynth and helper | 12 + 7 | 12 + 7 | no change | 12 + 7 | 12 + 7 | no change |
| Processor, susynth, % of a core | 14 | 16 | 13 to 17 | 16 | 18 | 15 to 18 |
| Processor, helper, % of a core | 12 | 14 | 11 to 14 | 11 | 14 | 11 to 14 |
| Dropouts | 0 | 0 | | 0 | 0 | |

With the module, memory took two steps, of 6 MB at 6 minutes and 7 MB at 54, and then stayed
within about 2 MB for the 71 minutes left. In the next trial it began at 195 MB and ended there. So it
is a store that fills and not a leak, but two hours cannot show a leak of a few MB in a night.

## An hour of changes

A list made by a fixed seed, so it is the same each time: a change about every four seconds,
908 in 62 minutes.

| 373 | 179 | 123 | 64 | 53 | 45 | 36 | 35 |
|---|---|---|---|---|---|---|---|
| notes and numbers | effects added or taken away | mistakes, mended after | sections | tempos | mutes | solos | other sets opened |

| | Compiled in | Module |
|---|---|---|
| Memory at 2 min, at 62 min | 107, 109 MB | 195, 195 MB |
| Go's live memory, least to most | 23 to 25 MB | 49 to 51 MB |
| Helper's memory, least to most | 11 to 20 MB | 11 to 18 MB |
| Helper's threads | 13, then 26 from minute 11 | 14, then 27 from minute 13 |
| Open files | 12 + 7, no change | 12 + 7, no change |
| Dropouts | 0 | 0 |

The helper's memory goes up and down with the effects there are. Its threads doubled in the first
quarter of an hour and then stopped. Go does not give threads back, so that is what it looks like
when it has reached its most.

At the end of each trial every goroutine was written out: 22 in all four. None was left behind by
a change.

## With the race detector

The same list, 61 minutes, 894 changes. **No race, no panic**, compiled in or module. The detector
makes susynth three to four times slower, and it lost sound (2,229 dropouts compiled in, 395
with the module). That is the detector's doing and says nothing of susynth.

The helper was not built with the detector, so nothing is known of races in it.

## The limit

`susynth soak`, 15 seconds each, with nothing else running. "Good" had no dropout. One 15-second
play is not many: take the numbers as good to about a tenth.

| | Compiled in: good, late | Module at `1907fda`: good, late | Module at `6bccc6f` |
|---|---|---|---|
| Parts (`sawsynth >> lpf`, two notes a beat) | 320, 352 | **32, 33** | 320, 352 |
| Effects of eight kinds, on 8 parts | 30, 32 | 32, 36 | not tried |
| Reverbs, on 8 parts | 32, 36 | 30, 32 | not tried |
| Notes in a bar, in each of 8 parts | 480, 512 | 640, 704 | not tried |

The numbers for effects and reverbs are the same, compiled in or module, as near as this can tell.

Before it is late, a part costs 0.3% of a core, and an effect about 3%. One core is what counts:
with two, susynth does not share a live render out.

### What happened at 33 parts

| Parts, with the module at `1907fda` | Of the sound, made in time | Render time |
|---|---|---|
| 32 | 100% | 14% of a core |
| 33 | 42% | 239% |
| 64 | 20% | 491% |
| 256 | 5% | 1,870% |

- **Where.** `internal/live/feed.go:326`, `trackName`, asked the module about each part, in each
  block, on the thread that makes the sound. `internal/modhost/abilities.go:53` keeps the last 32
  answers. With 33 parts each answer was thrown away just before it was asked for again.
- **How it was shown.** With that 32 made 4,096, in a copy that is in no repository, 256 parts
  kept up with 80% of a core.
- **Mended** by `d87d50e`: the language is not asked on that thread any more. At `6bccc6f` 33 and
  64 parts keep up.
- **Kept mended** by `TestTheLanguageIsNotAskedWithALockHeld` in `internal/live/asked_test.go`,
  which came with it: it fails if the thread that makes the sound asks the language `OldPart`, or
  anything else.

## What susynth says when it is too much

It does not stop or freeze. It answers the keys, and `^G` stops it. In these trials the bottom
line had "dropouts 3: too much to play", with "sound dropped out: too much to play (5% of a core) —
lighten the set". Two things in that were wrong, and **both were mended on 25 December (#152)**:

1. **The number.** "5% of a core" was said of a set that needs 239%. The figure was the mean since
   the program started, the silence before the set was run included. It is now what the set needs
   as the sound drops out: a set of 1,200 parts, which was said to need 8% of a core, is said to
   need 458% of real time.
2. **The blame.** After the first few dropouts it said "held up by the system" and "the system
   held susynth up", of a set that is only too big: once a set is behind, it wakes late *because*
   it is behind. The system is now blamed only when it held susynth up for longer than susynth
   worked.

Still so: on a busy machine, many stops of a few ms within blocks are counted as the set's work.

Also, the count is of gaps and not of how much is missing. With 64 parts and four fifths of the sound
gone, `soak` said "dropouts 1". Its line "kept up 20%" is the one to read, and the editor has no
such line.

## To run it again

`whole-night/` has all that is needed: the set, two scripts, and each minute's figures, to
compare with. `HOME` below is any home folder with both modules added; it is copied and not
changed. Linux, Python 3 and `pip install pyte`.

```sh
go build -o /tmp/s/ ./cmd/susynth ./cmd/susynth-plughost
cd docs/design/whole-night

# two hours of steady play, and an hour of changes; the same with --fps 15 beside each
python3 night.py /tmp/r/steady-60 125 night.glicol --bin /tmp/s/susynth --home HOME --fps 60
python3 night.py /tmp/r/change-60 62 night.glicol --bin /tmp/s/susynth --home HOME --fps 60 --change

# with the race detector
go build -race -o /tmp/sr/ ../../../cmd/susynth ../../../cmd/susynth-plughost
python3 night.py /tmp/r/race-a 12 night.glicol --bin /tmp/sr/susynth --home HOME --change --every 1.4
python3 night.py /tmp/r/race-b 12 night.glicol --bin /tmp/sr/susynth --home HOME --change --every 1.4 --seed 1225

# the limit, with nothing else running
python3 limit.py module /tmp/s/susynth HOME
HOME=HOME /tmp/s/susynth soak -seconds 300 night.glicol
```

`night.py` writes `.csv` (a line each minute), `.keys` (what was done, and when), `.screen` (the
last screen) and `.err` (Go's own account of its memory, each race, and at the end every
goroutine). It ends by saying how many races, panics and goroutines there were.

The figures of after are in the files that begin with `after-`, and those of before in the others:
compare with the `-module` ones. A susynth of before step 13 needs `--env SUSYNTH_GLICOL=module` to
play from the module.

If two builds are to be compared, run them in turn and not hours apart.

## What was not checked

- **A sound card.** Nothing here was heard. PipeWire, JACK and ALSA may drop sound where this
  did not.
- **Plug-ins, samples of one's own, MIDI, Link, OSC and recording** over hours.
- More than two hours in one go, more than two cores (where susynth shares the render out), arm64,
  macOS and Windows.
- **The effects helper with the race detector.**
- **The memory susynth and its helper share** is not in these figures.
- Dropouts are read from the editor's bottom line at each minute, so they are the count it shows.
