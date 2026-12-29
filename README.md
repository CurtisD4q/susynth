# susynth

A terminal instrument for live-coding music. You write code in an editor pane, press
`Alt+Enter`, and hear the change from the next bar. The program is one Go binary: no cgo, no
Rust, no browser and no external player programs.

**Add a language first.** A fresh susynth plays nothing: each live-coding language is a
**module**, a folder you add once. There are two today: **[Glicol](https://glicol.org)**, whose
code is chains of nodes, and **[Sonic Pi](https://sonic-pi.net)**, whose code is Ruby, on Linux only
([its module](#add-the-modules)). With susynth [installed](#install), these two commands add Glicol:

```
git clone https://github.com/CurtisD4q/susynth-glicol-module
susynth modules add susynth-glicol-module
```

The rest of this page is about playing Glicol, with that module added, but for [Play a Sonic Pi
set](#play-a-sonic-pi-set). A **set** is one file
of Glicol code (`song.glicol`). In this page `^G` means Ctrl+G.

The module brings **Glicol's own engine** (Glicol 0.13.4, the release glicol.org runs, written in Rust), compiled to WebAssembly,
which susynth keeps in a sandbox, so a set sounds as it does on glicol.org. Around it is everything
[susynth-sonicpi](https://github.com/CurtisD4q/susynth-sonicpi), the older instrument of the same
kind for Sonic Pi's language (no longer worked on), has: a **mixing desk** with a
track for every chain, a **piano roll** of every note, **effects** (a second module you can
add: see below), **CLAP and VST3
plug-ins**, **SFZ instruments**, **MIDI and OSC**, live **audio input**, a **set list** for a
show, and **Ableton Link** to keep time with others.

For making a track, not only playing one: a **MIDI device** in the terminal to play and
**record takes as code**, an **arrangement** grid of the song's sections, **automation** you
edit as points, a section's own **tempo and key**, **swing and humanise**, each note's
**velocity and length**, **chords and scales** by name, **presets**, **mixer snapshots**, a
**bounce** of a chain to a sample, and export to **FLAC, MP3 or WAV** at a set loudness,
with tags. All of it is written into the set as plain Glicol and comments, so the code is
still the song, and it still plays on glicol.org.

**Lines that write music:** a set can say its **chords**, and have parts follow them, arpeggiate
or strum; name **patterns** for its sections; have a **drummer** play in one of thirteen styles;
**slide** between notes; keep another **time signature**; and give a tune to a **built-in
singer**. A loop or a take is fitted to the tempo, its hits put on the beat, and **sliced** for
a chain to play. MIDI files come in and go out.

**Panels for all of it:** a track's notes as **steps** to edit, and a panel each for a **chain**,
the **song** and its **samples**, with menus, beside the code or in a window of their own. They
keep nothing of their own: every change is a line of the set, one `^Z` takes it back, and a
script can make the same change by a message.

**Install:** `curl -fsSL https://raw.githubusercontent.com/CurtisD4q/susynth/main/install.sh | sh` (Linux; there are macOS builds too, which are not tested; [more ways below](#install)).

**Coming from version 1.5.2 or older?** Glicol was inside the program then, and it no longer
is. Your sets are where they were and nothing in them has to change, but they do not play until
you have added the Glicol module with the two commands above.

**The effects are a module too.** A comment such as `// keys through reverb` asks for an effect
of the **Sonic Pi module**, and a set with one is not played until that module is added.
[Add the modules](#add-the-modules) says how: it is a download of about 63 MB, for Linux only. Songs made [from a
plan](#from-a-plan), by you or by an AI agent, need it too, since their sounds are made with
effects. Glicol's nodes and its JavaScript come with the Glicol module. It brings no samples: a `.glicol`
set plays those in [your samples folder](#9-play-samples). The Sonic Pi module has 195, for its own `.rb` sets.

The set below needs the Glicol module and no other. Its line `// lead plays Surge XT` gives the lead to a plug-in if
you have it ([plug-ins](#plug-ins-and-instruments)); without it, the lead plays Glicol's own
synth and susynth says so.

```
// bpm 120
kick: seq 60 60 60 60 >> bd 0.3 >> mul 0.5

hat: seq _60 _60 _60 _~h~h >> hh 0.03 >> mul 0.3
~h: choose 60

bass: seq 36 _ _36 _ 39 _ _34 _ >> sawsynth 0.01 0.2
  >> lpf ~sweep 1.0 >> mul 0.3
~sweep: sin 0.2 >> mul 300 >> add 600

// lead plays Surge XT
lead: seq 72 _75 79 _72 >> squsynth 0.005 0.15 >> mul 0.12 >> plate 0.2
```

![susynth playing a set of six chains: the code on the left lights up step by step as the notes play, and on the right each chain's track has its meter, what it last played and the bar's steps](screenshots/play.png)

## Contents

* [How it works](#how-it-works)
* [Install](#install): [prerequisites](#prerequisites), [build from source](#build-from-source), [add the modules](#add-the-modules), [quick start](#quick-start)
* [Guide: play live](#guide-play-live): from your first chain to performing a set list, with chords, patterns, slides, the drummer, swing, each note's level, MIDI files, samples and slices, presets, export and packing a song
* [Ask an AI agent for a song](#ask-an-ai-agent-for-a-song): a prompt to fill in
* [Play a Sonic Pi set](#play-a-sonic-pi-set): `.rb` files, for who knows Sonic Pi and who does not
* [Mix](#mix): choosing tracks, [a track's notes as steps](#edit-a-tracks-notes-as-steps), the Mixer, keeping mixes, live moves and automation as code, the Sonic Pi module's effects, send buses, sidechain and ducking, songs in sections, [the panels](#the-panels), the arrangement, delay compensation
* [Play by hand](#play-by-hand): the MIDI device, what its keys play, recording takes, how soon a key is heard, pads and faders, scripts
* [Use more than one monitor](#use-more-than-one-monitor): Tracks, the piano roll, the Mixer, the log, the MIDI device or a panel in windows of their own
* [Plug-ins and instruments](#plug-ins-and-instruments): CLAP and VST3 instruments and effects, presets, SFZ instruments, the built-in singer and tone
* [Play with others](#play-with-others): Link, MIDI out and MIDI learn, live audio input and bounces, OSC and scripts
* [Modules](#modules): what you add to susynth and take away again: the languages, Glicol and Sonic Pi, and the effects, which come with Sonic Pi ([add the modules](#add-the-modules))
* [Glicol here](#glicol-here): the language, what differs from glicol.org, samples
* [Keys](#keys), and [the mouse](#the-mouse): click, drag to select, the wheel, right-click menus
* [Reference](#reference): where things are kept, build, tools, libraries, verification status, known gaps

## How it works

```
  terminal UI (Go)  ──code──▶  live (Go middleman)  ──code, "a block"──▶  Glicol's engine
        ▲                         │        ▲                               (the Glicol module's,
        │                         │        │                                Rust, in WebAssembly)
        │ tracks, errors, notes   │        └──── each chain's sound, the notes ────┘
        │                         ▼
        └──────────────── audio engine (Go) ──▶ sound card / WAV / MIDI / OSC
```

* **The language is a module.** What reads a set, checks it and makes it ready to play is the
  Glicol module's, a WebAssembly file, and so is the engine that plays it. susynth runs both
  inside itself, shut in; without the module there is nothing to read a set with, and susynth
  says what to add.
* **Glicol's own engine.** A small Rust crate wraps Glicol 0.13.4 and is
  compiled to WebAssembly, then run by [wazero](https://github.com/tetratelabs/wazero), a
  pure-Go runtime. Glicol makes every sample of sound; nothing is translated.
* **Sandboxed.** The engine has no network and no file system. It can only make sound.
  A set in a language that has words for MIDI and OSC, as Sonic Pi has, asks susynth to send them, and
  susynth sends them only [where you let it](#what-a-set-sends-itself).
* **Quick to start.** The module's code is compiled for your computer once, as you add the
  module, and kept. That takes a few seconds; after it the editor is on the screen in about a
  third of a second.
* **Every chain is a track.** Glicol gives each chain with a plain name (`bass: …`) its own
  sound as well as the mix, so each is a track in the mixer, with its level, mute, solo,
  filter and meter.
* **Every note is known.** Glicol's `seq` marks each note it plays with a single sample. The
  crate reads those off every `seq` that a synth, drum or sample follows, and says which
  chain it is heard in, following `~references`. That gives the piano roll, MIDI export,
  notes to other synths, chains that play plug-ins, and the code lighting up: each note is
  matched to the `seq` step that played it, timed as Glicol times its steps.
* **Code is tried first.** A change goes to a second copy of the engine before the one you
  hear, so code Glicol cannot take is refused with its reason in plain words, and the music
  plays on.
* **The audio engine** (`internal/engine`) mixes the tracks, records, meters, and sends MIDI
  and OSC, as in susynth-sonicpi.
* **Plug-ins** run in a helper program, `susynth-plughost`, one per plug-in, so one
  that crashes cannot take susynth down.

If the engine has not been compiled yet (the cache was deleted, say), the editor is ready at
once all the same: you can write while the bottom band says Glicol is starting, and it plays
as soon as it can.

![With Glicol's engine still to be compiled, the editor is ready at once and the bottom band says Glicol is starting](screenshots/coldstart.png)

## Install

One command downloads the newest release, checks it and installs it (Linux; the macOS
builds are not tested):

```
curl -fsSL https://raw.githubusercontent.com/CurtisD4q/susynth/main/install.sh | sh
```

This page is about 2.0.0 and newer. The releases before it (up to 1.5.2) are named
susynth-glicol, have Glicol and the effects built in, and know no modules; this command does
not install them.

**Then add a language:** susynth is installed without one, and plays nothing until you
[add the Glicol module](#add-the-modules). Installing ends by saying so, with the commands to
type.

The program itself needs no Go, no Rust and no source checkout. It takes the newest release
(while there are only pre-releases, the newest pre-release) and puts `susynth` and its
helper in `~/.local/bin`. If that folder is not on your PATH, the installer prints the line to
add. Where a language is added already, installing ends by compiling its engine for this
computer, which takes a moment once. After that, run `susynth` from anywhere;
`man susynth` has its manual.

* **For everyone:** add `-s -- --system` after `sh` to install in `/usr/local`. Modules are
  each person's own: everyone who plays adds the Glicol module for themselves.
* **A given release:** put `VERSION=2.0.0` before `sh`, for 2.0.0 or a newer one.
* **The stem separator** is an optional add-on, in
  [its own repository](https://github.com/CurtisD4q/susynth-stems). At a terminal, installing
  over a susynth that has its language already asks once whether you want it (y or n); `susynth stems install` adds it at any
  time, with [uv](https://docs.astral.sh/uv/) or `pipx`. It is about 1 GB, or up to 6 GB with the
  parts for an NVIDIA card.
* **On Windows:** unpack the `windows-amd64` archive and put `susynth.exe` in a folder
  on your PATH. Only `render`, `check` and `midi` work there, and they need the Glicol module
  too.

The script makes two checks before it installs anything. The checksum shows the download
arrived whole. The build attestation shows the archive came out of this repository's release
workflow. The second check needs the [GitHub CLI](https://cli.github.com), logged in; without
it the script says so and goes by the checksum alone. Put `ATTEST=require` before `sh` to
refuse the install unless both checks pass.

You can also install by hand, which works on a machine with no internet:

1. Download your machine's archive and `SHA256SUMS` from Releases, and carry them over.
2. Run `sha256sum -c --ignore-missing SHA256SUMS`.
3. Where the GitHub CLI is available, `gh attestation verify susynth-*.tar.gz --repo CurtisD4q/susynth --signer-repo CurtisD4q/pmin` checks who built it.
4. Unpack it and run `./susynth install`. The download can be deleted afterwards.
5. Carry the [Glicol module](https://github.com/CurtisD4q/susynth-glicol-module/releases/latest)'s
   archive over as well, unpack it and run `susynth modules add glicol`. Adding it uses no internet.

`susynth version` says which release you have; the Help page shows it too.
`susynth uninstall` removes the program, its helper and its manual page, and keeps your
sets, recordings, samples, modules and settings.

susynth installs beside susynth-sonicpi without touching it: its own name, helper,
folders, settings and environment variables (`SUSYNTH_*`).

### Prerequisites

To **run** a prebuilt binary:

| What | Needed? | Details |
|---|---|---|
| Operating system | Yes | Linux. It is developed and tested on x86-64. There are builds for Linux on ARM64 and for macOS (Intel and Apple Silicon), which are not tested. On Windows only `render`, `check` and `midi` work; the live editor needs a Unix terminal. |
| Terminal | Yes | UTF-8 with 256 colours (almost any modern terminal), at least 60 × 12; 120 × 32 or larger is comfortable. |
| Sound | Recommended | Linux: PulseAudio or PipeWire, or ALSA (`libasound.so.2`, on nearly every desktop). macOS: nothing extra. Without sound it runs silent and can still record. |
| A language | **Yes, to play anything** | One of the two, or both: [add the modules](#add-the-modules). Glicol, for `.glicol` sets, is about 36 MB, and git fetches it, or you download it. Sonic Pi, for `.rb` sets, is a download of about 63 MB, for Linux only. |
| Disk space | Yes | About 28 MB for the program and its helper, about 36 MB for the Glicol module, and about 40 MB of cache: the module's files compiled for this computer, made the first time they are used. A set with JavaScript in it (`##...#`) adds about 75 MB to that, once. The Sonic Pi module takes about 90 MB, and about 79 MB of cache. |
| Rust, a browser, Glicol itself | No | Glicol's engine is in the module, already built. No other music software is needed. |
| Effects (reverb, echo, the filters…) | To play a set that uses them (`// keys through reverb`) | The Sonic Pi module, which has Sonic Pi the language too, with its synths and samples. Linux only, a download of about 63 MB, and 90 MB installed: [add the modules](#add-the-modules). |
| Your own samples | Optional | `.wav` or `.flac` files in the samples folder. |
| Plug-ins | Optional | CLAP plug-ins (Linux, macOS) and VST3 plug-ins (Linux). |
| MIDI devices | Optional | Linux: a controller in for MIDI learn; a raw device (for example `/dev/snd/midiC1D0`) for MIDI out. |
| SuperDirt | Optional | Only if you want to send notes to SuperCollider over OSC. |

To **build** from source:

| What | Needed? | Details |
|---|---|---|
| Go | Yes | 1.26 or newer. Dependencies are vendored, so no internet is needed. |
| Rust | No | Glicol's engine is built in the [Glicol module](https://github.com/CurtisD4q/susynth-glicol-module), and its built files are in that repository. |
| C compiler | No | The build uses `CGO_ENABLED=0`. |
| make | Optional | For `make build`, `make dist` and `make test`; plain `go build` works too. |

### Build from source

Needs Go 1.26 or newer, git to fetch the source, and make (or see [Build](#build) for plain
`go build`). Every library is vendored, so nothing else is fetched:

```
git clone https://github.com/CurtisD4q/susynth
cd susynth
make install        # builds, then installs into ~/.local/bin
cd ..
```

`~/.local/bin` has to be on your PATH for `susynth` to be found. After `make install` the
cloned folder can be deleted; there are two more sets in it (`examples/`), so keep
them if you want them. Then [add the Glicol module](#add-the-modules): what is built has no
language in it.

### Add the modules

| To play | Add | Without it |
|---|---|---|
| a Glicol set (`song.glicol`) | the [Glicol module](https://github.com/CurtisD4q/susynth-glicol-module) | with no language added: `susynth has no language yet, so it cannot play a set`, and what to type for each |
| a Sonic Pi set (`song.rb`) | the [Sonic Pi module](https://github.com/CurtisD4q/susynth-sonicpi-module), 0.2.0 or later | the same |
| a set with an effect in a comment line, `// keys through reverb`, or a bus on one (a bus is one effect that several chains share) | the [Sonic Pi module](https://github.com/CurtisD4q/susynth-sonicpi-module) | `reverb is not found: it is an effect the sonicpi module brings, and that module is not added` |

A set that asks for an effect is not played at all until the Sonic Pi module is there: it would
not sound as it was written. A set that has the line `// effects: optional` is played without
them, and says which. The starter set the editor opens with and the five template songs need
only the Glicol module, and so do the two sets in the source's `examples/`. A song
made [from a plan](#from-a-plan) (`susynth compose` and `part`) needs both to sound as the plan
says: words such as `drive`, `high cut` and `reverb` are effects. With the Glicol module alone it
is made all the same, with that line in it, and says what it goes without. Add the Sonic Pi
module, and the same set has its effects. Its levels were set without them, though, so make it
again then: `susynth compose -over song.plan` (the set that was there is kept beside it).
`susynth balance -w` puts right only the parts whose names say their job, such as `kick`.

**The Glicol module** is a folder of files. Nothing in it needs building:

```
git clone https://github.com/CurtisD4q/susynth-glicol-module
susynth modules add susynth-glicol-module
```

That is all it takes to play. Adding it ends by compiling it for this computer, which takes a
few seconds once. If susynth was open, start it again. Without git, download the
`glicol-….tar.gz` of [its latest release](https://github.com/CurtisD4q/susynth-glicol-module/releases/latest),
and where you put it:

```
tar xzf glicol-*.tar.gz
susynth modules add glicol
```

**The Sonic Pi module** is a program, for Linux only. It has the language, for sets in files that end in
`.rb`, with 42 synths and 195 samples of Sonic Pi's, and 40 effects, which sets in any language can use. It
is a download of about 63 MB, and 90 MB installed. Download the `sonicpi-….tar.gz` of
[its latest release](https://github.com/CurtisD4q/susynth-sonicpi-module/releases/latest), and
where you put it:

```
tar xzf sonicpi-*.tar.gz
susynth modules add sonicpi
```

Or build it, with Go 1.26 or newer, Node.js 22 and the internet (the build fetches susynth's
public packages, Ruby and the samples):

```
git clone https://github.com/CurtisD4q/susynth-sonicpi-module
cd susynth-sonicpi-module
./build.sh
susynth modules add dist/sonicpi
cd ..
```

`add` tells you that this module holds a program susynth will run with your rights on this
computer. The Glicol module's code (its reader, which reads a set's text) runs shut in a
sandbox inside susynth; this program does not. Add it only if you trust it.

Then see what is there:

```
susynth modules                  # glicol and sonicpi, each with its files checked
susynth modules check sonicpi    # its 40 effects, by name
```

After `add`, the folders you cloned can be deleted. `susynth modules remove NAME` takes a
module away, and sets in its language do not play until it is added again. The editor opens with either language, and plays the sets of those that are there.
`susynth check` and `susynth render` both refuse a set whose
module is missing, and name the module to add.

### Quick start

With [the Glicol module added](#add-the-modules). A set that uses an effect needs the Sonic Pi
module as well. `set.glicol` here stands for a set of yours. To have one to try these on:

1. Run `susynth set.glicol`. There is no such file yet, so the editor opens with a starter set in it.
2. Press `^S`, and `Enter` to save it as `set.glicol`, in the folder you are in.
3. Press `^Q` to be back at the shell.

Starting the editor also puts five template songs, such as `template-house.glicol`, into your sets folder,
`~/.local/share/susynth/sets`.

```
susynth                                  # open the live editor
susynth set.glicol                       # ... with a set
susynth modules                          # the modules you have added: Glicol, Sonic Pi
susynth render -seconds 30 set.glicol    # render a WAV, no sound device needed
susynth render -stems set.glicol         # ... and a WAV for each chain, lined up
susynth midi -seconds 30 set.glicol      # export a Standard MIDI File
susynth check set.glicol                 # say every mistake in it, with its line
susynth check ~/.local/share/susynth/sets   # ... for every set in a folder, and how many play
susynth samples                          # your sample banks, and the Sonic Pi module's samples, for .rb sets
susynth guide                            # how to make a song from a shell, start to finish
susynth balance -w set.glicol            # each chain to the level of its job (kick, bass, pad...)
susynth chords -plays "sfz piano" "Am F C G"   # chains that play chords, ready to paste
susynth plugins check                    # which plug-ins work as they come, and which do not
susynth samples install tr808            # download a free sample library (samples packs lists them)
susynth instruments                      # free SFZ instruments to download (piano, Rhodes, bass, drums)
susynth plugins                          # the CLAP and VST3 plug-ins found
susynth devices                          # audio outputs and MIDI devices
susynth bench set.glicol                 # time Glicol's side of a set
susynth bench -chains                    # how many chains play at once on this computer
susynth events set.glicol                # print each note, chain and section as it plays
susynth warm                             # compile the engine now, not at the first launch
```

Audio is built in (PulseAudio/PipeWire, ALSA, CoreAudio, WASAPI via oto), with a fallback to
`pw-cat`/`paplay`/`aplay`. With nothing, it runs silent and `^R` still records a WAV. On Linux
with PulseAudio or PipeWire, susynth plays to the sound server directly and asks it
what has been heard, so the piano roll's line meets the sound.

## Guide: play live

### 1. Start it

[Add the Glicol module](#add-the-modules) if you have not: without a language susynth says
what to add, and the editor does not open. Then run `susynth`. The editor opens with a starter
set in it: a kick, a hi-hat, a bass whose filter sweeps, and a lead.

The screen has four parts. Each pane's first row is its heading: a band with the pane's name
on blue, and beside it what is worth knowing now.

* **Code** (left): your code, coloured as Glicol: chain names, nodes, numbers, `~references`
  and comments each in their own colour. A red bar marks a line Glicol refused. The line the
  cursor is on has its number in blue.
* **Tracks** (right): two rows for each chain that is heard: its number, name, meter and
  level, then the bar's steps. `Alt+r` then a number puts another tool here: the piano roll,
  the Mixer, the log, Sounds or Plug-ins ([more](#change-what-the-right-hand-pane-shows)).
* **Bottom band**: the page, the set (`•` when it has changes not saved), then playing or
  stopped with the tempo, the bar and its beats, and recording. At its right: Link, a change
  waiting for its bar, and where the sound goes.
* **Message row** (last): the latest error or action.

The pages are Play, Sets, Recordings, Sounds, Settings, Help, Perform, Mixer, Tracks, Piano
roll, Plug-ins and MIDI. Press `Alt+m` (or `m` away from the editor) to open them as a pop-up in
the middle of the screen: `↑` `↓` choose one and `Enter` opens it. `Alt+f` and `Alt+b` step
through them, and `Esc` goes back to Play.

### 2. Play the starter set

Press `Alt+Enter`. The kick, hats, bass and lead start together, on the bar. Press `^G` to
stop everything.

The starter set is made of Glicol's own nodes, so the Glicol module is all it needs. Effects need [the Sonic Pi module](#add-the-modules) too: add it now if you
have not, and the rest of this guide plays as written.

While it plays, the code lights up: as each note starts, the `seq` step that played it turns
amber and bold for a moment, so you can see where each chain is in its bar. A `~m` step
lights as the note it chose plays. Where the step cannot be known (a chain whose notes come
from two `seq`s, or one restarted out of step by a change heard at once), the chain's name
lights instead.

### 3. Write your first chain

Clear the starter with `^A` then `Delete`, and type:

```
beat: seq 60 60 60 60 >> bd 0.2 >> mul 0.5
```

Press `Alt+Enter` (or `^E`: both run the whole set, because Glicol always takes the whole
code). A kick plays on every beat. A chain is a name, a colon, then nodes joined by `>>`.
`seq` plays one bar: four steps here, one a beat. `60` is a note (middle C), and `_` is a rest.

### 4. Change it while it plays

Edit the chain and press `Alt+Enter` again. Glicol changes only the chains that differ, so
everything else plays on without a gap, and you hear the new version from the next bar:

```
beat: seq 60 _ 60 _60 >> bd 0.2 >> mul 0.5
```

A word of several notes shares its step out: `_60` is a rest and then 60 half a step later,
and `60_62` is 60, a rest and 62, a third of a step each. **Changes heard** in Settings says when a change reaches the
music: on the **next bar** (Glicol's own way, and the default, so a new `seq` is in step with
the others) or **at once**, within a few milliseconds.

**One chain alone:** `Alt+e` runs only the chain the cursor is in. It, and the `~chains` it
uses, are taken as you have them now; every other chain plays on as it was last run, even
if you have edited it since, and a chain you have just written does not start. So you can
change three chains and bring them in one at a time. With nothing playing, `Alt+e` plays
that chain by itself, to hear it before the rest. `Alt+Enter` runs every chain again.
`Alt+S` solos the cursor's chain without running anything: the others go silent and keep
their place, and `Alt+S` again brings them back. (Where chains share a line with `;`, or a
`` ` `` runs over lines, one chain cannot be told from the next, and `Alt+e` says so.)

**Live knobs:** put the cursor on a number and press `Ctrl+↑` / `Ctrl+↓` to nudge it
(`Shift` for ten steps). While music plays, each nudge runs the code again. One `^Z` takes
back a run of nudges. Where `Ctrl+↑` / `Ctrl+↓` are taken (macOS uses them for Mission
Control), press `Alt+↑` / `Alt+↓` instead.

### 5. Copy, cut, paste and undo

* Hold **Shift** and use the arrow keys (or Home, End, PgUp, PgDn) to select; `^A` selects
  everything.
* `^C` copies and `^X` cuts the selection. With nothing selected they copy or cut the whole
  line. `^V` pastes.
* `Backspace` or `Delete` removes the selection. `^Z` undoes and `^Y` redoes. `^K` deletes the
  line.
* To paste code from glicol.org or anywhere else, use your terminal's own paste:
  `Ctrl+Shift+V` on most Linux terminals, `Cmd+V` on macOS.
* What you copy also goes to the system clipboard in terminals that support it (kitty,
  WezTerm, iTerm2, Alacritty, foot, Windows Terminal and others).
* With the mouse: click to put the cursor, double-click a word, triple-click a line, or hold
  the left button and drag to select. The right button opens a menu with Cut, Copy and Paste.
  See [the mouse](#the-mouse).

![The bass chain and its ~cut selected with Shift and the arrows, while the set plays](screenshots/select.png)

### 6. More chains, and chains that feed others

Every chain with a plain name is heard, and is a track. A chain whose name starts with `~` is
not heard by itself: other chains use it.

```
// bpm 120
beat: seq 60 60 60 60 >> bd 0.2 >> mul 0.5

bass: seq 36 _ 43 _ >> sawsynth 0.01 0.3 >> lpf ~cut 1.0 >> mul 0.3
~cut: sin 0.25 >> mul 400 >> add 700

arp: speed 2.0 >> seq ~n ~n ~n _ >> squsynth 0.005 0.1 >> mul 0.1
~n: choose 60 63 67 70
```

* `// bpm 120` sets the tempo. Glicol has no word for it, so it is a comment of its own; 120
  if none.
* `lpf ~cut 1.0` takes its cutoff from `~cut`, a slow sine wave: the filter sweeps.
* `speed 2.0 >> seq …` plays the `seq` twice as fast.
* `~n: choose …` picks a note each time a step asks for `~n`.

A chain can go on over several lines: start the next one with `>>`.

**Chords, scales and transposing.** `Alt+y` asks for a chord, several chords or a scale by
name and writes it as plain Glicol, so the set still plays anywhere Glicol does:

| You type | What is written |
|---|---|
| `Cm7` | at the end of the set: a `~chain` for each note of the chord and a chain that mixes them (Glicol's `seq` plays one note at a time) |
| `Am F C G` | the same, with the chords a bar each, one after another |
| `D dorian` | a chain that runs up the scale, with the notes' names in a comment |
| any of them, with the cursor among a `seq`'s notes | its notes typed there, one after another: an arpeggio, or a run |

A chord is a root and a kind: `C`, `Cm`, `C7`, `Cmaj7`, `Cm7`, `Cdim`, `Caug`, `Csus4`,
`C6`, `C9`, `Cadd9`, `Cm7b5`, and `C/E` for a bass note. The scales are major, minor, the
modes, harmonic and melodic minor, the pentatonics, blues, whole tone and chromatic. A
chord's root is in octave 3 and a scale begins in octave 4 (middle C begins octave 4);
`@2` at the end puts it elsewhere: `Cm7 @2`.

`Alt+U` and `Alt+D` move notes up and down a semitone: those of the chain the cursor is in,
or of every chain with a selected line. Glicol's drums (`bd`, `sn`, `hh`) stay as they are;
a chain that plays a sample is moved only when it is the one chain asked for. While the set
plays, each press runs the code again, and one `^Z` takes back a run of presses.

**Swing and a human feel.** A set written on the grid plays on the grid. Two comments
loosen it, and `Alt+q` writes them for you:

```glicol
// swing 58
// humanise 8 level 20
// hat swing 66
```

* `// swing 58` plays every second eighth note late. `50` is straight, `58` a light swing,
  `66` a triplet shuffle, and `75` the most there is. `// swing 58 16` swings the sixteenths
  instead of the eighths. A line with a chain's name before it (`// hat swing 66`) is that
  chain's own, so the hats can shuffle while the kick stays straight.
* `// humanise 8` plays each note up to 8 ms early or late (50 at most), and
  `level 20` after it plays notes up to 20 % quieter. The offsets are worked out from the
  chain and the note, not rolled anew, so a song is the same each time it is played and
  each time it is exported. `// humanize` is read too.
* `Alt+q` asks for both in one line, with what the set has now as the answer to change:
  `58 8 20` is swing 58, 8 ms, 20 %; `58/16` swings the sixteenths; `hat 66` is the chain
  hat's own; `50 0` takes the comments out again.

Your code keeps its straight steps: the swing is in what Glicol is given to play, and the
steps light as you wrote them.

**How hard and how long each note is.** With the cursor on a note of a `seq`, `Alt+d` asks
how hard it is played (1 to 127) and how many steps it is held, and writes them above the
chain, one number for each note in order:

```glicol
// lead vel 100 - 60 -
// lead len 0.5 - 2 -
lead: seq 60 _ 62 64 67 >> sawsynth 0.01 0.1
```

`-` leaves a note as it is, and a line shorter than the seq goes round again (so
`// hat vel 100 60` accents every other hat). A length of `0.5` cuts a note to half a
step; `2` lets it ring over the next. A plug-in or a sampled instrument is given the level
as the note's velocity and the length as how long the key is held; Glicol's own synths
are turned to the level, and faded at the note's end. A key is held for as long as its
length says, up to 64 beats, so a long piano note rings on.

**From and to other music software.** `susynth import -o song.glicol song.mid` makes a
set of a MIDI file, from FL Studio, GarageBand or anything else that writes one. It is written
to be worked on: notes are put on a grid, what a part repeats becomes a `// pattern`, bars that
go the same way are a `// section`, and the chords are named. Drums become chains of their own
(kick, snare, hat…), and each part gets a sound for its instrument: a sampled one if it is
installed, or Glicol's. `susynth export -o song.mid set.glicol` goes the other way. (`-o` comes
before the file's name in both.)

Between the two is a **score file** (`-o song.score`, for either command): the song in plain
lines that belong to no language, for any program to read or write.

```
score 1
bpm 96
time 4/4
part keys: instrument 1
part kick: drum 36
section a 8 bars: keys kick
a chords Am F C G
pattern keys_1 4 bars: 57+60+64 53+57+60 55+60+64 55+59+62
pattern keys_1 vel 74
pattern keys_1 len 3.75
keys in all: keys_1
kick in a: 36 _ _ 36 _ _ 36 _
```

`instrument` and `drum` are General MIDI's numbers. The lines from `section` on are those a set
has as comments, and a set can have them all: `60+64+67` is a chord, `pattern NAME vel` how hard
each note is played in turn (1 to 127) and `len` how many beats it is held. Steps share a
pattern's bars out evenly. `import` says how far it moved the notes to put them on the grid; a
change of time signature within a song is not kept. Neither command writes over a file.

**From a shell.** `susynth guide` prints the whole way of making a song without the
editor: the steps, the lines a set can have, and what trips people up. Three commands do the
work that used to need a script:

* `susynth balance -w set.glicol` renders the set, reads each chain's job from its name
  (`kick`, `hat`, `bass`, `keys`, `pad`, `lead`...; `keys2` is one voice of several) and writes a
  `// NAME level` line that brings it to where that job sits in a mix. A fader stops at 1.5, so
  when one part cannot come up the others come down to it.
* `susynth chords -plays "sfz piano" -name keys -hits "x _ _ x _ _ x _" "Am F C G"` prints
  a chain for each note of the chords, a bar each, with the line that gives them to the instrument.
* `susynth vary -w set.glicol` gives a part that plays one bar over and over another bar
  on every Nth: with `// bass every 4: 36 _ 48 _ 46 _ 43 _` above it, the chain becomes a seq of
  4 bars at `speed 0.25`, its own bar three times and that one last. It is written into the set
  as plain Glicol, so what plays is what the code says; run again, it changes nothing. `check`
  notes an every line whose chain does not play it yet.
* `susynth plugins suggest` lists free plug-ins that play here: Surge XT, Dexed, Odin 2,
  OB-Xf, JC303 and more, with reverbs and other effects. It marks the ones installed and the ones
  tried with susynth, and prints the `pacman` or `apt` command for the rest (Arch packages
  them all; Ubuntu only the effects, so there the synths come from their own downloads). It
  installs nothing itself.
* `susynth plugins check` tries every plug-in on a short phrase as it comes and says which
  work, which change nothing until a control is set, and which are silent or broken. An effect
  that changes nothing is tried again with every control at the bottom and at the top of its
  range; one that still changes nothing is marked "does nothing" (a meter, or a plug-in that does
  not work here: ZamVerb and ZamHeadX2 load their impulse responses for 44.1 kHz). What it finds
  is kept: from then on `check` and `render` warn when a set names a plug-in found broken, silent
  or doing nothing, and name ones of the same kind that work.

`render` with no `-seconds` renders a song's sections once through and 4 seconds more, and
`render -json` says what it wrote (loudness and each plug-in; with `-levels`, each section and
each track's level too) as JSON.

<a id="from-a-plan"></a>
**From an idea: a plan.** (A plan's sounds are made with the effects of
[the Sonic Pi module](#add-the-modules); without it the song is made, and plays without them.) Before a set there can be a plan: what was asked for, written so that
nothing in it can be read two ways, by you or by an AI agent. `susynth plan song.plan`
reads one, and says every mistake and everything missing with its line and its fix, and
`susynth compose song.plan` makes the set.

```
tempo: 92
key: F minor                          (guess: "sad but hopeful")

section verse 8 bars
  parts: bass
  chords: Fm9 Dbmaj7 Abadd9 Eb

part bass
  sound: sine, deep, drive 15%
  range: C1 to C2
  rhythm: R _ _ _ _ R _ 5
  length: 80%
```

* **Nothing is made up by the program.** What a plan does not say is not in the song, and a part
  that cannot play without something is refused with what it lacks. Whoever writes the plan
  fills in what was only vaguely said, and marks each such line with the words it was guessed
  from; the marks are listed, so what was asked for and what was not can be told apart.
* **Each word has one meaning, in numbers.** `warm` is a high cut at 1200 Hz; `glassy` is an
  attack of 2 ms, a decay of 1.2 s, a low cut at 500 Hz and 30% of it sent to a large reverb.
  `susynth plan words` lists them all; a number said beside a word wins over it, and two
  words that disagree are a mistake.
* **A drum is a word too:** `kick`, `snare`, `closed hat`. It plays a sample of yours that has the
  word's name (`clap.wav`, or `808_kick.wav` for `808 kick`), and where there is none the drum the
  set's language has of its own: in Glicol `kick` is `bd`, `snare` is `sn` and the hats are `hh`. A
  word that there is neither for, such as `clap` or `808 kick`, is refused, with what to do. Nothing
  else plays in its place.
* **What can be checked is checked:** a range without a note its chords ask for, a tune outside
  its part's range, a part the plan said to avoid.
* **`compose` does just what the plan says,** and the same plan always makes the same set. Every
  note is written into it as patterns, every sound as a line, each part is brought to the level
  its job sits at in a mix (as `balance` does), and it is then a set like any other, to play and
  change. It does not write over a set that is there; `-over` does, and keeps the old one beside
  it as `song.1.glicol`. A part that sounds different in one section has a chain of its own there.
* **A plan and a set can grow together.** `compose -part bass song.plan` writes one part into the
  set that is there, with the sections it plays in, and leaves every other line as it is, whoever
  wrote it; the other parts of the plan may be unfinished.
* `susynth plan format` says how a plan is written, `susynth plan -json song.plan` gives all
  that was read of a plan to a program, and `examples/plans` has two whole ones.

**Ears: what is there.** `susynth hear song.glicol` plays a set and says in facts what it
sounds like, for an agent, which has no ears, or for you: a row for each section (its level, its
notes a bar, where its sound sits), then what is worth knowing, with its line: notes that rub, two
parts in the same lows, a bass that small speakers have nothing of, a part hidden under another,
sections that are alike, what goes round and never changes. It remembers the last time, and says
what is new. `-section chorus` hears one section, which is quicker. A clash can be the point: it
says that it is there, not that it is wrong.

Each section is played by itself, several at once, and one that has not changed since is remembered:
hearing a song again after a change takes as long as the sections that changed. (`-whole` plays it
all from start to end; a set with moves, or a chain that goes round over many bars, always is.)

**A part in one step.** `susynth part song.plan bass lines.txt` puts the lines into the plan,
the part into the set at its level, and says what the song is like with it, in a few seconds: only
the new part is played, and added to what was heard of the rest. Said again, it changes the part.
`susynth status song.plan` says where a song is: what is written, what is not, what was heard.

**Dice: what nobody asked for.** Songs made from a few words come out alike, as each thing the
words leave open gets its likeliest answer. `susynth roll -w song.plan` has chance choose
some of them: the key's note (not its scale) and the tempo, a little either way or where the style
goes, a section's chords (a walk through the key, not a known progression), one chord from
outside it, the order and length of sections, a bar where everything stops, a late entrance, a last
bar on one instrument. The key is rolled every time it was not asked for, any of the twelve notes as
likely as another. How many of the rest is chance too, from none to half; which, and how, suits the
plan's `style`. What was asked for is never touched, and no roll goes by the songs made before it.
The same number and plan roll the same song, and the number gives the drummer his own way of
playing it.

**A sound by what it is like.** `susynth find short metallic hit` measures every sample there
is (your samples folder, and what modules bring) and gives the best fits, with how to name each in a plan
and in a set, how long it is, where its sound sits and what note it has. `find deep kick, not noisy`
takes a word back; `find -like mykick` gives the nearest to one. A word it does not understand is
said, not guessed at.

**Straight from an AI program (MCP).** `susynth mcp` gives an agent all of this as tools:
`start` (how to begin, in about 2000 tokens), `part`, `status`, the guide, finding a sound, reading and changing plans and sets, roll, compose, hear, check and render.
It is part of the program, with nothing else to install. For Claude Code:

```
claude mcp add susynth -- susynth mcp
```

and for a program with a settings file:

```json
{"mcpServers": {"susynth": {"command": "susynth", "args": ["mcp"]}}}
```

It reads and writes plans, sets and sound files in the sets folder (`-dir FOLDER` for another), and
nowhere else. What was there is not written over unless the agent says so, and a plan or set is then
kept beside the new one. It cannot allow a set to download from the web: only you can, in the editor.
It speaks the protocol of July 2026 and those before it.

**A clear mix, for a beginner.** `susynth guide mixing` is five steps with the lines to write
and values to start from: leave room, one owner for each range, kick and bass take turns, clear the
mud, keep the punch.

**For AI agents.** `susynth guide agents` is what one should read before it makes a song:
the tools, how to build the song and its code together a part at a time, what trips agents up, and
what tends to work in each style. `AGENTS.md` sends them to it.

<a id="ask-an-ai-agent-for-a-song"></a>
**Ask an AI agent for a song.** Copy this to an agent that has the tools (over MCP, as above, or a
shell), and put your own words in place of the brackets. Only the idea is needed: delete a line and
the agent chooses that for itself, and the more is left open, the more the dice can change. What is
in a bracket is an example, so leave none of it in unless you mean it.

```text
Use susynth to make [HOW MANY] [beat / full song / short loop](s)
for [WHO IT IS FOR: a rapper, a singer, a guitarist, a video, just
listening]. Use only susynth's own tools.

THE SONG
- Idea: [ONE OR TWO SENTENCES: a scene, story or feeling. Where are we,
  what is happening, how should the listener feel by the end?]
- Style: [GENRE, OR A MIX, e.g. drill, garage, lofi, "house with
  afrobeats drums"]
- Mood: [3-4 WORDS, e.g. cold, tense, lonely, proud]
- Energy: [HOW IT MOVES, e.g. starts calm and keeps building / hits hard
  straight away / rises and falls]
- Tempo: [BPM, e.g. 142, OR A FEEL, e.g. slow and heavy, fast and light]
- Key: [e.g. C# minor, OR JUST major / minor]
- Chords: [e.g. C#m A E B, OR HOW THEY FEEL, e.g. two dark chords that
  never settle]
- Length: [e.g. 2 minutes 30 seconds, OR a number of bars]
- Must have: [1-3 THINGS IT FAILS WITHOUT, AND WHAT EACH ONE DOES, e.g. a
  bass that slides into the hook]
- Must not have: [SOUNDS, PARTS OR HABITS TO AVOID, e.g. no claps, no
  distortion, no drums in the intro]

THE PARTS
- Drums: [THE KICK, SNARE AND HATS: hard or soft, busy or sparse,
  straight or swung, e.g. a deep kick, a dry late snare, skipping hats]
- Bass: [TONE AND MOVEMENT, e.g. deep and round, long sliding notes /
  short and bouncy, answering the kick]
- Chords / pads: [SOUND, HOW HIGH, HOW OFTEN, e.g. soft electric piano,
  one chord a bar, warm and low]
- Lead / melody: [SOUND, SHAPE AND WHERE IT PLAYS, e.g. a glassy bell,
  four notes that fall, only in the intro and the gaps]
- Extra details: [SMALL TOUCHES AND WHERE, e.g. rain-like noise in the
  intro, a drum fill before each hook]
- Plug-ins / instruments: [NAMES YOU HAVE INSTALLED AND WHAT EACH PLAYS,
  e.g. Dexed for the bell, OR "your choice"]

THE SHAPE
- Sections: [ORDER AND ROUGH LENGTH, e.g. intro 4 bars, verse 16, hook 8,
  verse 16, hook 8, bridge 8, hook 8]
- Biggest moment: [WHERE IT IS, AND WHAT ARRIVES THAT WAS HELD BACK, e.g.
  first hook, when the full bass comes in]
- Quietest moment: [WHERE IT IS, AND WHAT IS LEFT PLAYING, e.g. the
  bridge, only chords and one bell]
- Ending: [e.g. everything stops on one last chord / parts drop out one
  by one / ends suddenly on the beat]

THE MIX
- Most important sound: [WHAT SHOULD WIN WHEN TWO SOUNDS CLASH, e.g. the
  voice, the lead bell, the drums]
- Low end: [WHICH LEADS, THE KICK OR THE BASS, AND HOW IT FEELS, e.g. the
  bass leads, long and heavy, and dips for each kick]
- Leave room for: [WHO, AND IN WHICH SECTIONS, e.g. a rapper in the
  verses and hooks: keep the middle clear and the tunes sparse there]
- Space: [HOW NEAR IT FEELS, e.g. drums close and dry, chords far away in
  a big room]
- Loudness: [-20 LUFS to leave headroom for a vocal / -14 LUFS for a
  finished track]

HOW TO WORK
- Before anything else, call susynth's start tool with my idea,
  and follow what it says. If you have no MCP tools, run:
  susynth start "my idea"
- If you need more, use its guide. If you lose your place, use status.
- Anything blank, missing or still in brackets above is yours to choose.
- Only use plug-ins and instruments that are installed here.
- If making several, make each one clearly different.

OUTPUT: [FLAC, WAV or MP3]
```

**A plug-in that goes wrong.** A plug-in whose output is not sound (samples that are not numbers,
or far past full scale) used to silence the whole mix. Those samples are now made silent for
that plug-in alone, and the render names it in a warning. A `plays` or `through` line that ends
like a sentence (`// lead through MaGigaverb; a choir-like pad.`) is taken as a description, not
as a plug-in, and `check` shows it.

**One line for several chains.** A chord is a chain for each note, and a line can name them
all: `// c1 c2 c3 plays sfz piano`, `// c1 c2 c3 sends 0.3 to hall`, `// c1 c2 c3 level 0.8`
(also `through`, `ducks`, `vel`, `len`). Every name has to be a chain of the set, or the line
is left as words; `check` does not say so. Each chain gets its own copy of a
plug-in the line names (Kars, Kars#2, Kars#3); a sampled instrument (`sfz`) plays as many
chains as name it.

These four comments are heard here and not on glicol.org, where they are only comments:
there the set plays straight, every note as Glicol has it. A set with none of them sounds
exactly as it did before they were added.

**Chords, patterns and arpeggios.** These lines say what the parts play, and the chain says
only its rhythm, its height and its sound. Change one chord and every part follows:

```
// section verse 8 bars: all
// section chorus 8 bars: all
// chords Gm Eb Cm D
// chorus chords Bb F [Gm F] D
// bass follows roots
// pad follows chords
// pad strum 20ms
// keys arp up 16ths 2 octaves
// pattern hook 2 bars: 67 _ 70 _ 72 _ _ _ 70 _ 67 _ _ _ _ _
// lead in chorus: hook, up 12, double speed
bass: seq 36 _ _ 36 _ 48 _ _ >> sawsynth 0.01 0.2 >> lpf 700.0 1.0 >> mul 0.4
pad: seq 60 >> sawsynth 0.1 1.5 >> mul 0.2
keys: seq 67 >> trisynth 0.01 0.15 >> mul 0.2
lead: seq 74 _ _ _ >> squsynth 0.01 0.2 >> mul 0.1
```

| Line | What it does |
|---|---|
| `// chords Gm Eb Cm D` | the set's chords, a bar each, round and round; `[Gm F]` shares a bar, `Gm*2` lasts two, `C/E` has its own bass note. With a section's name first (`// chorus chords …`) they are that section's |
| `// bass follows roots` | the chain's own rhythm, each note on the nearest root (so 36 and 48 stay an octave apart) |
| `// pad follows chords` | the whole chord wherever the chain has a note, about the height it is written at, in the inversion that moves least from the chord before |
| `// lead follows tones` | each note goes to the nearest note of the chord |
| `// keys arp up 16ths 2 octaves` | the chord a note at a time: `up`, `down` or `updown`; `4ths`, `8ths`, `16ths`, `32nds` or `triplets`, or with none of these the chain's own rhythm |
| `// bass slide 0.1` | each note glides from the one before, in a tenth of a beat: see below |
| `// pad strum 20ms` | the chord's notes one after another: `up` from the lowest, `down`, or `alternate` |
| `// pattern hook 2 bars: 67 _ …` | notes with a name, to play where they are asked for |
| `// lead in chorus: hook, up 12, double speed` | what a chain plays in a section (several, or `all`): a pattern or notes, or its own; `up` and `down` in semitones; `double speed`, `half speed` or `speed 1.5`; `from bar 5` has it come in there, and `stop 2 beats early` rests it before the section ends |
| `// drummer drill, busy 0.6, fill every 8` | a part for every drum of the set: see below |
| `// hook sings ah ee - oh` | a vowel for each note of a chain that plays the built-in voice; `-` holds the one before |

**Slides.** `// bass slide 0.1` has every note of the bass glide from the one before it, over
so many beats (0.1 if it does not say, 4 at most). A line can be about some notes only:

```
// bass slide 0.1 notes 2 5             the 2nd and 5th of its notes, each time round
// bass slide 0.25 bars 3 to 4          a region, counted from the section's first bar
// bass slide 0.5 in chorus             a section, or several; with notes or bars or not
```

In the editor, select notes in a `seq` and press `Alt+G`, and the line is written for them;
again, and they stop. With the cursor on one note it is that note, and away from any, the whole
chain. A note that is the same as the one before has nowhere to slide from, and a chord slides
note by note. Glicol's synths cannot bend a note, so a chain of theirs that slides is given to
Glicol as an oscillator bent beside its notes, which `web` writes for glicol.org too. Sampled
instruments, the voice and Surge XT slide the whole way; a plug-in that takes MIDI's pitch wheel
(Dexed) goes two semitones at most, and some (Kars, Nekobi, and VST3 plug-ins) do not bend at
all. On Glicol's synths one section slides at one speed.

**Time signature.** `// time 3/4` puts the whole set in three: a bar is three beats, so
`seq 60 _ 60` is one beat a step, sections are bars of three, and chords, patterns, the
drummer, the bar counter, takes and MIDI export follow. Any time from 1 to 16 over 2, 4, 8 or
16 will do, up to 8 beats a bar (`6/8`, `5/4`, `7/8`). The tempo counts quarter notes. Glicol
itself knows bars of four beats alone, so it is given a tempo that makes its bar as long as
yours: a node that counts in milliseconds or Hz is as you wrote it. Changed as it plays, the set
begins afresh on the next bar line. Sharing time over Link, set **Link bar length** to match.

**The drummer.** `// drummer STYLE` writes the drums: `afrobeats`, `boombap`, `dnb`, `drill`,
`funk`, `garage`, `halftime`, `house`, `lofi`, `reggaeton`, `rock`, `techno` or `trap`.
`busy` is how much is added to the beat, from 0 (the beat alone) to 1 (0.5 if it does not
say), and `fill every 8` rolls into every 8th bar. What is added differs from bar to bar and
is the same each time the set plays. A section can have its own (`// chorus drummer trap,
busy 0.9`).

```
// drummer drill, busy 0.6, fill every 8
kick: seq 60 >> bd 0.2 >> mul 0.6
snare: seq 60 >> sn 0.15 >> mul 0.4
hat: seq 60 >> hh 0.03 >> mul 0.2
```

A chain is a drum by its name: kick (`bd`), snare (`clap`, `rim`, `sn`), hat (`hh`, `ride`,
`shaker`), `openhat` and `perc` (`tom`, `conga`, `cowbell`), and `drums` or `kit` is all of them
where it plays an instrument with a kit on it (`// drums plays sfz drums`). Each keeps its own
sound and pitch, whatever the section's key. A drum built another way is named by the seq that
strikes it, where a lower note is a softer hit: `// drummer drill, kick ~kt, snare ~st, hat
~ht`. A chain's `in` line goes over the drummer: notes or a pattern in place
of his part, or his part faster or slower.

* A line can name several chains (`// c1 c2 follows chords`). A section's line wins over one
  for the whole set, and each section's chords and patterns begin on its first bar.
* The chain has to start `seq … >> sawsynth …` (or another synth, a drum or `sp`), with
  `speed` before it or not. A chord counts as one note to `vel` and `len`.
* It works on Glicol's synths, plug-ins, SFZ instruments and the voice alike, and the piano
  roll, MIDI export and renders have the notes as they are played. The code keeps the lines:
  only Glicol is given the notes. `susynth web` writes them out for glicol.org.
* Changed as it plays, a part keeps its place. One that gets more or fewer voices than it had
  begins them on the next bar line. A chain the lines shape plays no chords by hand on Glicol's
  own synths where it has several voices (a plug-in, an SFZ instrument or the voice does).
* `check` says a line it cannot follow, and why.

None of this is Glicol's: the lines are read and worked out in `kit/score`, which is
given a language's comment mark and its notes and nothing more, so a set in another language
could have them too.

### 7. Add effects

"Effects" means two things here. Glicol has effect nodes of its own, which come
with the Glicol module and are what this step uses. The effects named in a comment line (`// keys through
reverb`) are the Sonic Pi module's: see [effects from the Sonic Pi
module](#effects-from-the-sonic-pi-module).

Glicol's effects are nodes after the sound: `lpf` and `hpf` (cutoff in Hz, then Q), `plate` (a
reverb), `delayms` (a delay, mixed back in with `mix`), `envperc` (a percussive envelope),
`mul` and `add` (levels and ranges) and `pan`:

```
~lead: seq 72 _ 75 79 >> trisynth 0.01 0.2 >> mul 0.2
~echo: ~lead >> delayms 375 >> mul 0.4
lead: mix ~lead ~echo >> plate 0.3
```

For plug-in effects, see [effect plug-ins](#effect-plug-ins).

### 8. Find sounds

Open the Sounds page (`Alt+m`, Sounds). Glicol's nodes are in groups (oscillators,
sequences, synths, drums, effects, mixing, samples), then the sample banks, SFZ instruments
and plug-ins. Groups fold open and shut with `←` / `→`. Each has a line on what it does;
`Enter` plays its example: Glicol makes two bars of it on the side and plays them once,
beside whatever your set is playing (`^G` cuts it short). `i` puts the example at the end of
your set. `Esc` returns to the editor.

The first two groups are **presets**: whole sounds, a few lines of Glicol each, to start
from and change. Eighteen come with the program (sub, acid, reese and plucked basses;
square, saw and soft leads; a warm pad and a drone; electric-piano chords and stabs;
bells; an arpeggio; kick, snare, hats and an 808 beat; a noise wash). `Alt+z` in the
editor opens the page at them. `i` puts one at the end of your set; where your set has a
chain of the same name already, the preset's chains are given names of their own
(`acid_2`), so it plays beside what is there.

`Alt+Z` saves a sound of your own: with the cursor on a chain, it asks for a name and
writes the chain, the chains it uses (its `~lfo`, the voices it mixes) and the comments
about it into your presets folder. It is then under **Your presets** for every set. `x`
there deletes one (asked twice); saving under a name you have used is refused unless you
end the name with `!`. A preset is a plain `.glicol` file, so presets can be copied
between computers or sent to someone.

![The Sounds page: the presets first, each a whole sound with what it is, then your own presets and Glicol's nodes in groups; under the list, what the preset under the cursor is and how many chains it has](screenshots/sounds.png)

### 9. Play samples

`sp` plays a sample on each step of the `seq` before it. After `susynth samples install tr808`:

```
drums: seq 60 _ 60 _ >> sp \tr808_bd >> mul 0.6
fill: seq _ _ _ 60 >> sp \tr808_bd_3 >> mul 0.4
```

* **No samples come with susynth or with its modules.** Glicol's own (`\808bd`, `\guitar` and the
  rest that glicol.org loads) have no licence stated for them, so the Glicol module does not
  have them. Its repository has some by other makers as an
  [add-on](https://github.com/CurtisD4q/susynth-glicol-module/tree/main/addons), under names of
  their own.
* **A sample that is not there is silent.** The rest of the set plays, the log says which
  samples there are none of, each with its line, and nothing else plays in the place of one.
  `check` counts it as a mistake. Put a file of that name in the samples folder and run the set
  again: it is heard.
* **Your own:** put `.wav` or `.flac` files in the samples folder (shown on Settings; by
  default `~/.local/share/susynth/samples`). A folder `kit/` becomes `\kit` (its first
  file), `\kit_1`, `\kit_2`, … for the others. A file is named as glicol.org names one dropped
  on it, so code written there finds it: `My Kick.wav` is `\my_kick`, and `kick-1.wav` is
  `\kick-1` or `\kick_1`.
* **From the web:** a set written for glicol.org can name a sample on the web,
  `##addSampleFiles("kick", "https://example.com/kick.wav")#`. The first time a set asks for one
  from a site, you are asked whether sets may fetch from that site; nothing is fetched until
  you say yes. It is then fetched once, checked to be a sound (WAV or FLAC, up to 32 MB) and
  kept in the samples folder as `kick.wav`; `fetched.json`, in the folder above, says where each
  came from. A file you put there yourself is never written over. **Fetch samples from** in Settings shows the sites you have allowed, and forgets them.
  `render -fetch` and `check -fetch` allow it for the one command.
* **Free libraries:** `susynth samples packs` lists three free (CC0) libraries, and
  `susynth samples install tr808` downloads one: the TR-808 (13 MB), the Versilian
  Community Sample Library or VSCO 2's orchestral recordings.

**Split a song.** With the stem separator added (see [Install](#install)),
`susynth stems song.mp3` splits a song into drums, bass, vocals and the rest, on this
computer, and puts them in the samples folder as `\song_drums`, `\song_bass`, `\song_vocals` and
`\song_other`. `--only vocals` makes that stem and everything but it (`\song_no_vocals`).

**Fit a sample to the tempo.** A loop recorded at another tempo can be stretched to a number
of beats, keeping its pitch:

```
// fit \guitar 4 beats
// fit \vocal 8 beats tones          (here \vocal stands for a sample of your own)
riff: seq 60 >> sp \guitar
```

It is cut at its hits and each hit's attack kept as recorded (good for drums), or with
`tones` stretched as a melody (voices, chords, whole mixes). It is made again when the
tempo changes. `render -raw` and `bench` play samples as they are, unfitted.

**Put its hits on the beat.** Add where they are to go, and each hit is moved to the nearest
such place, its attack as it was: `4ths`, `8ths`, `16ths`, `32nds` or `triplets`. A percentage
moves them only that much of the way, to keep some of the playing's feel:

```
// fit \guitar 4 beats to 16ths
// fit \vocal 8 beats tones to 8ths at 60%
// fit \take to 16ths                     a recording the set makes: its beats are known
```

**Play it in slices.** A loop or a recording can be cut up, for a `seq` to play the pieces in
any order. Each note is a slice: 60 is the first, 61 the second, and past the last they come
round again:

```
// chop plays slices of \giveit           a slice for each of its hits
chop: seq 60 62 61 _65 >> sp \giveit
```

`// chop plays 8 slices of \vocal` cuts so many equal ones instead, which suits a sample that
is one long sound.

The log says how many slices there are, and on which beats they lie in the sample. A sample
that a `fit` line stretches, or a `record` line records, is cut as it then is, so its slices
keep the tempo. Slices are notes like any others: patterns, `X in SECTION` lines, swing and MIDI
export work on them.

Files at any sample rate are converted to 48 kHz once, when they load. A sample the code
names that cannot be found is said, with its line, and is silent.

### 10. Watch the piano roll

Press `Alt+r` then `2` to swap Tracks for a live piano roll:

* time runs left to right, and the bright line a quarter of the way in from the right is
  *now*: what has played is to its left, and to its right, in a darker shade, the notes each
  chain's `seq` is still to play, about two bars of them, so you see them coming
* pitched notes sit on a grid of octaves, with each row named down the left; drums and
  samples get their own lanes underneath
* each chain has its own colour (key along the bottom), and muted chains turn grey
* dashed lines mark the beats, bold ones the bars
* a note lasts as long as its synth sounds (the `sawsynth`'s attack and decay), up to the
  next note from the same chain

Left of the line it shows what Glicol actually played, so it is a quick way to see what `choose`
is doing. Right of it is a forecast from the code: a change of code or section, or a mute,
changes what comes, and a chain's notes show coming once it has played one. A
`seq` that only steers something (a sequence of cutoffs, say) is not shown as notes. The
roll is also a page of its own, and the **Piano roll motion** setting chooses smooth scrolling
or whole steps.

![The piano roll beside the code: the melody, keys and bass on a pitch grid, the hats, kick and snare in lanes of their own](screenshots/pianoroll.png)

![The piano roll page: what has played left of the line, and the next two bars of each chain's seq to its right, darker](screenshots/roll-ahead.png)

### 11. When something goes wrong

* **Code Glicol refuses** (a typo, a node it does not know, a `~reference` to a chain that is
  not there): nothing changes and the music plays on. The line is marked in red and the
  reason is under the code in plain words, with a guess where a node name looks misspelt
  (`sawsinth`: did you mean `sawsynth`?).
* **Code that would make Glicol itself fail** is refused the same way, because it is tried on
  a second copy first. (`pan` with a number, which Glicol 0.13.5 fails on, plays as it does on
  glicol.org:
  `pan 0.3` is given to Glicol as `pan ~zpan1`, with a `~zpan1: sig 0.3` chain added after your
  last line, so every line and every heard chain stays as you wrote it.)
* **Samples that are missing** are all named at once, each with its line, and the set plays
  without them.
* **A note far out of range** makes Glicol give samples that are not numbers. They are played
  as silence, and the log counts them.
* **A comment that nearly says something** (`// bmp 120`, `// secton intro 4 bars: all`) is
  named on the message row and in the log, with its line and what it was probably meant to be;
  the rest plays.
* **A chain taken out of the code** stops at the next bar, as Glicol does it.
* `Alt+l` opens the session log in the right-hand pane: errors, what Glicol refused and what
  susynth did, with the time.

![A typo on line 8 is marked in red with Glicol's reason under the code, and the set plays on as it was](screenshots/error.png)

### 12. Save, record and export

* `^S` saves the set (a `.glicol` file), and asks before it writes over another; `^O` opens one. The Sets page lists them.
* **The song's state.** `^S` also saves what belongs to the song and is not its code, in a
  file beside the set: `mytrack.glicol` has `mytrack.state`. `^O` opens it with the set. The
  set itself is never changed by this, so it still plays anywhere Glicol does.

  | In the state file | What comes back when the set is opened |
  |---|---|
  | The mix | the master mixer, and each track's fader, mute and filter: a track begins there every time it starts |
  | Plug-in sounds | each plug-in's own saved sound, and your favourite controls |
  | Settings | the tempo (for a set with no `// bpm`) and whether changes are heard on the bar or at once |
  | The view | the cursor, the scroll and the pane beside the code |
  | Undo history | `^Z` goes back through what you did before you saved (the newest megabyte of it) |

  A set with no state file opens with the mixer and settings as they are, and you are asked
  whether to load a state file from somewhere else: say yes and type its path, or the
  folder it is in. That file is read and left where it is; the next `^S` keeps the set's own
  copy. On the Sets page, `s` turns the question off and `o` opens a state file together
  with the `.glicol` file of the same name beside it (a state file holds no music, so
  without its set nothing is opened). What does not fit the set is left out and counted: a
  track the set has no chain for, and the cursor and undo history when the set's text has
  changed since. `susynth render` uses the saved mix. Performing from the set list
  takes a set's track mix and plug-in sounds, and leaves the master mixer and settings as
  the performer has them. Nothing is asked when the last set is reopened at start-up.
  A state that cannot be read (a later susynth wrote it, or it has a mistake in it) is kept
  in `mytrack.before.state` by the first `^S`, before the new one is written.
* **Two susynths at once.** You can have two open, in two terminals, on the same set and the
  same settings.
  * *The set:* what one saves the other takes in, or asks about if it has unsaved edits.
  * *The song's state:* a part of it (the mix, the kept mixes, the settings, the plug-in
    sounds, the favourite controls) that only one of them changed stays as that one saved it.
    When both changed one, the last `^S` is what `mytrack.state` holds, and the state it
    replaced is kept in `mytrack.before.state`: to have it back, close the set and give it
    the first one's name. The undo history and the view are the last one's.
  * *The settings:* each keeps what the other changed. Where both changed the same one, the
    last is kept. A theme or a setting changed in one is seen in the other at its next start.
  * *Recordings* begun in the same second are two files: the second's name ends in `-2`.
  * *OSC in* and a MIDI device named by its path can be had by one at a time. The other says
    so in its log (`Alt+l`) and goes on without; your setting stays on. So it does where a
    MIDI device is unplugged, or the host of OSC out is not found, when susynth starts: it is
    used again at the next start that finds it.
* **Export the sound.** `Alt+X` writes the song's sound to a file, from its first bar, for
  as many seconds as you say (a song of sections that ends is offered at its own length).
  The file's name says the format:

  | Ending | What is written | Needs |
  |---|---|---|
  | `.flac` | every bit of the sound, in a quarter to a half of the room a WAV takes (24-bit, 48 kHz) | nothing |
  | `.wav` | every bit of the sound (24-bit, 48 kHz) | nothing |
  | `.mp3` | 192 kbit/s, small enough to send | `ffmpeg` or `lame` installed |

  A FLAC decodes to the very samples the WAV has. The export plays silently in a second
  Glicol while the music goes on, with the mix as it is now (the master mixer, and each
  track's fader, mute and filter) and the plug-ins' sounds as they are, and says where the
  file is when it is done; the Recordings page lists it. An MP3 is made by `ffmpeg` (or `lame`) from that sound; on a
  computer with neither, it is refused before anything is rendered, and FLAC and WAV still
  work. `susynth render -o song.flac` (or `.mp3`) does the same from a shell, with
  `-stems` giving a file of that format for each chain. `^R` still records what you play
  live, as a WAV.
* **Master it to a loudness.** A set says how loud its export is to be in a comment:

  ```
  // master -14 lufs
  ```

  The number is the loudness of the whole song in LUFS, as streaming services and
  broadcasters measure it (ITU-R BS.1770): about `-14` is what music is streamed at, `-9` is
  a loud master, `-23` is television. With that line, `Alt+X` and `susynth render`
  measure the song once it has all been played, turn it up or down to the loudness, and
  hold its peaks under -1 dB with the master's limiter (`// master -14 lufs peak -2` asks
  for another ceiling; it is the true peak, between the samples, that is held). The limiter
  is pushed by 8 dB at most: a song whose peaks stand further above the rest than that is
  left quieter than asked, and is told so, with what to do (turn the quiet parts up, or the
  loud hits down). Without the line a song is exported as it plays. Either way the export
  says how loud the file is and how high it goes: `-14.0 LUFS, true peak -1.0 dBTP`.
  `render -master -16` masters to another loudness, and `-master off` to none; with
  `-stems` nothing is mastered, so the stems add up to the mix. While you play, the Mixer's
  MASTER row shows the loudness of the last three seconds, to mix by. The comment changes
  nothing of the sound as it plays live: on glicol.org it is only a comment.
* **Say what the file is.** A set's title, artist and album are three comments, and an
  exported FLAC or MP3 carries them as its tags (a WAV has nowhere players agree to look):

  ```
  // title Night Drive
  // artist Curtis
  // album Demos
  ```

* **Pack a song.** `Alt+P` puts the song and what it needs into a file, twice.
  `mytrack.to-share.glicolpack` is to give to others: it has the song as it is now, and
  nothing of what you typed and took back, nor of chains and plug-ins that are
  gone (but a sound file susynth cannot read goes in as it is). `mytrack.working.glicolpack` is to keep, or to go
  on with on another computer: it has your undo history too. In each are
  the set as the editor has it, its state, and the sample files it
  plays from your samples folder (every file of a bank it names, and the address a fetched
  sample came from, so it is not fetched again). `^O` with the pack's path unpacks it: the
  set and its state into the sets folder, the sample files into the samples folder, and
  the set is opened. Nothing that is there is written over: a set whose name is taken (by
  a set, or by a state or a sound file left where one was) gets a number after its name, and
  a sample file of yours with the same name and another sound is kept, and named. When you
  have that very set already, the state and the sound file you have beside it are kept, and
  it says so. A pack cannot hold plug-ins, SFZ instruments, a preset file of your own that
  the set names and your library does not have (`k` on the plug-in's presets puts it there)
  or what a set records as it plays (`// record`), and a sample a module brings
  needs no carrying; what it leaves out is listed when it is made and again when it is opened. A pack is a zip file with a list
  of its files (`pack.json`); one that holds anything else, or is damaged, is not opened.
* **Template sets.** The sets folder starts with five whole songs to play, read and change,
  each with comments that say what its lines do: `template-house`, `template-techno` (an acid
  line whose filter moves by itself), `template-ambient` (no drums: drones, bells and
  reverb), `template-dnb` and `template-lofi`. Open one with `^O` and run it with Alt+Enter;
  save it under a name of your own to keep your changes apart. They are added once: one you
  delete or change stays as you left it.
* `^O` also opens a `.glicol` file anywhere on your computer: type its path instead of a name
  (`~/songs/dark trap.glicol`, `/media/usb/set.glicol`, `./groove`; `.glicol` may be left
  off), and Tab completes it, folder by folder. `^S` then offers that path, so the set is saved
  back where it came from; a path typed at `^S` saves there. Only a set in the sets folder is
  opened again by itself at the next start.
* `^R` starts and stops recording what you hear to a 24-bit WAV; the Recordings page lists
  them.
* `Alt+x` exports a MIDI file. The set plays silently in a second copy of Glicol, so the
  music keeps playing.
* Without the editor: `susynth render -seconds 60 set.glicol` writes a WAV, `-stems`
  also writes one for each chain (`set.bass.wav`, …), lined up with the mix and adding up to
  it, and `susynth midi -seconds 60 set.glicol` writes a MIDI file: one track a chain,
  drums on channel 10. `render -raw` gives Glicol's own sound, before the mixer (and
  without plug-ins). After a render, a line for each plug-in says what it did: `Nekobi (bass):
  played 412 notes`, `ZamDelay (pluck): ran 2790 blocks`; one that would not load, crashed or
  was late is a warning. `render -levels` adds a table of how loud each track was in each
  section (as its fader leaves it, before the master), to balance a set from one render. Its
  last columns are each track's peak (its highest sample, in dB, with a bar) and its crest
  (how far its peaks stand above its level: a hat's is over 20, a pad's about 6). The
  limiter holds down the highest peaks, so the track with the highest peak is what keeps a
  mix from being made louder.

### 13. Perform a set list

On Sets, choose a set and press `a` to add it to the set list. On Perform, reorder with `[`
/ `]` and press `Enter` to go live with a set. During a show, `Alt+n` and `Alt+p` move to the
next and previous set.

A set can be in another language than the one playing, where you have added its module. What
plays then goes on until that language is ready and has taken the set. It stops, and the new set
starts. A mistake in the new set is marked, and the music goes on. Two languages are not mixed.

To blend from one set into the next, mix it in instead: `i` on Perform, or `Alt+i` for the
next set in the list. It comes in on the next bar.

1. The new set starts beside the one playing, with every chain muted. That one becomes the
   **old set**: its tracks are named `old/…` and keep their faders, mutes and filters.
   Glicol has one set of names, so the old set's chains are renamed inside the engine; both
   sets can have a `bass`.
   It sounds as it did, in the key and at the level of the section it is in, but for four things:
   both sets play at the new set's tempo (if it names one), a bus that both have is the new set's,
   the old set's song stops at that section, and a loop written longer than a bar (`speed 0.5`)
   begins again from its top. A chain the section leaves out stays silent, and is shown muted.
2. Bring the new chains in one at a time with `Alt+u` and a track number.
3. Lower or filter the old chains as you like, or press `Alt+o` to fade the whole old set out
   over 2 bars. It stops when the fade ends.

A Sonic Pi set can't be mixed in yet, nor another set into one: susynth says so, and what plays goes on.
`Alt+n` starts it in place of what plays.

![night-swim mixed in beside harbour-lights: the old set's tracks are marked as such, and the new drums and clap have been brought in while its pad and bass wait, muted](screenshots/mixin.png)

## Play a Sonic Pi set

A file that ends in `.rb` is a set in [Sonic Pi](https://sonic-pi.net)'s language: Ruby, with words such as `play`, `sleep` and
`live_loop`. The [Sonic Pi module](https://github.com/CurtisD4q/susynth-sonicpi-module) plays it, from its version 0.2.0 on, with
Sonic Pi's synths, samples and effects: [how to add it](#add-the-modules). Sonic Pi itself is not needed. Linux only, for now.

**A first loop.** Put this in a file called `first.rb`, and open it with `susynth first.rb`:

```ruby
use_bpm 100

live_loop :drums do
  sample :bd_tek
  sleep 1
end

live_loop :tune do
  use_synth :tb303
  play :e3, release: 0.2, cutoff: 90
  sleep 0.5
  play :g3, release: 0.2, cutoff: 80
  sleep 0.5
end
```

`Alt+Enter` plays it and `^G` stops it (not `Alt+r` and `Alt+s`, as in Sonic Pi). If you have not met Sonic Pi:

* `live_loop :drums do … end` goes round for ever, and has a name. Each is a **track**, with its own fader, meter and steps. What plays outside a loop is the track `main`.
* `play :e3` is a note: a name, or a number (`play 52`). `sample :bd_tek` is a recording. What follows, as `release: 0.2`, says how.
* `sleep 1` waits a beat. Without one, everything in a loop sounds at once, and a loop with none at all is stopped.
* `use_bpm 100` is the tempo. It is 120 if you do not say, as in Sonic Pi since 5.1. Before, it was 60: a set that was written for an older Sonic Pi and names no tempo wants `use_bpm 60` at its top, or it plays twice as fast. A line of susynth's own, `# bpm 100`, sets it too, where the code names none.

[Sonic Pi's tutorial](https://sonic-pi.net/tutorial.html) teaches the language from the beginning, and what it teaches plays here but for what is named below. Some of the
sounds it uses most, such as `:loop_amen` and `:bd_haus`, are among those that are left out: they are silent here. A sample of your own by that name plays instead.

**Change it while it plays.** Edit a line and press `Alt+Enter` again. As in Sonic Pi, a loop you changed plays the round it is in to its end, and the next round is the
new one; the others play on, and a loop that is new begins when the run comes to it. **Changes heard** in Settings makes no difference to that. If the new version has a mistake, you read why, with its line, and the one that worked
plays on. Otherwise than in Sonic Pi, a loop you take out of the set stops, and what plays outside a loop begins again. A synth or an effect that you change *above* a loop is heard when the loop begins anew, and you are told so.

**Effects** go round what they are for. They can lie in each other, and `control` changes one, or a note, as it sounds:

```ruby
use_bpm 90

with_fx :reverb, room: 0.8, mix: 0.4 do
  live_loop :pad do
    with_fx :slicer, phase: 0.25 do
      s = synth :saw, note: :a2, sustain: 6, release: 2, cutoff: 60
      control s, cutoff: 100, cutoff_slide: 6
      sleep 8
    end
  end

  live_loop :bells do
    play scale(:a4, :minor_pentatonic).choose, release: 0.5, amp: 0.6
    sleep 0.5
  end
end
```

**Your own samples** are played by their file's name. Put `break.wav` in [the samples folder](#9-play-samples), and:

```ruby
use_bpm 120

live_loop :chopped do
  sample :break, beat_stretch: 4, slice: rand_i(16), release: 0.05
  sleep 0.25
end
```

`beat_stretch: 4` fits it to four beats, and `slice:` plays one of sixteen pieces of it.

**The desk, in comments.** What this page says of comment lines holds for a `.rb` set too, with `#` for `//` and *loop* for *chain*. They are
susynth's own, and Sonic Pi passes over them:

```ruby
use_bpm 100

live_loop :drums do
  sample :bd_tek
  sleep 1
end

live_loop :keys do
  play_chord chord(:c4, :major7), release: 1.5
  sleep 2
end

# drums level 0.9
# keys through echo phase 0.75 mix 0.3
# keys ducks under drums 0.5
# bus hall reverb room 0.9
# keys sends 0.4 to hall
# move 16 level drums 0.4 over 8
# keys plays sfz piano
```

The last line gives the loop's notes to an [SFZ instrument](#sfz-instruments-without-a-plug-in) (`susynth instruments install piano` fetches it);
`# keys plays Surge XT` gives them to [a plug-in](#play-instrument-plug-ins). Until it is there, Sonic Pi's own synth plays, and that is said. A loop that
plays an instrument goes by the comments' effects, and not by a `with_fx`.

**From the shell,** as for any set: `susynth check first.rb` says what is wrong in it, `susynth render -seconds 30 first.rb` makes a WAV, and with
`-stems` one for each loop. `check` names each sound that is left out, and passes: the set plays without it.

**MIDI and OSC.** MIDI (`midi :e3`) goes to the output chosen in Settings, whatever port the set names. OSC (`osc "/go", 1`) is off until you turn on *OSC from sets* in Settings. A render sends neither.

**What is not as in Sonic Pi**

* **Some sounds are left out,** because no clear licence was found for them: 22 synths, among them `:blade`, `:hoover`, `:tech_saws`, `:kalimba`, `:rhodey` and the
  `:sc808_` drums, and 11 samples, among them `:bd_haus`, `:loop_amen` and `:loop_breakbeat`. Such a one is silent, nothing plays in its place, and the
  set tells you, at its line. A sample can be your own: a file by its name in the samples folder plays instead.
* **Chance falls otherwise.** `rrand`, `choose` and `shuffle` give the same each time, as in Sonic Pi, but not the same as Sonic Pi: its tables of random numbers name no
  licence, so the module has its own. If Sonic Pi is installed on this computer, or lies in the folder `sonicpi-tables`, its own tables play, and the notes are
  Sonic Pi's. [The module's page](https://github.com/CurtisD4q/susynth-sonicpi-module/blob/main/language/README.md#random-numbers) says how.
* **Each loop has an effect of its own.** Two loops in one `with_fx` go through one each, since each is a track. It sounds the same but for the effects that go by loudness,
  such as `:distortion` and `:compressor`, and the set tells you of those.
* **Not there yet:** a section of a song has no tempo of its own in a `.rb` set (`# chorus tempo 140` does nothing), `onset:` plays the whole sample, `stretch_mode:` is silent, and `live_audio` and `use_bpm :midi` do nothing. Each is said.
* **An option that is out of its range** (`pan: 2`) ends the loop in Sonic Pi. Here it plays on, and the set tells you, once.
* **A set is shut in.** It has no files, no network and no programs, so `run_file` does not work. A sample by its path, as `sample "~/loops/break.wav"`, is
  the one named `break` in your samples folder; if there is none it is silent, and that is said.

[The module's page](https://github.com/CurtisD4q/susynth-sonicpi-module/blob/main/language/README.md) has the whole list.

## Mix

### Mix while you play

From the editor, without leaving the code:

* `Alt+u`, then a track number, mutes or unmutes it.
* `Alt+k`, then a number, silences that track (take its chain out of the code to end it).
* `Alt+s`, then a number, solos a track; `Alt+s` then `0` clears solo.
* With the cursor in a chain, `Alt+-` and `Alt+=` lower or raise its level, and `Alt+,` and
  `Alt+.` close and open a low-pass filter on it (`Alt+<` / `Alt+>` in big steps), like the
  filter knob on a DJ mixer.

### Choose a track from the Tracks pane

Press `Alt+c` and the Tracks pane takes the keys. `↑` `↓` choose a track, `←` `→` move its
level, `0` puts it back at 100%, `u` mutes, `s` solos, `,` `.` close and open its filter, `k`
silences it, `e` puts the editor's cursor on its chain and `p` opens the chain panel for it.
`Esc` gives the keys back. `^G`, `^P` and `^R` still work.

### Edit a track's notes as steps

With a track chosen, `Enter` (or `Tab`) goes into its steps: a cell for each word of the
chain's `seq`, shown at the foot of Tracks by note name, with the step that is playing lit.

| Key | In the steps |
|---|---|
| `←` `→` | another step (`Home`, `End` the first and last) |
| `Space` | put a note on the step (the note before it, to start from), or take it off |
| `↑` `↓` | the note up or down a semitone; with `Shift`, an octave |
| `+` `-` | louder or quieter |
| `,` `.` | half as long, twice as long |
| `g` | slide into this note, or stop |
| `x` | clear the step |
| `c` `v` | copy the track's steps; paste them onto the track chosen |
| `{` `}` | half the steps (where every second one is a rest), twice the steps, each note where it was |
| `e` | the chain in the code |
| `Esc` | back to the tracks |

Every change rewrites the chain's `seq` in the code, or its `// bass vel`, `// bass len` or
`// bass slide` line, as one edit that `^Z` takes back; while the set plays, it is run and
heard as any change is. Typing the notes does the same, and the steps show it. Click a step to
go to it, click it again for `Space`, and turn the wheel over it to move its note; right-click
lists the keys. In Tracks' own window (`Alt+v` then `1`) the steps work the same.

What the steps cannot say is shown and locked, with the reason: a step written as several notes
(`_60_62`, shown as `≡`), and a chain whose notes come from a pattern, the drummer, an arpeggio
or the chords, or from another chain's `seq`. A chord shows as one step: its notes are side by
side chains, each with steps of its own. Levels, lengths and slides are counted by note: when a
step's note is put in or taken out, the chain's `vel`, `len` and `slide` lines are moved along
with it, so each stays with its note (a `vel` or `len` of fewer words than the chain has notes
is a pattern that goes round, and is left). A track shows here once it is playing.

![The Tracks pane with the bass chosen and turned down to 85%, and the snare muted: each track with its meter, M and S, what it last played and the bar's steps](screenshots/tracks.png)

### Change what the right-hand pane shows

Press `Alt+r`: a pop-up lists the tools. Press a number (or move with `↑↓` and press Enter, or
click one):

![Alt+r: the tools that can be beside the code, in a pop-up](screenshots/menu.png)

Everything that asks you to choose one of several things lists them this way, in the same
style as the rest of the frame: `Alt+v` (a new window), `Alt+K` (the MIDI devices), `Alt+u`
`Alt+s` `Alt+k` (the tracks, by number), `Alt+g` (the sections), `g` on the Mixer (the kept
mixes), and on the MIDI device `m` (the chain the keys play) and Enter (what a pad or fader
does). The keys are the ones they always took; a list whose answer can also be typed ends in
`t`, which asks along the bottom row as before. Nothing waits while a menu is open: the set
plays on. Names, numbers and paths are still typed along the bottom row.


| | |
|---|---|
| `1` | Tracks |
| `2` | the piano roll |
| `3` | the Mixer |
| `4` | the log |
| `5` | Sounds |
| `6` | Plug-ins |
| `7` | the arrangement (`Alt+A` shows it and gives it the keys) |
| `8` | automation (`Alt+W`) |
| `9` | the MIDI device (`Alt+K`) |
| `c` | the chain panel (`Alt+C` shows it and gives it the keys) |
| `s` | the song panel (`Alt+N`) |
| `w` | the sample panel (`Alt+E`) |
| `0` | nothing: the code alone, the whole width |

`Alt+r` then `+` or `-` steps through them. The choice is kept between runs (it is also the
**Play page** row in Settings). The Help page lists them too, in its Layout pane.

Tracks, the piano roll, the Mixer and the log each have four layouts, and which one shows
depends only on the room the tool has, so a tool looks the same beside the code, on its own
page and in a window of its own.

### The Mixer page

A channel strip for every chain that is heard, then the master. Each strip has its fader, a
meter beside it (green, amber from -12 dB, red from -3 dB), mute, solo, its filter, its
effect plug-ins and what plays it.

* `←` `→` choose a strip, `↑` `↓` move its fader, `u` mutes, `s` solos, `,` `.` close and open
  its filter, `0` puts the fader back at 100%, and `l` ties a knob on your MIDI controller to
  it ([MIDI learn](#midi-out-and-midi-learn)).
* The **master** is last: its fader is Volume and its meter the output, and it says how many
  decibels the limiter is holding the mix down by. `Tab` moves to the master's controls:
  Drive into the limiter, a high-pass and low-pass for the whole mix (in Hz, as Glicol's
  `hpf` and `lpf`), mono, swapped channels and the limiter switch. A move writes them as
  `// move BEAT mixer volume|drive|hpf|lpf|mono|swap|limiter VALUE` (hpf and lpf 0 is off).
* On a smaller screen the desk slims, and below that each strip becomes a row.

The limiter looks 1.5 ms ahead and turns the level down smoothly before a loud moment, so loud
mixes do not distort.

![The Mixer: a strip for each chain, with what it last played, its effects and sends (bass ducks under the drums, keys and melody send to space), then the space bus's strip, the master and its controls](screenshots/mixer.png)

### Keep a mix, and go back to it

On the Mixer, `k` keeps the mix as it stands under a name (the master's controls, and each
track's fader, mute and filter), and `g` goes back to one: a quiet verse and a loud chorus,
or two mixes to compare. `g` then `-name` forgets one. They are saved with the song's
state, by `^S`. A line of the set goes to one at a beat, all at once, and a glide after it
goes on from there; a script goes to one with `susynth send /mixer/snapshot chorus`:

```
// move 16 snapshot chorus
// move 32 snapshot verse
```

The mixes are in the song's `.state` file, not in the set: a set played without its state
says that the mix is not kept, and plays on.

### Write your moves as code

`Alt+w` writes the moves you made by hand at the end of the set, as comments that make them
again: a track's level, filter and mute, the master's controls and plug-in controls, from the
keys, the Mixer or a learnt MIDI knob. A control that was swept is written as one glide:

```
// 4 live moves, written with Alt+w: they play again from the bar this runs on
// move 1 level drums 0.75
// move 2.5 filter bass 1200 over 1
// move 4 mute keys on
// move 6 set "Surge XT" "Cutoff" 0.4 over 1
```

A level is a fader's, from 0 to 1.5 (150%); one past 1.5 plays at 1.5, and `check` says so.
`// drums level 0.75` is a chain's level for the whole song, the same as a move at beat 0.

**A chain's gain.** `// lead gain +6 dB` makes all of a chain's sound louder or quieter, from
-24 to +24 dB, on top of its fader (which stays 0 to 1.5, for hands and moves). It is how a
plug-in or SFZ instrument is lifted or lowered: a `mul` on such a chain scales only the
Glicol synth it stands in for, which is not heard. On a chain of Glicol's own it is the same
as a `mul` at its end. It reaches the buses the chain sends to, group lines take it (`// c1
c2 c3 gain -3`), a sound file can say it (`lead gain +6`), and `check` says a gain past 24 dB
or for a chain the set does not have.

**Edit them as points.** `Alt+W` shows one control's moves beside the code, as a curve
over the beats and a list of its points, and gives it the keys: `↑` `↓` choose a point,
`←` `→` change its value (a level by 0.05, a filter by a quarter of an octave, a mute on
or off), `[` `]` move it a beat earlier or later (`{` `}` by a quarter), `o` and `O` make
its glide a beat longer or shorter, `Enter` types its beat, value and glide, `n` adds a
point four beats on, `x` deletes one. `Tab` goes to the next control, and `a` adds one
that has no moves yet: `level drums`, `filter bass`, `mute keys`, `mixer volume`, or
`set "Plug-in" "Control"`. Each key writes the move's own line.

![The automation editor on the pad's level: a curve over nine bars, quiet at first, rising over eight beats from bar 3 and falling to 0.7 at bar 7, with its three points listed; the point at beat 8 has just been turned down to 0.95, which line 20 now says](screenshots/automation.png)

The number after `move` is the beat, counted from the bar the set starts on; `over` is a
glide in beats. The moves play when the set first starts, or when they are new or changed:
running the code again for another reason leaves your faders where they are. Being comments,
they are ignored by Glicol on glicol.org.

![Alt+w after a few moves: the drums pulled down and up again, the bass's filter swept down, the keys muted; a quick sweep is written as one glide](screenshots/moves.png)

### Effects from the Sonic Pi module

Effects that Glicol has no node for come from the **Sonic Pi module** (*Modules*, below):
susynth itself holds none, and a set that asks for one when that module is not added is not
played. With the module added, a comment puts a chain through one, as it does a plug-in.
Its options follow as words and numbers:

```
// keys through reverb room 0.8 mix 0.5
// lead through echo phase 0.375 decay 4 mix 0.4
// bass through distortion distort 0.6
keys: seq 60 _ 64 _ 67 _ _ _ >> trisynth 0.01 0.4 >> mul 0.3
```

More lines, more effects, in the order of the lines, with plug-ins among them. `filter low_cut 40
high_cut 400 res 0.3` and `pan pan -0.4` do for any chain, whatever plays it, what Glicol's own
nodes do for its synths. The Sounds page lists them all (reverb, echo, ping_pong, distortion, bitcrusher, flanger, wobble, slicer,
tremolo, compressor, ring_mod, krush, octaver, pitch_shift and the rest) with an example
each. Times are in beats: `phase 0.375` is three eighths of a beat at any tempo.
Frequencies are in Hz, as Glicol's own `lpf` takes them (`// bass through wobble cutoff_min
200 cutoff_max 2000`), and a note is a MIDI note, as in a `seq`. An effect's own sound is
joined to the chain's by `mix`, at each effect's usual amount unless the comment says.
Glicol's own `lpf`, `hpf`, `plate`, `delayms`, `mul` and `pan` stay where they are, in the
chain; these come after all of it, and a comment that names one of Glicol's (`// keys
through lpf`) is told which node to use. The effects' sound was ported from Sonic Pi's.

### Send buses

A bus is an effect the chains share: one reverb for the band, rather than one each. It has
a track of its own, with a fader, mute, solo, filter, meter and stem, and a chain sends it a
share of its sound:

```
// bus space reverb room 0.9                 a bus on a module's effect
// bus hall through Dragonfly Hall Reverb    or on an effect plug-in
// keys sends 0.4 to space
// snare sends 0.2 to hall
```

A bus plays only its effect's sound (`mix 1`, unless the comment says); the chain's own
sound is as it was. What is sent is the chain's sound after its own effects, as its fader
leaves it: a muted chain sends nothing, and the chain's stem is without the bus. A plug-in
is one of itself, so a plug-in on a bus is not also on a chain (the line that names it
first has it). The Mixer's strip for a
chain lists its sends (`→ space`), and the bus's strip says what it is (`bus · reverb`).

### Sidechain and ducking

A chain can be turned down each time another plays, the pad making room for the kick:

```
// pad ducks under kick 0.7                 down by 70% at the kick's loudest
// pad ducks under kick 0.7 release 0.4     and back up over 0.4 seconds (0.25 if not said)
```

For a compressor's own shape, `sidechain` has an effect listen to another chain in place
of its own input: the Sonic Pi module's compressor, a compressor bus, or a CLAP plug-in with a
sidechain input (which may need telling to use it: LSP's Sidechain Compressor wants
`// set "Sidechain Compressor Stereo" "Sidechain type" 1`).

```
// pad through compressor sidechain kick threshold 0.02 slope_above 0.1 relax_time 0.2
// pad through Sidechain Compressor Stereo sidechain kick
```

The effect hears the chain as its notes and fader make it, whether or not it is muted, and
silence when it is not playing. VST3 plug-ins are not given a sidechain.

`susynth check` says what these comments get wrong: a bus sent to that the set does
not make, a chain that is not there, an option without its number. Live, the same is said in
the message row and in the log, and the rest plays. A name that no effect or plug-in here has
(`// keys through revrb`) is said too, with the nearest that there is (did you mean `reverb`?),
and the sound goes by without it.

**`check` is stricter than playing.** A mistake in one of these comments (`// bpm 120x`, a section
that names a chain the set does not have) does not stop the music: the editor and `render` leave
that line out and play the rest. `check` is there to find mistakes, so it says the line and ends
with status 1. What it calls a warning or a note, such as `revrb` above, is said and the set is
still `ok`. In a Sonic Pi set, or one in any other language that gives its notes itself, such a comment is
a warning too: the set is `ok`.

It also says when a comment nearly says something and so does nothing: a word misspelt or
in capitals (`// bmp 120`, `// Section intro 4 bars: all`, `// pad send 0.3 to hall`: did
you mean `sends`?), a tempo outside 20 to 999, a section or a move that does not go on as
one. An option an effect does not take (`// keys through reverb rom 0.8`: did you mean `room`?),
a time signature that is not one (`// time 4/x`) and `// keys pan 2`, which nothing reads, are
warnings: the set is still `ok`. A comment that is only words is left alone.

### Songs in sections

A set can be a song: sections that play one after another, each so many bars long, with the
chains it names. The others are silent while it plays.

```
// section intro 4 bars: drums pad
// section verse 8 bars: drums pad bass keys
// section chorus 8 bars: all
// song repeat
```

Glicol plays every chain all along and the sections silence the ones they leave out, to the
frame, on the bar line, so nothing restarts and every `seq` stays in step: a chain left out is
silent from the bar line's first frame, and one brought back is at its level by then, so a
kick on the line is neither let through nor softened. A chain left out
plays no notes on its plug-in or SFZ instrument and sends none out by MIDI or OSC, and
the notes its instrument holds end on the bar line, so nothing rings on into the next
section; what it sends to a bus stops there too. After the last
section the song stops, once its reverbs and echoes have had four seconds to die away, or with `// song repeat` goes round again. A song starts with the
set, or on the next bar when its lines are added while the set plays; changing a section's
chains while it plays is heard on the next bar (or at once, as **Changes heard** says).

**Steer it as it plays.** The bottom band shows the section playing (`§ verse`) and where
it goes next if that is not the next one (`§ verse → chorus`). `Alt+j` and `Alt+J` go to
the next and previous section when this one ends; `Alt+}` and `Alt+{` go at the next bar
line instead; `Alt+g` asks for a section by name; `Alt+h` holds the section playing (it
plays again and again) until `Alt+h` lets it go on. `check` says what the section lines get
wrong: a chain that is not there, two sections of one name, a section of no bars or no
chains.

![A song in its verse: the bottom band says § verse, the comments at the top make the sections, a bus and a duck](screenshots/song.png)

**A section's own tempo, key and level.** Lines under a section's give it a tempo, a key or a
level of its own:

```
// section chorus 8 bars: all
// chorus tempo 132
// chorus key +3
// chorus level +2 dB
```

* The **tempo** begins on the section's bar line, to the sample, and the section after it
  is back at the set's tempo (`// bpm`), unless it has its own. From 20 to 400 bpm.
  Glicol counts its bars from when it started, so it is started afresh on that bar line:
  everything is in step, but a slow `sin` that sweeps a filter begins its sweep again, and
  an echo or `plate` inside a chain is cut there. The Sonic Pi module's effects (`// keys through
  reverb`) and the buses are not Glicol's, and ring on across the change. While a Link
  session has the tempo, sections' tempos are left out.
* The **key** moves every note of a `seq` or a `choose` by that many semitones while the
  section plays, from -24 to +24: a last chorus a tone up is `// chorus2 key +2`. Glicol's
  drums and the chains that play samples stay as they are. The code is not changed: Glicol
  is given the notes moved, on the bar line. `check` says when a note would leave 0 to 127.

* The **level** turns every chain in the section up or down together, from -40 to +12 dB, from
  its bar line on. It is said in dB, which tells it from a chain's own (`// bass level 0.8`).

Export and `render` play the sections as you hear them, and a song's length is worked out
with each section's tempo. On glicol.org these are comments, as the sections are.

#### The panels

What the lines of a set say can also be seen and changed in panels beside the code: a chain's,
the song's and the samples'. `Alt+T` lists them, with the tools.

**The chain panel.** `Alt+C` shows everything about the chain the cursor is in, beside the
code, and gives it the keys: what plays it, its level, its effects in order, what it sends to
each bus, what it ducks under, and its arpeggio, strum, chord-following and slide, with its
meter as it plays.

| Key | On a row |
|---|---|
| `↑` `↓` | another row |
| `←` `→` | change it: a dB of level (`Shift` for 6), a step of a send, the next sound or way |
| `Enter` | choose from a menu (the sound, an effect to add, the chain to duck under), or type the number |
| `Space` | bypass the effect, or bring it back |
| `<` `>` | the effect earlier or later |
| `x` | take the row's line out |
| `[` `]` | the chain before, the next; the code's cursor goes with it |
| `u` `s` | mute or solo the chain as it plays |

The panel keeps nothing of its own. Each row is a line of the set (`// bass gain +4 dB`,
`// bass through reverb mix 0.2`, `// bass slide 0.1`), read from the code as it stands, and a
change rewrites that one line as one edit that `^Z` takes back; while the set plays, it is run
and heard as any change is. Typing the line does the same, and the panel shows it. A line that
is about several chains at once (`// bass pad slide 0.2`) is left for you to change where it is
written. Click a row to choose it, double-click for `Enter`, and turn the wheel to change it;
right-click lists the keys. `Alt+v` then `6` opens the panel in a window of its own, where the
same keys work and `Enter` steps to the next choice in place of a menu. A chain's lines in the
set's sound file are not shown here.

**The song panel.** `Alt+N` shows what the set says of the whole song, with the keys: its tempo,
its time signature, its chords everywhere and in each section, and its drummer (style, how
busy, a fill every so many bars), everywhere and in each section. `↑` `↓` choose a row, `←` `→`
change it (`Shift` for 10 bpm), `Enter` types it or opens a menu of the styles, and `x` takes
its line out. Each row is a line of the set: `// bpm 96`, `// time 3/4`, `// chords Gm Eb Cm D`,
`// chorus chords Cm D`, `// drummer trap, busy 0.7, fill every 4`.

**The sample panel.** `Alt+E` lists every sample the set plays, records, fits or slices, with
the picture of the one chosen and a mark under each of its hits.

| Key | Does |
|---|---|
| `↑` `↓` | another sample |
| `Enter` | hear it, beside the set |
| `1`–`9` | hear that slice |
| `f` | fit it to the tempo, at its own length to the nearest beat; again, not fitted |
| `+` `-` | a beat longer or shorter |
| `g` | its hits moved to the nearest 4th, 8th or 16th, or left as played |
| `t` | stretched as a melody, or cut at its hits |
| `s` | choose a chain to play its slices |
| `r` | record a new one: `take 4`, or `riff 8 from lead` for a chain's own sound |
| `x` | not fitted |

These write the set's `// fit`, `// record` and `// CHAIN plays slices of` lines. A sample the
set records has no picture here, and is not heard from here.

**The tools menu.** `Alt+T` lists what is otherwise a command in a shell, and runs it beside
the music: a set made from a MIDI file (it goes in your sets folder), a song split into stems
(with the add-on; they go in your samples folder and are read at once), the set written for
glicol.org (beside your recordings, as `NAME.web.glicol`), and the chains' levels balanced (in
the saved set's file, from where the change is taken in). It also lists the panels and their
keys. Each of the three panels opens in a window of its own from `Alt+v`.

#### The arrangement

**The arrangement.** `Alt+A` shows the song as a grid beside the code and gives it the
keys: a column for each section, with its bars, tempo, key and level, and a row for each chain,
marked where it plays. The section playing has a `▶`.

```
ARRANGEMENT · 3 sections · 20 bars · 0:39
       intro  verse  chorus
bars       4      8       8
tempo    120    120     132
key        ·      ·      +3
drums      ■      ■       ■
pad        ■      ■       ■
bass       ·      ■       ■
```

| Key | |
|---|---|
| arrows | move; `Home` and `End` go to the first and last section |
| `Space` | on a chain's row: put the chain in the section, or take it out |
| `+` `-` | on bars, tempo, key or level: one more or less; `0` puts a tempo, key or level back to the set's |
| `Enter` | on bars, tempo, key or level: type it |
| `n` | a new section after this one, with the same chains and bars (in a set with no sections: the first, of every chain) |
| `x` | take the section out (asked twice) |
| `<` `>` | play the section earlier or later |
| `r` | rename it |
| `g` / `G` | while playing: go to this section when the one playing ends / at the next bar |
| `l` | the song goes round again after its last section, or stops |
| `Esc` | keys back to the editor |

Every key writes the `// section` lines, and nothing else: the grid is the code read
another way. While the set plays, a change is run as you make it, and `^Z` takes one back.

![The arrangement beside a song of four sections: the verse is playing, the lift is up two semitones, the chorus is at 124 bpm, and Space has just put the bass into the intro, which line 5 now says](screenshots/arrangement.png)

### Delay compensation

An effect plug-in that looks ahead or filters without smearing phase gives its sound out
late, by an amount it reports. susynth holds the other chains back by the same amount,
so a chain through such an effect stays in time with the rest, and the piano roll, the bar
counter and MIDI and OSC out move with it. Nothing is held back while no effect is late.

## Play by hand

Everything here happens on the one computer: nothing needs to be plugged in, and nothing
outside susynth is used.

### The MIDI device

`Alt+K` lists the MIDI devices in a pop-up; a number shows that one beside the code and gives
it the keys (`Alt+K` twice shows the one last shown):

| key | device | its window |
|---|---|---|
| `1` | Keyboard | a piano of two octaves and more, the letters on the keys they play |
| `2` | Pads | eight pads as tiles, each saying what it does and what it is doing |
| `3` | Faders | eight faders standing up, each cap with its value, and under them what each moves |
| `4` | All together | keys, pads and faders in one small device |

They are one device shown four ways: whichever window is up, every key still works (the letters
play, `1`–`8` hit the pads, `↑↓` move the chosen fader), and each takes the mouse.

![Alt+K's menu, and the keyboard, pads and faders each in its own window](screenshots/devices.png)

**A page and a window of its own.** `Alt+m` then **MIDI** is the device with a page to itself:
the keyboard, the pads and the faders side by side (in a narrow terminal, the small device),
and beside them the MIDI settings: which chain the keys play, the MIDI output, clock, the MIDI
input and what is learnt. `Tab` goes to the settings and back; there `←→` change one and Enter
edits it. Every key of the device works on the page but `m`, which opens the pages as it does
on every page. `Alt+v` then `5` opens the same three in a new window of your terminal, for
another monitor: its keys play there too.

![The MIDI page: keyboard, pads and faders side by side, the MIDI settings beside them](screenshots/midi-page.png)

It is a MIDI controller with nothing plugged in. What it sends is MIDI, taken in where a real
controller's would be, so the set's `// midi` lines and MIDI learn work with it as they
would with one (and a controller that is plugged in does the same as the device).

![The MIDI device beside a song, recording: the pane's band says REC bar 3 and 8 notes and a red line runs along the rule under it, two keys are lit, the pads go to the next section, mute the drums, go to the chorus and hold, and three faders move the drums' level, the bass's filter and a number in the code](screenshots/device.png)

**What it shows.** It is drawn as the hardware it stands for, in the theme's colours:

* **The keyboard** has white and black keys side by side, each `C` named under it. A key
  lights when its note comes in (from the letters, a controller or a script), brighter the
  harder it was played, and fades over the note's length. The notes the chain plays of
  itself show in a second colour, to play along to.
* **A pad** flashes when it is hit. One that mutes a chain says whether the chain is on
  (`●`) or off (`○`), and the pad of the section that is playing is lit (`▶`).
* **A fader** that sets a number in the code says the number it is at (`sets ~cut 300
  3000 · 2426`). A controller's fader on the same control moves the one shown, gliding.
* **Where a line is said** is marked on each pad and fader: `set` (the set's own `// midi`
  line), `snd` (its sound file) or `all` (MIDI learn, for every song), with the tag of
  another controller's knob beside it. A `!` in the warning colour says another line for
  the same control does nothing; `susynth check` says which.
* **The header** has the octave, velocity and note length as gauges, a lamp for the device's
  own keys and for each controller plugged in, lit while it sends, and, while a take is
  recorded, a line that runs along as the take's eight bars fill.
* **The takes** of the chain the keys play are listed by number, the one in use lit, with
  what the sound file's log says of it (its notes, bars, what played it and when).
* `?` shows every key in place of the device, and `?` again the device.

| Key | |
|---|---|
| `a s d f g h j k l ;` | a piano's white keys, from C; `w e t y u o p` are the black keys |
| `z` `x` | an octave down or up |
| `c` `v` | play softer or harder (the velocity) |
| `b` `n` | hold each note for less or longer: a terminal is told when a key goes down, and not when it comes up, so a note has a length (a quarter of a beat to four) |
| `m` | say which chain the keys play; it writes `midi notes play CHAIN` in the set's sound file (in a set not saved, as a `//` line above the chain) |
| `r` | record a take; `Space`, or `r` again, ends it and writes it into the set |
| `,` `.` | have the chain play the take before, or the next |
| `q` | go to the output with the least delay; again, a smaller buffer |
| `/` | play a click, and say how late a key is heard |
| `1`–`8` | hit a pad |
| `←` `→` | choose a pad or a fader; `↑` `↓` move a fader (`PgUp` `PgDn` further) |
| `Enter` | say what the pad or fader does; it writes the `midi` line in the set's sound file (in a set not saved, as a `//` line in the set) |
| `?` | every key, in place of the device; again, the device |
| `Esc` | keys back to the editor |

### What the keys play

`// midi notes play lead` above a chain makes the notes played
that chain's, while the set runs, as hard as you play them. Up to four sound together.
They are on the piano roll and are sent to the MIDI output.

* A chain of Glicol's own (`seq … >> sawsynth 0.01 0.2 >> lpf …`, a drum, or `sp`) is
  given four more voices of its synth in the code Glicol takes, through the chain's own
  effects, beside the notes its `seq` plays. Your file keeps its one comment and is still
  the Glicol you wrote. A note sounds for as long as its synth does (its attack and
  decay): Glicol's synths have no key to hold. With `// glicol: 0.13.5` it works the same.
* A chain that plays a plug-in or an SFZ instrument (`// keys plays sfz piano`) is played
  on that instrument, held for the length chosen with `b` and `n`.

### Record what you play

While the set runs, `r` on the device starts a take, from the
bar that is playing, and `Space` (or `r` again) ends it. What you played is written into
the set as notes, each on its nearest sixteenth, and the chain plays them from then on:

```
// lead take 0: seq 60 _ 62 _
// lead take 1: speed 0.5 >> seq 60 _ _ _ 64 _ _ _ _ _ 67 _ _ _ _ _ _ _ _ _ 72 _ …
// lead take 1 vel 90 100 70 127
// lead vel 90 100 70 127
lead: speed 0.5 >> seq 60 _ _ _ 64 _ _ _ _ _ 67 _ _ _ _ _ _ _ _ _ 72 _ … >> sawsynth 0.01 0.2
```

A take is one, two, four or eight bars, the least that holds what you played (it ends
itself at eight). How hard you played each note is its `vel` line; on a chain that plays
a plug-in or an SFZ instrument, the length chosen with `b` and `n` is its `len` line.
Every take is kept in a comment above the chain, with the notes the chain had before
the first (take 0), and `,` and `.` go from one to the next: the chain is given that
take's notes. `^Z` takes a take back.

**A chord keeps all its notes.** A `seq` plays one note at a time, so notes played on the
same sixteenth are written as the chord helper (`Alt+y`) writes a chord: the chain keeps the
first note of each step, and each further note is in a `~chain` of its own with the chain's
synth, added to the chain after its synth, so what follows the synth (a filter, the level)
shapes the whole chord:

```
// lead take 2: seq 60 _ 62 _ … | seq 64 _ _ _ … | seq 67 _ _ _ …
// lead take 2 vel 100 70
// lead vel 100 70
lead: seq 60 _ 62 _ … >> sawsynth 0.01 0.2 >> add ~leadv2 >> add ~leadv3 >> mul 0.3
~leadv2: seq 64 _ _ _ … >> sawsynth 0.01 0.2
~leadv3: seq 67 _ _ _ … >> sawsynth 0.01 0.2
```

The take's comment has its voices with `|` between them, and `,` and `.` put the `~chains`
in and take them out as they go between takes. A plug-in or SFZ instrument the chain plays
is given every note of the chord. A take with no two notes on a step is written as one
`seq`, as before. A chord is up to four notes; a note played twice on a step, or a fifth
note of a chord, is left out, and the device says how many went. The `vel` and `len` lines
are of the chain's own notes, the first of each step: the chord's other notes are as loud
and as long as the chain's synth makes them, since Glicol turns up and down only what is
heard and a `~chain` is not heard by itself.

![A take written into the set: take 0 is the notes the lead had, take 1 the eight notes played on the device, on eighths over two bars, with how hard each was played, and the lead plays take 1](screenshots/take.png)

### How soon a key is heard

Glicol takes the note with its next block of sound, under
3 ms. What you hear is later than that by how far ahead of the speakers the program
makes its sound, and by the sound server's own chunk after that. The device keeps both
as small as it can:

* **The quick output.** `Alt+K` goes to the `lowlatency` output (Linux, with PipeWire or
  PulseAudio) by itself when nothing is playing, and `q` goes to it while the set plays
  (the sound stops for a moment as the output opens). By the usual outputs a key is
  heard about a tenth of a second on.
* **A small buffer, kept whole.** On the quick output the device asks for a buffer of
  10 ms, which is heard about 15 ms on. `q` again takes it down a step, to 5 and 3 ms.
  When the sound drops out twice in ten seconds the device takes the buffer up a step
  by itself and says so, so what plays stays whole. A buffer you set yourself, with
  **Low-latency buffer** in Settings, is left as you set it. The smallest buffers want
  **Real-time priority** (Settings) on.
* **The sound server's chunk.** PipeWire works in chunks of its own, often 21 ms, and
  nothing is heard sooner than a chunk. `/` on the device says what the chunk is and
  the command that makes it 3 ms (`pw-metadata -n settings 0 clock.force-quantum 128`),
  which is yours to run: it changes the sound server for every program.
* **`/` says what is known**, and plays a click to hear it by: how far ahead of the
  output the engine is, how long the last note waited for the engine, and the chunk.
  How long a key takes to come through the terminal cannot be known from inside it.

### What the pads and faders do

What the set says, in lines that `Enter` on a pad or fader writes for you:

```
// midi note 36 next section        pad 1 (the pads are notes 36 to 43)
// midi note 37 toggles drums       pad 2 mutes and unmutes a chain
// midi cc 20 level drums           fader 1 (the faders are controls 20 to 27)
// midi cc 21 filter bass           fader 2 closes and opens a chain's filter
// midi cc 22 sets ~cut 200 4000    fader 3 moves a number in the code
```

A fader with no line can be tied to a Mixer strip, the master or a plug-in's control
with MIDI learn: `l` on the strip or control, then move the fader.

### From a script

With **OSC in** on (Settings), every key of the device can be pressed by a script, and
`susynth send` sends one message from a shell: `susynth send /midi/note 64 100`,
`/midi/pad 3`, `/midi/fader 2 80`, `/midi/record start` and `stop`, `/midi/take next`.
[OSC](#osc) has the whole list.

## Use more than one monitor

Tracks, the piano roll, the Mixer, the log, the MIDI device and the three panels can each have a
window of their own, to put on another monitor. Press `Alt+v`, then `1` Tracks, `2` the piano roll, `3` the Mixer, `4` the
log, `5` the MIDI device, `6` the chain panel, `7` the song panel or `8` the sample panel, and it opens in a new window of your
terminal. `Alt+v` then `0` opens the code in a window of its own: the set as the editor has it, lit as it plays, scrolled on its own with
`↑` `↓` `PgUp` `PgDn` `Home` `End`, to watch one part of a long set while you edit another
(or the whole set on a projector). With the tools in windows, `Alt+r` then `0` leaves just
the code in the main window, the whole width. Each window shows the susynth you
are playing, at its own size, and takes that page's keys: in Tracks `↑` `↓` choose a track,
`u` mutes and so on; `^P`, `^G` and `^R` work from any window. Typing code, saving and quitting
stay in the main window. `q` closes a window; if susynth stops, its windows wait and
join it again when it starts.

![Alt+r then 0: just the code on one screen, and the piano roll in a window of its own on the other](screenshots/monitors.png)

![The Mixer in a window of its own](screenshots/viewer-mixer.png)

Inside tmux, or kitty or WezTerm with their remote control on, the window can open **beside
this one** instead, in a new pane. **Viewer terminal** in Settings chooses the terminal: left
empty, susynth uses the one it runs in if it knows how (kitty, WezTerm, Ghostty,
Alacritty, foot, Konsole, GNOME Terminal, Ptyxis; Terminal and iTerm on a Mac), or else your
desktop's own choice through `xdg-terminal-exec`, or the first of those installed (GNOME
Console too, and Ptyxis installed as a Flatpak). On Wayland, xterm is passed over unless
XWayland is there to show it. If no window has joined ten seconds after one was asked for (a
terminal that takes its command another way, say), susynth says so and gives the
command to run by hand. Another terminal installed as a Flatpak is not found by itself, since
most run what they are given inside their sandbox, where susynth is not: name yours
in **Viewer terminal** if it runs commands on your computer (`flatpak run APP -e {cmd}`). Where none can be opened (over ssh, say), it tells you the command to run:


```
susynth view mixer        # or code, tracks, roll, log, midi, chain, song, samples
susynth view mixer -to 4120   # the susynth with that process number
```

A window joins through a socket only you can open, in a folder of susynth's own.

![The editor and Tracks on the left, the Mixer in a tmux pane beside them](screenshots/beside.png)

## Plug-ins and instruments

### Play instrument plug-ins

CLAP and VST3 instruments on this computer play a chain's notes (CLAP on Linux and macOS,
VST3 on Linux). Glicol's language has no word for a plug-in, so the set says it in a comment,
as it says its tempo, and the code still runs on glicol.org:

```
// lead plays Surge XT preset Warm Pad      (part of a preset's name will do)
// set "Surge XT" "A Filter 1 Cutoff" 0.4   (a control, by the name the plug-in gives it)
lead: seq 60 _ 64 67 >> sawsynth 0.01 0.4 >> mul 0.3
```

`// lead plays Surge XT` alone plays it as it comes, with no preset.

The plug-in plays the chain's notes in place of Glicol's synth, and the synth after the
`seq` still says how long each note is held: its attack and decay (`0.01 0.4` here). Until the
plug-in has loaded, or if it will not load, Glicol's own sound plays. The chain's level,
filter, mute and stem are the plug-in's sound's. What follows the synth in the chain (`mul 0.3`
here, or an `lpf`) shapes only Glicol's own sound: the plug-in's level is the chain's fader,
which goes up to 1.5 (150%), and the plug-in's own controls, such as its volume.
`susynth check` and the log say so when anything more than a `mul` follows it.

Each name is one copy of a plug-in. The first line that names it has it, on a chain or a bus; a
later line that names it again is left out, and `check` and the log say which line has it:
a second chain that `plays` it plays Glicol's own sound, and one that goes `through` it goes
by unchanged. For another copy, with its own sound and controls, add `#` and a name or number:
`// pad plays Kars#2`. To give several chains one effect, put it on a [bus](#send-buses) and send
to it. A line that names several chains (`// c1 c2 c3 plays Kars`) gives each its own copy
(Kars, Kars#2, Kars#3), as a chord's notes each want one, and a `// set "Kars"` line or move
sets all of them.

A preset or a control is set when the code first names it or changes its value: running the
code again keeps what you turned by hand since.

A plug-in that the code no longer names is kept for a while, so that it goes on as it was when
its line comes back. The last 8 that went are kept, and older ones are closed, which gives back
their memory. One whose controls are open, or that you turned by hand since you saved the set,
is not closed. One that was closed and comes back loads afresh, with the preset and controls
the code gives it and what was saved with the set.

A VST3 synth's presets include the sounds it keeps inside itself, such as Dexed's cartridge:
`susynth plugins Dexed` lists them, and `// keys plays vst3:Dexed preset E.PIANO 1`
picks one. When a plug-in comes as both CLAP and VST3 and its CLAP build lists none, name the
VST3 build with `vst3:` as here. A `// set` line names the plug-in the same way its `plays`
or `through` line does.

![A set played through plug-ins: ◆ beside bass and pluck names the plug-in each plays (Nekobi, Kars), the piano plays an SFZ piano, and the comments at the top put the piano, drums and snare through an equaliser, a compressor and a hall reverb](screenshots/play-plugins.png)

`susynth plugins` lists the plug-ins found (CLAP in `~/.clap`, `/usr/lib/clap` and
`CLAP_PATH`; VST3 in `~/.vst3`, `/usr/lib/vst3` and `VST3_PATH`; and any folder added under
**Plug-ins** in Settings), and `susynth plugins "Surge XT"` lists one's controls with
their ranges, then its presets.

### The Plug-ins page

The plug-ins the set plays, the chains that play each one or go through it, and how it is doing (`ready`,
`loading…`, `couldn't load: Glicol's own sound plays instead`), then every instrument and
effect installed.

* **Add one to your music:** `Enter` on an installed plug-in asks which chain should use it,
  and writes the comment above that chain (an instrument's in place of one it played before),
  or starts a chain of its own. The Play page then has the cursor on that chain; `^Z` takes it
  back.
* `→` opens its controls, `p` plays a note, `i` puts an example chain at the end of your set,
  `r` looks for plug-ins again, `x` starts one afresh and `l` loads its preset again.
* `w` opens a plug-in in a window of its own (`susynth view plugin:NAME`).

![The Plug-ins page: the plug-ins the set uses, the chains on each and how each is doing, then everything installed with its type and maker](screenshots/plugins.png)

![Nekobi in a window of its own: the chain that plays it with its meter, then its face (its filter, its waveform, its knobs) and its controls](screenshots/plugin-window.png)

### A plug-in's controls

A plug-in's page lays out its controls from what the plug-in says of itself: a **Play strip**
of up to eight that matter most, **groups** that fold (the plug-in's own, or made from the
controls' names), and **grids** for parts that repeat (an equaliser's bands, an FM synth's
operators). A slider shows its value in the plug-in's own words (`2.1 kHz`, `-12 dB`).

* `←` `→` move a control; `Enter` on a slider asks for a value in its units (or `50%`).
* `f` makes it a favourite (kept with the set), `h` puts it in the Play strip for every set.
* `i` puts its `// set` line in your set, and `l` ties a MIDI knob to it.
* `/` searches the controls; `s` swaps to the presets, where `p` loads one and plays a note.

**Its face.** Over the controls, on a page or window 20 rows tall or more, the plug-in is
drawn: its Play strip as **knobs**, and beside them a **curve** from what its controls say: a
synth's envelope (attack, decay, sustain, release) and its filter, an equaliser's bands
summed, a compressor's level in against level out, a reverb's tail, a delay's echoes, a
distortion's curve, a chorus's LFO. A plug-in can't hand over its own drawings, so a curve is
a sketch: a standard shape put through the values its controls show (`24 ms`, `523 Hz`,
`4:1`). The curves are drawn in braille in the theme's colours; `v` hides the face.

A gate, an expander and a limiter are kinds of their own, each with its own curve: a gate's
step down under its threshold by its range, an expander's slope under (or, upward, over) its
threshold, and a limiter's flat top at its ceiling. A synth's or an oscillator's **waveform**
is drawn where a control names it (saw, square with its width, triangle, sine, noise). An
equaliser's **shelves and cuts** are drawn as what they are, from a band's type (`Hi-shelf`,
`Lo-pass`, `Notch`) or its name (`Frequency L`, `Low Cut`), and a filter set to a shelf, a
bell or a notch is drawn as one. A delay that **follows the tempo** says so, with the note's
length and its time at the set's tempo when its control names a note (`1/8`), and its handle
then moves that control.

**The sound as it plays.** At the left of the face are meters, measured on the sound itself:
the level coming **out** of the plug-in, for an effect the level going **in** as well, and for
a compressor, gate, expander or limiter a **gr** bar that hangs down as far as the sound is
being turned down (level in less level out, with the makeup gain taken off; a plug-in's own
meter can't be read, so one that makes the sound louder than it came shows none). A meter at
full scale turns to the warning colour. Under an instrument's face is a **keyboard strip**
with the keys it is holding lit. The meters give way on a narrow panel, and all of it is
hidden with the face.

**Tuned by hand.** Some plug-ins say little of themselves, so their panels are tuned by hand
(the header says so): the **LSP** plug-ins give no words for their values, so their times,
frequencies, ratios and decibels are worked out here (`20 ms`, `1 kHz`, `4:1`) and their
filter and oscillator get strips of their own; the **Zam** plug-ins get their units
(milliseconds, decibels, hertz), Play strips in the order they are used, ZamDelay's note
when it follows the tempo (`1/8`), and ZamGEQ31's bands as a graphic EQ, each band a handle. **Surge
XT**'s own pages begin with eight macros most patches leave unnamed, so its Play strip is
scene A's filter, amp envelope, first oscillator and volume, and its face has the amp
envelope, the filter and the filter's envelope. **Dexed**, a DX7, has its six operators'
levels as bars (one switched off stands at nothing) and the first operator's envelope with
its four rates and levels as four handles: a higher rate is a shorter time, so a handle
dragged right lowers its rate.

**Taking hold of a curve.** `c` puts the cursor on a curve's first handle (the envelope's
attack, the filter's cutoff, an EQ band, a compressor's threshold): `←` `→` and `↑` `↓` turn
the controls behind it, `Tab` goes to the next handle, `c` or `Esc` lets go. With the mouse,
press on a curve and drag: the nearest handle is taken and follows the pointer, its controls
set to whatever puts it there (a control the handle's place does not follow moves a share of
its range instead).

**The sound under the curve.** Under a filter's or an equaliser's curve, faintly, is the
spectrum of what the plug-in is giving out now, across the same 20 Hz to 20 kHz. A **pitch
shifter**'s face is its shift, above or below the sound as it came, in semitones; a
**panner**'s is the sound going from left to right and back, as wide as its width.

**Two versions, and bypass.** `a` flips a plug-in between two versions of its controls, A
and B, to hear which is better: the first press keeps what you have as A and starts B the
same. The version you are not hearing is not in the code. `b` bypasses an effect: its
`through` line gains `off` (`// drums through Dragonfly Hall Reverb off`), in the set or the
sound file, whichever has the line, so a render leaves it out too. A module effect's line
takes `off` the same way.

**Making a control move by itself.** `o` on a control gives it an `lfo` line (a sine, a
cycle every 4 beats, over 0.2 of its range); `o` again goes through the shapes (triangle,
saw, square, random) and then takes the line away. `,` and `.` halve and double its cycle,
`<` and `>` change how far it swings. The control shows it beside its name (`~sine 4b
0.2`). The line goes in the set's sound file, or in the set itself when the set has the
line already or has not been saved.

**What the code does later.** A control a `// move` line changes shows it beside its name:
`Cutoff +0.3@16 +1` is up 0.3 from where it is now at beat 16, and one more move after.
The moves are edited on the automation page.

**In step with the code.** A control your set sets with a `// set` line is marked `//`, and
its knob is drawn in the code's comment colour. A turn of it is heard at once, and `k`
rewrites that line, so the code says what you hear. The other way round, running the set
sets the controls its lines name, and the page shows them.

![Surge XT with a curve held: its amp envelope with a handle on each point (the decay's is taken), its filter beside it, six knobs, the keys it holds, and its Play strip, where the cutoff moves by itself (~sine) and the resonance is set by the code (//)](screenshots/plugin-surge.png)

![A compressor: level in, level out and gain reduction, its curve bending at the threshold, its knobs, and its Play strip, the rest in groups made from their names](screenshots/plugin-controls.png)

| | |
|---|---|
| ![An 8-band equaliser: three bells summed into one curve, and its bands as a grid, a column a band](screenshots/plugin-eq.png) **An equaliser:** the bands are one curve and a grid. | ![Nekobi, a small synth: its filter and its square wave drawn, its eight controls in a list](screenshots/plugin-synth.png) **A small synth:** a few controls need no groups. |
| ![Dragonfly Hall Reverb: its tail falling away over 1.2 seconds, its knobs, its eighteen controls as sliders](screenshots/plugin-reverb.png) **A reverb:** its tail, and every control a slider. | ![Dexed: its six operators' levels as bars, the first operator's envelope, and its Play strip](screenshots/plugin-dexed.png) **An FM synth:** operators as bars, an envelope of four points. |

**Saved with the set.** When the set is saved, every plug-in's own state is written into the
song's state file beside it (`song.glicol` has `song.state`) and given back when the set is
opened or rendered, so a sound shaped by hand comes back. A set saved by an earlier version
has them in `song.plugins.json`: it is still read, and the next `^S` moves them into the
state file.

### Controls that move by themselves

An `lfo` line has a plug-in's control swing back and forth in time with the set:

```
// lead plays Surge XT
// set "Surge XT" "A Filter 1 Cutoff" 0.5
// lfo "Surge XT" "A Filter 1 Cutoff" sine 4 beats depth 0.3
```

* The shape is `sine`, `triangle`, `saw`, `square` or `random` (a new height each cycle,
  the same every time the set plays).
* `4 beats` is one cycle. It keeps the set's time: a section with a tempo of its own
  slows or quickens it, and a cycle starts on the beat the set starts on.
* `depth` is how far the control swings in all, as a part of its range, from 0 to 1:
  `depth 0.3` swings over three tenths of the range, half above and half below the
  value the control's `set` line gives it. With no `set` line it swings about where the
  plug-in starts the control. It stops at the ends of the range.
* A line that names several chains gives each a copy of the plug-in (`Kars#2`), and the
  copies move with the first, as `set` sets them all. One control has one lfo: of two
  lines for it, the later is the one.
* The control is set once for each block of sound (a hundred times a second in a
  render), from when its plug-in has loaded. A `move … set` line on the same control is overruled
  while the lfo runs. Taking the line out puts the control back where it swung about.
* It works from the sound file too, written without the `//`; the set's own `lfo` line
  for a control wins over the file's.
* `render` plays it, and makes the same sound each time. `check` says a line that is not
  written so, and loads the plug-in to say a control it does not have, with the names
  near it. On a plug-in's page, `o` on a control writes the line for you (see [a plug-in's
  controls](#a-plug-ins-controls)); there is no page of all a set's lfo lines.

### The sound file

A set is the music: its notes, chains and sections. Its **sound file** is its timbre and mix,
as plain lines beside it (`song.glicol` has `song.sound`), for you or a script to write:

```
# the lead
lead plays Surge XT preset lib:presets/Deep Sub.fxp
set "Surge XT" "A Filter 1 Cutoff" 0.4
drums through Dragonfly Hall Reverb
state "Dexed" states/bell.state
mix master volume 0.8 lpf 9000
mix lead level 0.7 filter 3
mix hats level 0.5 mute
file presets/Deep Sub.fxp 9f2c41d07ab3e655
```

* A line that is not `mix`, `state` or `file` is any comment line a set can have (`plays`,
  `through`, `set`, `level`, `sends`, `ducks`, `move`, `midi`…), written without the `//`. The file
  belongs to no language. A line in the set itself wins over the sound file's line for the
  same thing, and the same music can be given another sound by swapping the file.
* `mix` is the master mixer's controls and each chain's fader, mute and filter. It goes over
  the mix in the state file.
* `preset "Plug-in" NAME` gives a plug-in a preset by the name it lists, or `lib:` and a
  preset file in the library.
* `lib:` names a file in the **library** (`~/.local/share/susynth/library`), where
  preset files and plug-in states are kept once for every song. `state` gives a plug-in a
  state kept there; `file` records a library file's fingerprint, and `check` says when the
  file has changed since.
* `render` and `check` read it. A library file it names that is missing stops a render:
  the song would not sound as written.
* While the set is open, a sound file changed on disk (by a script, say) is taken up within
  a second and heard on the next bar. So is the set itself: a script that rewrites the open
  `.glicol` file is taken in as one edit (`^Z` takes it back) and, if the set is playing, run.
  With edits of your own unsaved, you are asked first, and No is the answer `Enter` gives.
  Saving over a file that was changed since asks too.
* `susynth convert song.glicol` writes the sound file from an older set's state file:
  its mix as `mix` lines, each plug-in's saved sound as a state in the library, and a tempo
  the set did not name as its first line. The state file is left as it is. It copies the
  song's wiring too: the set's own `// midi` lines, and the knobs MIDI learn tied for every
  song to things this song has (the master, a chain it hears, a plug-in it plays). The set's
  lines are left where they are, and win while they are there: take them out of the set to
  leave the wiring to the sound file. A sound file that is there already is not written
  over; it gains only the wiring it has no line for.
* `susynth plugins -json NAME` gives a plug-in's controls and presets for a script.

**Keeping what your hands change.** A control you turn, a preset you try and a fader you
move are heard at once, and go into the sound file when you keep them:

* `k` on a plug-in's controls keeps the controls turned since. The header says how many
  turns are not kept yet. A control your set's own code sets has its `// set` line in the
  set rewritten; the others become `set` lines in the sound file.
* `K` there keeps the plug-in's whole sound as it is now, what its controls do not hold
  with the rest (a patch built inside it): a state in the library, named in the sound file
  with its fingerprint. Each keeping is a file of its own.
* `k` on a plug-in's presets keeps the preset under the cursor as `preset "Plug-in" …`. One
  that is a file is copied into the library and named from there (`lib:presets/…`) with its
  fingerprint, so the song has it wherever it goes; one inside the plug-in is named. The
  preset goes on whichever line plays the plug-in, in the set or the sound file.
* `K` on the Mixer keeps the mix as `mix` lines (`k` still keeps it under a name to go back
  to).

**Tidying the library.** Each `K` keeps a new state, so the library grows.
`susynth library unused` lists the files no sound file names, looking at every sound
file in the sets folder and in any folders you give it (a song kept elsewhere may still
name one). `-w` sets them aside in the library's `.unused` folder, by date: nothing is
deleted, and a file moved back is used again. A sound file it cannot read stops it, since
what that file names is not known.

**What the code does not name.** Saving a set (`^S`) still writes its state file, with the
mix as it stands and the sound of any plug-in touched by hand, so nothing is lost between
sessions. `check` says, as a note, what is heard only because the state file says so: a mix
there that the sound file does not have, and a plug-in's sound with no `state` line. A
plug-in never touched by hand has nothing saved: it is what the code makes it. A sound file
taken away while its set is open takes its mix with it. Saving says so too, when turned
controls or the mix are not kept. For a script, `check -strict` fails such a set and
`render -strict` renders nothing of it: only what the set and its sound file name is heard.

**Packs carry it.** `Alt+P` packs the sound file and the library files it names with the
set; opening a pack puts them back. A library file of yours with the same name and other
contents is left as it is: the pack's gets a name of its own beside it, with the first of
its fingerprint (`Bass-1a2b3c.fxp`), and the set's sound file names that one.

### Effect plug-ins

```
// drums through Dragonfly Hall Reverb
// drums through Compressor Stereo          (more lines: more effects, in order)
drums: seq 60 _ 60 _ >> sn 0.1
```

The chain's sound, whatever plays it (Glicol, a plug-in or an SFZ instrument), goes through
each effect in order. While an effect is loading, or if it is missing or late, the sound goes
by unchanged. An effect that gives its sound out late is
[compensated](#delay-compensation).

### SFZ instruments without a plug-in

```
// keys plays sfz piano                  (one installed with susynth instruments)
// pad plays sfz ~/sounds/strings.sfz    (or any SFZ file)
keys: seq 48 _ 55 _ 60 _ 64 _ >> sawsynth 0.01 0.5 >> mul 0.5
```

A player built into susynth plays the chain's notes on the instrument's samples.
`susynth instruments` lists free instruments that were tried with it (a grand piano, a
Rhodes, a double bass plucked and bowed, a drum kit), each with its licence, and
`susynth instruments install piano` fetches one (`all` fetches every one). The Rhodes
is recorded 14 dB hotter than the others, and is turned down by that much to sit beside them;
the plucked bass is turned up 4 dB and the drum kit 6 dB, for the same reason.

![susynth instruments: five free instruments with their sizes and licences; the piano and Rhodes are installed](screenshots/instruments.png)

The player reads which sample plays for which keys and velocities, tuning, level and pan,
round robins and random alternatives, loops, `#include` and `#define`, and the envelope's
attack and release. It does not do filters, LFOs, pitch envelopes, release samples, pedal
samples or key switches: loading an instrument says how many of its samples are mapped and
how many left out. Each sample file is read the first time its note plays; live, that note's
first playing may be missed while the file is read (a render waits).

### The built-in singer

```
// hook plays voice ah oh ee             a vowel a note, in turn: ah, oh, ee, ah, oh, …
// pad plays voice choir oo              four singers a little apart, left to right
// bass plays voice bass oh              one voice for every note
hook: seq 62 _ 65 _ 67 _ _ _ >> sawsynth 0.05 0.6 >> mul 0.5
```

`voice` in a plays line sings the chain's notes, with no plug-in and nothing to install. The
words after it are the vowels it sings in turn, one a note, whatever the note: `ah eh ee oh
oo` (or `a e i o u`); none is `ah`. A note is sung by a soprano, alto, counter-tenor, tenor or
bass, the one whose range it is in, unless the line names one. `choir` sings each note with
four voices, each a few cents out and with its own vibrato, spread left to right.

It plays as an SFZ instrument does: its level, `vel`, `len`, `gain`, sections, buses, bounces
and the MIDI device all work on it, and Glicol's synth sets how long each note is held. Each
note scoops up into its pitch and its vibrato grows as it is held. A vowel is sung at a pitch
the first time a note asks for it (in about a hundredth of a second); when a set runs, the
notes its `seq` names are sung ahead, so live only a note from elsewhere (a `choose`, the MIDI
device) may be missed the first time. It sings vowels, not words.

**On glicol.org** a voice line is only a comment. `susynth web song.glicol` prints the
set with each voice written in Glicol's own nodes, to paste there (`-o FILE` writes it to a
file; the set is left as it is): a saw for each vowel's notes, through three low-passes, one
a formant, at the level the voice has here with its `gain`, `level` and first `vel`. Its
frequencies are plain numbers to change by hand. It has no breath, vibrato or scoop, a choir
is not spread left and right, and one voice sings all of a chain's notes. The tempo becomes
`##setBPM(…)#`, and each line heard only here (plug-ins, sections, buses) is named. The chain
has to start `seq … >> sawsynth A D`, with `speed` before it or not.

The `vowel` effect puts a soprano's formants on any sound: `// pad through vowel vowel_sound 3`
(1 to 5 for a e i o u). `voice` 1 to 4 goes on by so many vowels, as in Sonic Pi, and is not
another voice: `vowel_sound 3 voice 1` is o, and past u come an alto's. Surge XT's presets have more vocal sounds: choirs (`// pad plays Surge XT preset OAH
Choir`), vocal leads and talking synths.

### The built-in tone

```
// bass plays tone sine
// lead plays tone bell attack 2 decay 1200
// pad plays tone saw attack 400 detune 12
bass: seq 36 _ 43 _ >> trisynth 0.01 0.4 >> mul 0.5
```

`tone` in a plays line is a plain synth for what Glicol has none for: `sine`, `bell` (a struck
one, bright at first and pure after) and `noise`, and `triangle`, `square` and `saw` that hold a
note as long as it is held, where Glicol's own are all attack and decay. `attack` and `decay` are
in milliseconds; with no `decay` a note lasts as long as its length says. `detune` is two copies
so many cents apart, left and right. It plays as an SFZ instrument does, in tune with everything,
and there is nothing to install. On glicol.org the chain's own synth plays in its place.

### How plug-ins run

Each plug-in runs in a helper program of its own (`susynth-plughost`), so one that
crashes cannot stop susynth: it is started again with its settings and joins back in.
A chain's notes reach it on their exact sample, live and in `susynth render`.

## Play with others

### Link

Turn on **Link** in Settings and susynth keeps time with Ableton Live, Bitwig, Sonic
Pi, phone apps and anything else on your network that speaks Link: one tempo for everyone,
and bar lines that fall together. The first run waits for the session's next bar line, so you
come in with the others. While Link is on, the session's tempo is the tempo, and a `// bpm`
comment is not used; **Tempo** in Settings changes it for everyone. **Link bar length** is the
bar you share, and **Link offset** moves you a few milliseconds earlier or later.
`susynth link` prints the peers, tempo and beat it sees.

Two comments speak to the session from the set: `// bpm link` says the set has no tempo of
its own and plays at the session's (a reminder, and a warning in the log when Link is off),
and `// link bpm 128` sets the session's tempo for everyone when the set runs (with the
number new or changed). With Link off, `// link bpm 128` is the tempo here alone.

susynth's Link is its own implementation of the protocol, written in Go and tested
against Ableton's (their LinkHut example).

![Settings: the sound, the tempo and Link, when a change is heard, OSC and MIDI, plug-ins and samples, each changed with the arrows](screenshots/settings.png)

### MIDI out and MIDI learn

* **MIDI out:** every note Glicol's `seq`s play goes to the MIDI device chosen in Settings
  as it is heard, one channel a track and drums on channel 10, so a hardware synth or a DAW
  can play along. **MIDI clock** sends clock, start and stop. Turn the **Internal synth** off
  for the MIDI output (and SuperDirt) alone.
* **MIDI learn:** point at a strip on the Mixer (or the master), or at a plug-in's control,
  press `l` and move a knob on your controller, or a fader of the [MIDI device](#the-midi-device).
  From then on that knob moves it. `L` forgets
  one, and **MIDI learn** in Settings forgets them all.
* **MIDI in the code:** comments say what a controller does to the set, the MIDI device's
  or one chosen as **MIDI input** in Settings:

  ```
  // midi cc 74 sets ~cut 200 4000        a knob moves ~cut's number from 200 to 4000
  // midi cc 1 channel 2 sets lead 2 0 0 1  node 2 of lead, its first number (channel 2 only)
  // midi note 36 next section            a pad moves the song on (previous section, section NAME, hold)
  // midi note 37 toggles drums           a pad mutes and unmutes a chain
  // midi cc 20 level drums               a fader is a chain's level (100 is as it is)
  // midi cc 21 filter bass               a fader closes and opens a chain's filter (127: open)
  // midi cc 7 master                     a fader is the master volume (127: full)
  // midi cc 74 plugin "Surge XT" "A Filter 1 Cutoff"   a knob moves a plug-in's control, end to end
  // midi notes play lead                 the notes played are the chain's (Play by hand)
  ```

  `sets` moves a number as the OSC messages do: the chain, then the node and the number's
  place if not the first (counted from 0), then the range the knob's 0 to 127 covers. The
  number lasts until the code sets that node again.
* **MIDI in the sound file:** the same lines, without the `//`, can be kept in the set's
  [sound file](#the-sound-file) and not in the set: the song's wiring beside its music.

  ```
  midi notes play lead
  midi cc 21 filter bass        # knob 1, Novation Launchkey Mini MK3
  midi note 36 next section     # pad 1, MIDI device
  ```

  What follows a `#` is a tag: where the control is on the controller it came from. It is
  for reading, and the numbers are what act. The MIDI device reads these lines as it does
  the set's (which chain the keys play, what a pad or fader does); a take it records is
  still written into the set, where the music is.
* **Which knob is which.** A tag names the control where the controller is known: the MIDI
  device, and as they leave the factory the Korg nanoKONTROL2 (CC mode), Arturia MiniLab 3,
  Novation Launchkey Mini MK3, Launch Control XL (MK1/MK2, first user template; top knobs
  and faders), Launch Control XL 3 (Default Mode), Akai MPK mini MK3 (first program; knobs)
  and Behringer X-TOUCH MINI (standard mode, layer A). Any other controller is tagged with
  its port's name. A controller that has been given other numbers, or one not here, can be
  named in a `.txt` file in the library's `controllers` folder, which wins over the table
  built in:

  ```
  controller My Pads
  port my pads               # any part of the port's name, in any case
  cc 16-23 knob 1-8
  note 36-43 channel 10 pad 1-8
  cc 41 play
  ```

  `susynth midi -json` lists the controllers known, and any such file it cannot read.
* **A knob moves one thing.** The set's own line for a control or note wins over the sound
  file's, the first of two lines in the sound file wins, and either wins over what MIDI
  learn has tied the control to for every song, which leaves it alone while the song plays.
  `susynth check` says each line that is hidden and why, and what it says of a line
  of the sound file is said at that file's own line (`song.sound: line 3: …`).
* **A line aimed at nothing.** `check` refuses a set whose midi line names a chain or a
  section the set does not have. It warns, and the set still plays, of a line that names a
  plug-in no line of the set plays or goes through, a control its plug-in does not have
  (the plug-in is loaded to ask it, as for an `lfo` line), or a move between sections
  (`next section`, `previous section`, `hold`) in a set with none. Each is said at the
  line's own place, in the set or its sound file.
* `susynth midi -json [set.glicol]` prints, for a script, the controllers heard, the
  MIDI device's own numbers (pad 1 is note 36, fader 1 is control 20), and every binding of
  the set, its sound file and MIDI learn: what each does, where it is said, its tag, why
  it is hidden if it is, and what check says of it (`problem` for what it refuses, `aimless`
  for what it warns of).

* **What writes them.** For a set that is saved, the song's wiring is written to its sound
  file, each line with its tag:
  * Enter on a pad or fader of the MIDI device (what it does), and `m` (which chain the
    keys play).
  * MIDI learn (`l` on the Mixer or a plug-in's control): the knob is tied in this song, as
    a `master`, `level CHAIN` or `plugin` line, and moves its thing whether or not the set is
    running. `L` forgets it. **Keep global** on the MIDI page copies this song's knobs to
    the settings, where they hold for every song that has no line of its own for them.
  * A take: its notes go into the set as before, and the sound file logs it:

    ```
    take lead 3 · 8 notes over 2 bars · MIDI device · 2026-12-20 14:02 · in use
    ```

    `,` and `.` move `in use` to the take the chain plays. A take that `^Z` takes back out
    of the set stays in the log.

  Where the set has its own `// midi` line for a pad, a fader or the keys, that line is the
  one changed, since it would win. A set that is not saved has no sound file: the device
  then writes `// midi` lines into the set, and MIDI learn keeps the knob in the settings.

### What a set sends itself

A Sonic Pi set can send MIDI (`midi :e3`, `midi_cc 7, 100`) and OSC (`osc "/trigger/kick", 1`). The set
says what and when, and susynth sends it as what sounds at that moment is heard. A set may be somebody
else's, so you say where it goes:

* **MIDI** goes to the *MIDI output* in Settings, whatever port the set names. With none chosen, the
  log says so. From a set's first MIDI message on, its other notes (`play`) are not sent to that output as
  well, and susynth sends no clock of its own once the set sends one. System exclusive messages (sysex) are
  not sent, as they can change what an instrument has stored.
* **OSC** goes nowhere until you turn on *OSC from sets* in Settings: a program that listens may do as it is
  told, and write files, say. Then it goes to programs on this computer, and to one more address if you give it, as a
  number (`192.168.1.20`); names are not looked up. It never goes to the port that susynth takes
  OSC in on, or to Link's.
* No more than 1,000 messages of each kind go in a second. What is left out, and why, is in the log with its line.
* A stop, `^G` or another set ends the MIDI notes that the set began.
* `render`, `export` and `midi` send nothing, and say so.

### Live audio input

Turn on **Audio input** in Settings, and `~input` in the code plays the system's default
input, through Glicol:

```
mic: ~input >> lpf 1200.0 1.0 >> plate 0.3 >> mul 0.8
```

How late the input is heard depends on the **Audio** output; Settings shows the figure. With
the usual outputs it is about 150 ms. The **lowlatency** output (Linux, PulseAudio or
PipeWire) keeps a smaller buffer, set in **Low-latency buffer** (40 ms unless changed):
smaller is heard sooner and asks more of the machine.

**Record a take.** A comment records the input into a sample, to play with `sp` like any
other:

```
// record \take 4 beats
loop: seq 60 _ _ _ >> sp \take >> mul 0.8
```

The recording starts on the next bar after the line is run, takes 4 beats of input, and is
lined up with the beat (the input's lateness is allowed for). Until it is whole, `\take`
plays silence; then the set runs again by itself with the take in it, heard as a change is.
It records again when the line changes (another number of beats, say); another name keeps
the first take. Takes are kept while susynth runs, not with the set.

**Bounce a chain.** With `from` and a chain's name, the same line records that chain's own
sound, with no input: a riff, a drum fill or a whole pad turned into one sample, to chop,
pitch or play back with `sp` while the chain itself is changed or taken out of the mix:

```
// record \riff 8 beats from lead
chop: seq 60 _ 72 _ 60 60 _ 67 >> sp \riff >> mul 0.8
```

What is recorded is the chain's own sound: its nodes, with Glicol's own effects (`lpf`,
`plate`), before its fader, its mute and anything the set puts it `through`. A chain that
plays a plug-in or an SFZ instrument is recorded as that instrument, as you hear it. The bounce is made again each time the set is started, from its first
bar, and an export or `render` makes it as it goes, so the file has it too.

### OSC

* With **OSC in** on (Settings), another program on this computer can set numbers in the
  code while it plays, sending to port 8000 (Settings changes it), with Glicol's own kind of
  message:

  ```
  /glicol/amp 0.2          the first number of ~amp (with ~amp: sig 0.5, the level it gives)
  /glicol/f/1/0 900        number 0 of node 1 of ~f (both counted from 0): lpf's cutoff
  /glicol ~f 1 0 900       the same
  ```

  The number lasts until the code sets that node again. A message for a chain or node that is
  not there is said in the log.
* **The MIDI device by script.** Everything the device (`Alt+K`) does by a key can be asked
  for by OSC, so a script can play it, with nothing held or clicked:

  ```
  /midi/note 64            a key, as hard as 100 (/midi/note 64 127: harder)
  /midi/cc 20 96           a control, as a controller's: what // midi cc lines and MIDI learn say
  /midi/pad 3              a pad of the device, 1 to 8
  /midi/fader 2 80         a fader of the device, 1 to 8, to 0-127
  /midi/record start       a take begins; /midi/record stop ends it and writes it into the set
  /midi/take next          the chain plays the next take; previous, or a take's number
  /mixer/snapshot chorus   the mix goes to one kept by name (the Mixer's k)
  ```

  And what the panels do, which writes the same line of the set the panel's key writes, as
  one edit that `^Z` takes back, heard as any change is:

  ```
  /chain/bass/gain 4                    its gain, in dB (0 takes the line out)
  /chain/bass/plays sfz piano           what plays its notes (own: Glicol's own sound)
  /chain/bass/through reverb mix 0.2    an effect, after its others
  /chain/bass/bypass reverb             that effect goes by, or comes back
  /chain/bass/send hall 0.3             how much of it goes to a bus (0: none)
  /chain/bass/duck kick 0.5             it makes room for a chain (off: no longer)
  /chain/bass/arp up 16ths              its arpeggio (off)
  /chain/bass/strum 20                  milliseconds between a chord's notes (0: off)
  /chain/bass/follows roots             roots, chords or tones of the chords (off)
  /chain/bass/slide 0.1                 beats each note glides (0: off)
  /chain/bass/step 3 43                 its third step plays note 43 (0: a rest)
  /song/bpm 122
  /song/time 3/4
  /song/chords Gm Eb Cm D               everywhere; /song/chords/chorus Cm D in a section
  /song/drummer trap, busy 0.7          everywhere; /song/drummer/verse … in a section (off)
  /sample/guitar/fit 8 beats to 16ths   as a fit line reads after the name (off)
  /sample/guitar/slices chop            the chain chop plays its slices
  ```

  A message that cannot be done (no such chain, a gain past 24 dB) changes nothing and is said
  on the message row. One with a line break or `##` in it is refused: a message changes a line,
  and cannot write code of its own.

  `susynth send` sends one message to the susynth that is running, from a shell
  or a script, with no other program: `susynth send /midi/note 64 100`, or
  `susynth send /glicol/amp 0.2` for a number in the code. So each control answers to
  a key in the device, a line of the set at a beat (`// move`, `// midi`), and a message.
* **OSC → SuperDirt** in Settings sends every note to SuperCollider's SuperDirt as well.

## Modules

susynth takes its languages as modules: each one is added or taken away without building
susynth again, and susynth itself holds none. Two are given out today: Glicol, in the Glicol
module (https://github.com/CurtisD4q/susynth-glicol-module), and Sonic Pi, in the Sonic Pi module
(https://github.com/CurtisD4q/susynth-sonicpi-module), which has the effects as well. A set is in the language that has its
file's ending, in the editor and in the commands (`check`, `render`, `export`, `midi`, `hear` and the
rest); one that a language cannot do says so.
[Add the modules](#add-the-modules) has the commands.

A module is a folder with a `module.json` and the files that names. A language's code is
a WASM file, which susynth runs inside itself, or a helper program, which runs beside it.

```json
{
  "susynth": 1,
  "name": "taps",
  "kind": "language",
  "version": "0.1.0",
  "about": "Knocks on a door.",
  "extensions": [".taps"],
  "files": {
    "reader": { "name": "reader.wasm", "sha256": "…" }
  }
}
```

[docs/modules.md](docs/modules.md) is the guide to making one: every field, every command
with what it answers, and what susynth says when a module is wrong.

```sh
susynth modules                 # what you have added, each one's files checked (nothing in a module is run)
susynth modules add FOLDER      # copy one in from a folder on this computer
susynth modules check NAME SET  # run its reader on a set: its parts and mistakes
susynth modules remove NAME     # take one away
susynth modules folder          # where they are kept
```

`add` copies the manifest and the files it names, and nothing else in the folder. It
refuses a module whose file is missing, is a link, or does not match the `sha256` its
manifest gives. susynth fetches no module itself: you download one, and add it from where
it is. Adding, listing and removing run nothing that is in a module.

A module can bring **effects** instead of a language (`"kind": "effects"`). It holds a
helper program for each kind of computer it runs on, listed as `"helper-linux-amd64"` and
so on, each with its `sha256`. The helper makes the effects' sound beside susynth, as the
plug-in host does for plug-ins, and is started when a set first asks for one of its
effects. A helper is a program like any other: it is **not** shut in and runs with your
rights, so add only one you trust. `add` tells you when a module holds one, and
`modules check NAME` lists its effects. Linux only for now. A module can be both a language and
effects (`"kind": "both"`), in one helper program: its language then runs beside susynth too, and
shutting its sets in is the helper's to do. It can bring the voices that sound the language's
notes as well (`"voices": true`, [docs/voices.md](docs/voices.md)).

A module can also bring **samples**: one file among its files, listed as `"samples"`, a
zip archive of FLAC files each named for its sample (`kick.flac`). They are read when a set
first asks for one. They are data: nothing in them is run.

A set that asks for an effect a module brings, when that module is not added, is **not
played**: susynth says which effect was not found, on its line, and which module to add.
It does not play the set without the effect, since it would not sound as it was written.

`check` does run a module's reader, shut in a sandbox inside susynth: the reader is given no
files, no network, no arguments and no environment, has a bound on its memory, and is
stopped if it does not answer in time. What it answers is checked before it is shown.

A language module's **engine** is the file that plays its sets (`"engine"`, and
`"engine-0-13-5"` for another version a set can ask for), a WASM file like the reader. The
Glicol module has its engine files from version 0.4.0; an older one plays nothing, and susynth
says `the glicol module names no engine file`. The file must give its
`sha256`, and is held to it each time it is loaded; if it is missing or has changed,
nothing plays and susynth says why. An
engine runs shut in, as a reader does, with one difference: it makes the sound, so its
calls are not timed and cannot be stopped. An engine that never answers leaves susynth
silent until you end it, so add only a module you trust.

## Glicol here

With the Glicol module, susynth runs Glicol 0.13.4's own engine, the release glicol.org itself runs, so code
from glicol.org plays as it does there (every song on its tour and demo pages is measured
against glicol.org's own sound: see *Verification status*), with these differences:

* **Tempo** is a comment, `// bpm 140`, or glicol.org's `##setBPM(140)#`.
* **Comments that mean something here**, all ignored by Glicol itself: `// bpm`, the plug-in
  and instrument lines (`plays`, `through`, `set`) and `// move`.
* **Samples** are your own: files and banks in the samples folder, where samples that glicol.org
  has dropped on it go too. glicol.org's own set (`sp \808bd`) is not here (see
  [Play samples](#9-play-samples)): a chain that plays one is silent, and the log says so.
  `susynth samples` and the Sounds page list what there is.
* **Tempo and `speed`:** glicol.org's tempo is always 120, and a `speed` is worked out for it. A
  `// bpm 112` here changes the engine's tempo, and `speed` is relative to that, so leave the
  `// bpm` line out when a `speed` is worked out for 120.
* **JavaScript in the code** (`##...#`) runs as glicol.org runs it, in a JavaScript engine
  that the Glicol module brings ([goja](https://github.com/dop251/goja)), and its value goes in its place:
  `mul ##Math.pow(2, (60-69)/12) * 440#`, a whole `for` loop that writes the chains, a
  `##window.mix=0.1#` in a comment that `##mix#` reads further down. Every `##...#` runs, in
  order, comments included; one with no value, or that fails, is left out (a failure is a
  warning in the log, as it is in glicol.org's console). glicol.org's helpers are there:
  `setBPM(66)` sets the tempo (it becomes a `// bpm 66` line; the last `// bpm` line counts),
  `s()`, `s(42)`, `s(0, 20)` and `s("in")` pick a sample's name (from those a module
  brings, then your banks, each in alphabetical order), `r()` is `Math.random()`,
  `allSamples()`, `showAllSamples()`, `allNodes()`, `showAllNodes()`, `sampleBuffers` and
  `d()` answer as they do there, and `help()`, `table()`, `trackAmp()` and the rest of its
  console helpers are taken quietly (`trackAmp` sets nothing on glicol.org either).
  `addSampleFiles(name, url)` asks for a sample from the web, which you are asked about first
  (see *Play samples*); with no name it opens a file picker on glicol.org, and here says to
  put the files in the samples folder. The JavaScript itself can make code and nothing else:
  it has no network or files (a sample it asks for is fetched by the program, from a site you
  allowed), and a run that takes over two seconds is stopped (ten at the most, whatever it is
  doing), as is one that wants more than 512 MB of memory.
  What lights up as it plays, and the line an error names, is where you wrote it, though the
  JavaScript's values moved the code about.
* **Refused rather than failing:** code that would make the engine fail is refused before it
  is heard, and samples that are not numbers are played as silence.
* **A patched Glicol.** The engine is built from Glicol 0.13.4's source with a few changes
  (the Glicol module's [`PATCHES.md`](https://github.com/CurtisD4q/susynth-glicol-module/blob/main/engine/vendor/PATCHES.md) lists each and why). Three
  nodes that 0.13.4 reads and fails on play here: `reverb` (Freeverb: `reverb 0.5 0.8 1.0 0.3
  0.7` is dampening, room size, width, wet and dry), `expr` (arithmetic on each sample: ``expr
  `in * 0.5` ``) and `psynth` with any tempo (``psynth `0.0 60, 0.5 67` ``: where in the bar,
  then the note). What made 0.13.4 fail is refused with the line and the reason instead: a
  `meta`, `expr` or `eval` script that cannot run, a pattern with no `(bars)` after it, and
  `sendpass`, which no release of Glicol has made. Nothing else sounds different.
* **Quicker.** The same patched engine does less work for the same sound (a filter no longer
  grinds on a sound that has ended; `seq`, `lpf` and `plate` no longer redo each sample what
  they can do once), so about four times as many synth chains and twice as many with `plate`
  play at once as on Glicol 0.13.4 unchanged. `susynth bench -chains` says how many
  that is on your computer.
* **More than one core.** Glicol's engine runs on one core. A set with more chains than one
  core plays easily is shared among several engines, each on a core of its own, and their
  sound added up: up to about twice as many chains on two cores that are free, and so on. On a
  computer with only two, which also draws the screen, it may be no more: `bench` says. Chains that use one
  another (`mul ~amp`, `mix ~t..`) are kept in one engine, and nothing else passes between
  chains in Glicol, so the set sounds exactly as it does in one engine (the tests render the
  song library both ways and compare every sample). The engines start together and count
  the same samples, so a `seq` in one is in step with a `seq` in another. A small set plays
  in one engine as before; as you add chains while it plays, the new ones go to the next
  engine and the ones playing stay where they are, and the log says when a set first plays
  on more cores. **Glicol cores** in Settings says how many it may use (auto: as many as the
  computer has, up to four), and `susynth bench -chains -cores 0` measures it. Code with two
  chains on one line (`a: …; b: …`), or a script between backticks that runs over lines, is
  not shared.
* **`hpf` and `lpf`, as released or as fixed.** In every Glicol release up to 0.13.5, `hpf`
  lets the bass through, louder than it went in (a saw through `hpf 90.0 1.0` comes out
  thousands of times full scale; the limiter here holds it), and `lpf` is a little quiet.
  Glicol fixed both in December 2026. Code written before then was heard with the fault, so
  it plays that way here unless the set has a line `// glicol: fixed`, which turns the fix on
  for that set.
* **`sawsynth`, `squsynth` and `trisynth`, sharp as released or in tune.** Glicol's three
  synths count 44,100 samples to a second at any rate, so at 48 kHz (as here, and on glicol.org
  where the browser runs at 48 kHz) they play about a semitone and a half sharp (147 cents),
  with attack and decay 8% short. Beside anything in tune, such as a plug-in, an SFZ
  instrument, the built-in singer or a `saw` at a frequency in Hz, they clash. The same line,
  `// glicol: fixed`, puts them in tune; a set without it plays as it always did. This fix is
  susynth's own, and is for 0.13.4.
* **0.13.4, as glicol.org, unless the set asks for another Glicol.** A set is played by Glicol
  0.13.4, the release glicol.org runs. A line `// glicol: 0.13.5` has that release's own engine
  play the set instead, so it sounds as it does on 0.13.5: there a sound scaled by an envelope
  (`mul ~env`) is on the left side alone. 0.13.5 is carried as it was released, without the
  changes 0.13.4 has here, so what it fails on (`reverb`, `expr`, a `meta` script that cannot
  run) is refused, with the way out: leave the line out. The first time a set asks for it, the
  engine is compiled (a moment), and the set starts from the top. Glicol's unreleased code
  (0.14.0-dev) is not carried yet: at the time of writing it plays only the first step of a
  `seq`. The module's engine is built and tested on it all the same, so it can be
  carried when it is released.
* **Samples** are made 48 kHz once as they load, where glicol.org has Glicol step through them
  at their own rate as they play: the same hits, at most a sample (0.02 ms) apart.
* **Over full scale:** glicol.org plays a song that peaks over 1.0 as it is (it clips); here the
  limiter holds it under (`render -raw` writes Glicol's own sound, clipped at 1.0 by the file).

The Help page has the language in short: chains, `~references`, `seq` and its steps, `speed`,
the oscillators, filters, effects and levels, with an example of each.

![The Help page: every key, by page, beside the Layout pane that puts a tool beside the code or in a window of its own](screenshots/help.png)

## Keys

| key | action |
|---|---|
| `Alt+Enter` or `^E` | run the code: Glicol takes it all and changes the chains that differ |
| `Alt+e` | run the cursor's chain alone: the other chains play on as they were last run |
| `^G` | stop; the next run starts from the top of the bar |
| `^P` | stop, or run the code again |
| `^R` | record a WAV · `^S` / `^O` save / open a set (`.glicol`): a name, or a path anywhere (Tab completes). With unsaved changes `^O` is asked for twice, and so is Enter at `^S` with the name of another set |
| `Shift` + arrows | select text (also with Home, End, PgUp, PgDn) · `^A` selects everything |
| `^C` / `^X` / `^V` | copy / cut / paste the selection (with nothing selected: the whole line) |
| `^Z` / `^Y` | undo / redo · `^K` deletes the current line |
| `Alt+u` then a number | mute / unmute that track |
| `Alt+k` then a number | silence that track |
| `Alt+s` then a number | solo that track (`0` clears solo) |
| `Alt+S` | solo the chain the cursor is in, alone; again clears it |
| `Alt+c` | the right-hand pane takes the keys; `Esc` gives them back |
| `Alt+-` / `Alt+=` | level of the chain the cursor is in |
| `Alt+,` / `Alt+.` | close / open a filter on the chain the cursor is in (`Alt+<` / `Alt+>`: big steps) |
| `Ctrl+↑` / `Ctrl+↓` | nudge the number under the cursor (`Shift` for 10×). Or `Alt+↑` / `Alt+↓` |
| `Alt+r` `0`–`9` | the right-hand pane: Tracks, piano roll, Mixer, log, Sounds, Plug-ins, the arrangement, automation, the MIDI device, or none |
| `Alt+K` `1`–`4` | the MIDI devices, with nothing plugged in: a keyboard, pads, faders, or all together (`Alt+K` twice: the last one) |
| `Alt+C` | the chain panel: the cursor's chain, its sound, level, effects, sends and notes, to change with the arrow keys |
| `Alt+N` | the song panel: tempo, time signature, chords and the drummer |
| `Alt+E` | the sample panel: hear, fit, slice and record the set's samples |
| `Alt+T` | the tools menu: MIDI import, stems, glicol.org, balance, and the panels |
| `Alt+A` | the arrangement: the song's sections as a grid, to change with the arrow keys |
| `Alt+W` | automation: a control's moves as a curve and its points |
| `Alt+v` `1`–`8` | Tracks, the piano roll, the Mixer, the log, the MIDI device, or the chain, song or sample panel in a new window |
| `Alt+v` `0` | the code in a new window too, scrolled on its own |
| `Alt+l` | the session log in the right-hand pane; `Alt+↑` / `Alt+↓` scroll |
| `Alt+G` | the notes selected, or the one under the cursor, slide from the ones before them, or stop (away from a note, the whole chain) |
| `Alt+y` | write a chord, chords or a scale by name (`Cm7`, `Am F C G`, `D dorian`) |
| `Alt+U` / `Alt+D` | transpose up / down a semitone: the cursor's chain, or the selected lines' chains |
| `Alt+q` | the swing and humanise of the set, or of one chain (`58 8` · `58/16` · `hat 66` · `50 0` is straight) |
| `Alt+d` | on a note of a `seq`: how hard it is played and how long it is held |
| `Alt+z` | the Sounds page, at the presets |
| `Alt+Z` | save the cursor's chain, with the chains it uses, as a preset of your own |
| `Alt+P` | pack the song, its state and its sample files, to share (`NAME.to-share.glicolpack`) and to go on with (`NAME.working.glicolpack`, with the undo history); `^O` opens either |
| `Alt+X` | export the sound as FLAC, MP3 or WAV (the music keeps playing) |
| `Alt+x` | export a MIDI file (the music keeps playing) |
| `Alt+w` | write the live moves at the end of the set, as `// move` comments |
| `Alt+j` / `Alt+J` | a song's next / previous section when this one ends (`Alt+}` / `Alt+{`: at the next bar) |
| `Alt+g` / `Alt+h` | go to a section by name / hold the section playing |
| `Alt+i` / `Alt+o` | mix in the next set (it starts muted) / fade out the old set; not for Sonic Pi sets yet |
| `Alt+n` / `Alt+p` | next / previous set in the set list |
| `Alt+t` / `Alt+a` | next theme / next audio output |
| `Alt+O` | give the mouse back to the terminal, for its own select and copy; again takes it back |
| `Alt+m` | the pages pop-up (`m` away from the editor) |
| `Alt+f` / `Alt+b` | next / previous page · `Esc` alone goes back to Play |
| `^Q` | quit (asks first if there are unsaved changes) |

**Alt shortcuts:** hold `Alt` and press the key. On a Mac, set `Option` to act as Meta
(Terminal: Settings → Profiles → Keyboard → "Use Option as Meta key"; iTerm: Profiles → Keys →
Left Option key → Esc+). They work over SSH and inside tmux.

**Themes:** Settings › Theme steps through susynth's own three (default-dark, large
for a projector, contrast for a washed-out one) and the themes every pmin program has.
Eleven of the shared themes paint their own page, so they look the same in any terminal. Eight
are light: **silver** (pale grey), **sand** (golden sand), **cream** (paler than sand),
**peach** (very light orange), **meadow** (very light green), **lavender** (very light purple),
**ice** (very light blue) and **sky** (light blue). Three are darks lighter than the usual near-black: **plum** (purple),
**denim** (blue) and **moss** (green).
While one of them is on, the terminal's own background is set to the page's too, so the strip
round the window's edge that no character cell covers is not another colour, and it is put
back when you quit (`MIN_PAGE=0` turns this off; after a `kill -9`, `reset` puts it back).
The screen itself runs from the terminal's first column to its last: there is no blank column
at either side.
Everything takes the theme you choose: the code, the tools, the bands, and the pop-ups and
menus too (contrast's are on its black, as the code is).

![silver, sand and sky in a dark terminal: the code with the Mixer and a menu, and the Settings page](screenshots/light-themes.png)

![cream, peach, meadow and lavender, then ice beside sky, each with the Mixer and a menu, in a dark terminal](screenshots/more-themes.png)

![plum, denim and moss](screenshots/dark-themes.png)

### The mouse

The mouse is on unless you turn it off. Everything it does also has a key, so you never need it.

| where | left click | double click | drag | wheel | right click |
|---|---|---|---|---|---|
| the code | puts the cursor there (on a line's number: selects the line) | selects the word; a triple click selects the line | selects as it goes, and scrolls at the top and bottom | scrolls, leaving the cursor where it is | a menu: run, cut, copy, paste, undo, and the cursor's chain (alone, solo, level, preset) |
| a number in the code | as above | | | `Alt`+wheel turns it up or down, and runs it while the set plays (`Shift` for 10×), as `Alt+↑↓` do | |
| Tracks | chooses the track | opens its code | | moves through the tracks | a menu: mute, solo, level, filter, stop |
| the Mixer | chooses the strip; `m` and `s` under it mute and solo; on the fader, sets it there | | the fader follows the pointer | turns the strip's level up or down | a menu: mute, solo, unity, filter, learn, kept mixes |
| the master's controls (Mixer) | chooses one | Enter | | changes it | |
| Sounds, Plug-ins | chooses the row | Enter: previews, or opens the controls | | moves through the list | a menu of the list's keys |
| the arrangement | chooses the cell | on a chain: in or out of the section; on bars, tempo, key or level: type it; on a section's name: go there | | changes bars, tempo, key or level | a menu: new, delete, order, rename, go, loop |
| automation | on the curve: the nearest point; on the list: that point | types it | | changes the point's value | a menu: value, beat, glide, new, delete |
| the MIDI device | a key plays its note; a pad hits; on a fader's bar, sets it there | | the fader follows the pointer | moves the fader | a menu: record, takes, octave, velocity, length |
| the log | | | | scrolls | |

![Part of the bass line selected by dragging, and the right button's menu over it: run, cut, copy, the chain's level and more](screenshots/mouse-menu.png)

![The Mixer beside the code after three clicks and the wheel: bass muted (M), lead soloed (S), pad turned down to -8 dB](screenshots/mouse-mixer.png)

A click on the code gives the editor the keys; a click on the tool beside it gives the tool the
keys, as `Alt+c` does. The bands, the line between the panes (drag it to resize them), the page
rail and the pages of lists (Sets, Sounds, Help, Settings…) work as in every pmin program:
click a row to choose it, double-click to open it, and right-click for a menu of its keys.

While susynth has the mouse, your terminal's own select and copy wait. Most terminals
still select while you hold `Shift` (on macOS, `Fn` in Terminal or `Option` in iTerm2). Or press
`Alt+O`, or set Settings › Mouse to off, to give the mouse back to the terminal until you take
it again; the choice is kept. Dragging needs a terminal that reports the pointer moving, as
most do; with `MIN_HOVER=0` (for a slow SSH link) clicks and the wheel still work, but not
dragging. In tmux, turn its mouse on (`set -g mouse on`) for clicks to reach susynth.

The frame is banded: each pane's heading is a band with its name on blue, the row the cursor
is on is marked with `▸` rather than shaded, and pop-ups are small banded pages with their
keys along the bottom. Every key, for every page, pane and pop-up, is on the Help page.

## Reference

### Where things are kept

| What | Linux / macOS default | Change with |
|---|---|---|
| Sets, recordings, samples, instruments, your presets, the library and the modules you added | `~/.local/share/susynth/` | `SUSYNTH_DATA` |
| Settings, set list, learnt MIDI knobs | `~/.config/susynth/` (macOS: `~/Library/Application Support/susynth/`) | `SUSYNTH_CONFIG` |
| Glicol's engine, compiled | `~/.cache/susynth/` (macOS: `~/Library/Caches/susynth/`) | `SUSYNTH_CACHE` |
| Copies of work that was not saved, offered at the next start | `~/.local/state/susynth/recovery/` | `SUSYNTH_DATA`: in its `recovery` folder, where that is set |
| The socket by which a `susynth view` window reaches the one that plays, while it runs | `$XDG_RUNTIME_DIR/susynth/`, or `/tmp/susynth-` and your user's number | `XDG_RUNTIME_DIR` |
| A song's state: its mix, plug-in sounds, settings, view and undo history | beside the set: `song.glicol` has `song.state` | |

The settings are in `config.json`, which can be edited by hand. Where it has a mistake, susynth
says so with the line, and keeps the file as `config.json.1` (or the next free number) before it
saves its own: a setting with a wrong value is at its default and the others are as you wrote
them, and with a comma too many or too few all of them are at their defaults.

Deleting the cache is safe: the engine is compiled again on the next launch. What was compiled
for a module you have since replaced or removed is deleted by susynth itself, once no susynth
that is open uses it.
`SUSYNTH_PLUGIN_PATH_ONLY=1` looks for plug-ins only in `CLAP_PATH` and `VST3_PATH`.

### Build

Needs Go 1.26+. Dependencies are vendored, so it builds offline. `make build` builds
`susynth` and `susynth-plughost`; a release ships both, and `susynth
install` puts both on the PATH, with the manual page (`cmd/susynth/susynth.1`,
built into the program). A test keeps the page in step with the program's usage.

```
make dist     # archives for linux amd64/arm64, macOS amd64/arm64, windows amd64, with SHA256SUMS
make test     # vet + tests
```

**Glicol's reader and its engine** are not in this repository. Their source, the crate that
wraps Glicol, the changes made to Glicol, the tools that run the engine natively and the
build that makes the module's files are in the
[Glicol module's](https://github.com/CurtisD4q/susynth-glicol-module), whose README says how.
susynth's tests fetch that module at a commit written in `internal/modtest`.

`susynth events set.glicol` says what the whole program does with a set, with no sound:
every note with where it lights in the code, the chains as they change, a song's sections and
what the log says, each on the sample it happens on, of 48,000 a second. A chain that a section leaves out is
told of too, though it is not heard. It is 8 seconds of the set, or `-seconds 4`: what comes before they are over, and not a note that begins as they end (`-then other.glicol` runs a change
halfway, as `Alt+Enter` would):

```
0 ran lines 1-18
0 note bass 40.00 sawsynth 0.210s lights 8:10-12 40
480 chains drums snare hats bass keys melody
12203 note melody 81.00 squsynth 0.155s lights 15:30-32 ~m
```

### Libraries

* [Glicol](https://github.com/chaosprint/glicol) 0.13.4 (MIT): the language and its engine, the release glicol.org runs. It is in the Glicol module, not in the program.
* [wazero](https://github.com/tetratelabs/wazero) v1.12 (Apache-2.0): runs a module's reader and engine.
* [goja](https://github.com/dop251/goja) (MIT) runs the JavaScript in `##...#`. It is in the Glicol
  module too, not in the program.
* [oto](https://github.com/ebitengine/oto) v3.5.1 for audio output, with purego,
  jfreymuth/pulse and x/sys.
* hajimehoshi/go-mp3 (Apache-2.0) and jfreymuth/oggvorbis (MIT), with which min-media reads MP3 and Ogg files.
  `THIRD-PARTY.md` lists every library with its licence.
* pmin's libraries: [min-kit](https://github.com/CurtisD4q/min-kit) runs the terminal and
  draws everything around the panes, as it does for pmin's other programs; min-base,
  min-contracts, min-media, min-sys and min-tools under it. susynth is one of the
  programs built with [pmin](https://github.com/CurtisD4q/pmin) (tier `example` in
  `pmin.json`). They are private repositories, vendored like the rest, so the build works
  offline.

### Real-time priority (Linux)

The thread that makes the sound asks Linux to run it ahead of ordinary programs. Settings ›
**Real-time priority** says whether it was given, and Enter gives the command for this copy:

```sh
sudo setcap cap_sys_nice+ep "$(command -v susynth)"
```

or put your user in a group allowed it (many audio setups use `audio`, with
`@audio - rtprio 95` in `/etc/security/limits.d/audio.conf`). Without it susynth plays
at ordinary priority. On a computer with a single processor it is
not asked for, as the rest of susynth needs that one too. `susynth soak set.glicol` plays a set as the editor does and
reports how safely: render time against the time it had, and dropouts with their causes.

**How a set is read.** The module's reader reads the text, and what every language's sets have
in common (tempo, song, buses, plug-ins, moves) is `kit/songmodel`'s. What only Glicol has is
read in the Glicol module.
A command that writes into the set makes a rewrite of it and gives it to `App.rewrite`
(`internal/ui/rewrite.go`), so each is one edit to undo and the cursor stays on its line.
Every Alt key, those made and those kept for what is planned, is in
`internal/ui/keymap.go`, and a test holds the code to it.

**The sound written down.** `internal/live/testdata/sound.txt` has, for 77 sets (the compat
programs, the template sets, the examples, and sets that use every kind of comment, the
groove, samples, and sections with their own tempo, key and level), a
hash of the samples, a hash of the notes and the level of each side in each half second.
`TestTheSoundOfEverySetIsAsItWas` fails when any of them changes. After a change that is
meant to change the sound, on amd64 (and where a new Glicol module, built with a newer Rust,
has moved a sum's last bit: the test then says the samples differ and the levels do not):

```
go test ./internal/live/corpus -run TestTheSoundOfEverySetIsAsItWas -update
```

**Static checks.** Beyond `go vet`, staticcheck and the CI's lint: `deadcode ./...` (what
the program itself never reaches; what is left is kept for tests on purpose:
`audiotest`, `sfztest`, `vst3.WritePreset`, `synth.ParseWAV`, `synth.BuiltinWord`, and the
input queue that only macOS and Windows use) and `errcheck`. The readers of text and of data from outside have fuzz tests, whose seeds
run with the ordinary tests: `go test ./kit/music -fuzz FuzzWhatIsTyped`, `./internal/osc -fuzz FuzzParse`,
`./internal/link -fuzz FuzzDecode`, `./internal/plugin/vst3 -fuzz FuzzParsePreset`,
`./internal/midi -fuzz FuzzReadSMF`, `./kit/score -fuzz FuzzReadDoc`,
`./internal/synth -fuzz FuzzSoundFiles`, `./internal/songpack -fuzz FuzzOpen`,
`./kit/plan -fuzz FuzzRead`. Every kind of line a
set can have says where in the editor it is changed without typing it, or why it is typed
(`internal/ui/controls.go`), and a test fails for one that does not.

### Verification status

Verified in a sandbox, by tests that run Glicol's real engine:
* notes, chains and refusals, against the kept events;
* the piano roll, MIDI export and notes to MIDI and OSC;
* live input through `~input`, and OSC messages setting numbers;
* mixing a set in with chains of the same name;
* live moves written and played back;
* the panels and the steps: each key pressed, and the line it writes read back; the messages
  that do the same; a set or its sound file changed on disk while it is open;
* MIDI files in and out, chords, patterns, the drummer, slides, time signatures, slices and
  hits moved to the beat, by the notes and the sound that come of them;
* SFZ instruments;
* notes played by hand on Glicol's synths and on instruments, takes recorded and played,
  a section's tempo and key to the sample, swing, levels and lengths, bounces;
* plug-ins, with the real helper and the repository's test CLAP plug-ins: a chain's notes
  through an instrument, a chain through an effect, and delay compensation to the sample;
* rendered levels (no clipping) and the editor's pages and layouts at many sizes;
* the mouse, by clicks, drags and the wheel sent at the cells where the screen drew the code,
  a Mixer strip's `m`, `s` and fader, a track, and the MIDI device's keys and faders; and in a
  terminal (tmux), by the reports a terminal sends written to the program's input: a drag
  selecting code, the right button's menu, Copy chosen in it, and the Mixer's `m`, `s` and
  wheel (the mouse screenshots were taken so);
* the sound of 77 sets, to the sample, against what is written down
  (`internal/live/testdata/sound.txt`);
* a corpus of glicol.org-style programs (`internal/live/testdata/compat`): each of `ok/` plays
  with no refusal and under full scale, each of `refused/` is refused for the reason it says, and
  each of `missing/` plays without the samples it says there are none of.
  Among them are all 22 programs of glicol.org's tour and demo pages, as the site has them;
* the sound of those 22 against glicol.org's own: each recorded from the site's engine in a
  browser (taken off the speakers) and measured beside this program's render, for level,
  loudness over time, spectrum and stereo. Level agrees within 0.1 dB and spectrum within
  0.5 dB, apart from the two that pick their samples and pitches at random; that measure is
  how 0.13.5's silent right side under `mul ~env` was found. It was made when glicol.org's samples
  were in the program; the six of the 22 that name one are now silent where they do.

The screenshots were taken from the program running in a terminal, with free CLAP plug-ins
from Ubuntu's packages (Dragonfly Reverb, LSP, DISTRHO's Nekobi and Kars) loaded and playing,
the piano and Rhodes downloaded with `susynth instruments install`, and viewer windows
and a tmux pane joined to it. The sound went nowhere (`-sink none`), so they show what was
played, not what was heard.

The MIDI device, the arrangement and automation were driven the same way, by keys typed
into a terminal (a take was recorded so).

**Not verified:** a physical mouse in each terminal program (kitty, GNOME Terminal, iTerm2…:
they send the reports the tests send, SGR, but were not each tried), how late a key is heard through a real sound card (the device's figures
are what the program knows: how far ahead it works, and the sound server's chunk), a real sound card, macOS and Windows, real MIDI devices, SuperDirt,
VST3 and commercial plug-ins, the bass and drum instruments, and listening.

### Known gaps

* **The panels and the steps** (`Alt+C`, `Alt+N`, `Alt+E`, and `Enter` in Tracks) are checked by
  tests that press their keys and read the set, and by runs in a real terminal with the set
  playing. The mouse on them (clicks, the wheel, right-click menus) is checked by no run, only
  by being made the same way as the other tools'. Each panel has one cursor, which its own
  window shares with the pane beside the code. The chain panel shows the set's own lines, not
  those of its sound file. The sample panel has no picture of a sample the set records, and
  does not play one; slices are heard at the engine's rate only.
* **Slides, hits moved to the beat and the stem separator** are measured (pitch by time, where
  hits land, stems against the true parts of one song), not judged by ear.
* **From susynth-sonicpi, not here:** Ruby's helpers (`define`, `in_thread`); chords and
  scales are written by `Alt+y`, and `Alt+e` runs the cursor's chain alone.
  Send buses, sidechain, sections, recording and fitting samples are here as comments.
* **Notes played by hand** on Glicol's own synths last as long as the synth's attack and
  decay: Glicol has no key to hold. Four sound at once. In a take, a chord's notes past
  its first have no level or length of their own (`vel` and `len` are the first note's).
* **A bounce** is made again each time the set starts.
* **Plug-ins:** CLAP on Linux and macOS, VST3 on Linux. A plug-in's own window (its GUI) is
  not opened: it is driven from comments and its page, whose curves are sketches from its
  controls, not the plug-in's own drawings. An instrument is held for its synth's attack and
  decay, and plays at 0.8 of its loudest, unless `// CHAIN len` and `// CHAIN vel` say
  otherwise.
* **Two notes in one step with nothing between them** (`6060`) make Glicol 0.13.4's synths
  give no sound: write a rest between them (`60_60_`), as the swing does for you.
* **The SFZ player** leaves out filters, LFOs, pitch envelopes, release and pedal samples and
  key switches. Live, a sample's first note may be missed while its file is read.
* **Moves and a section's tempo:** written moves are timed at the tempo the set starts at,
  so after a section with a tempo of its own they are no longer on its beats.
* **Link** shares tempo, beat and the first bar; IPv4 networks only.

## Licence

[LICENSING.md](https://github.com/CurtisD4q/susynth/blob/main/LICENSING.md) says in one page, for a person
who is no lawyer, which licence covers which part of susynth and its modules.

Apache 2.0, copyright Curtis D4Q (`LICENSE`, `NOTICE`). `LICENSES.md` lists what in this
repository is under another licence, and where it is: one table the program holds, the sung
vowels' formants, is Sonic Pi's, under the Eclipse Public License 2.0. Each module has its own: the Glicol
module (Glicol's engine and our Glicol code) is MIT; the Sonic Pi module (the language, its synths and samples, and the effects) is GPL-3.0 and a program of its own. Versions up to 1.5.2
had all of these inside one program, released under MIT: what is our own in them stays under MIT,
and what came from others is under its own licence.
