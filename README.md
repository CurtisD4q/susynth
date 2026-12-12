# susynth-sonicpi

A terminal instrument for live-coding music in **Sonic Pi's language**. You write
`live_loop`s in an editor pane, press `^E`, and hear the change on the loop's next
pass. One standalone Go binary: no cgo, no Ruby to install, no external player programs.

It **plays Sonic Pi code you find online**, with **Sonic Pi's real samples** and its
**moving effects** (`slicer`, `wobble`, `flanger`, …): all 34 example songs that ship with
Sonic Pi play with nothing left out. Beyond Sonic Pi, it hosts **CLAP and VST3 plug-ins**,
plays **SFZ instruments**, has a **mixing desk**, **send buses** and **sidechain**, arranges
songs in **sections**, and keeps time with others over **Ableton Link**.

**Install:** `curl -fsSL https://raw.githubusercontent.com/CurtisD4q/susynth-sonicpi/main/install.sh | sh` (Linux; there are macOS builds too, which are not tested; [more ways below](#install)).

```ruby
use_bpm 120

live_loop :drums do
  sample :bd_haus
  sleep 0.5
  sample :drum_snare_hard, amp: 0.8
  sleep 0.5
end

live_loop :bass do
  sync :drums
  use_synth :tb303
  play (ring :e2, :e2, :g2, :a2).tick, release: 0.2, cutoff: rrand(70, 110)
  sleep 0.25
end
```

![susynth-sonicpi playing the starter set: the code on the left lights up as each sound plays, and each loop's last bar runs along on the right](screenshots/play.png)

## Contents

* [How it works](#how-it-works)
* [Install](#install): [prerequisites](#prerequisites), [build from source](#build-from-source), [quick start](#quick-start)
* [Guide: play live](#guide-play-live): from your first loop to performing a set list
* [Mix and arrange](#mix-and-arrange): choosing tracks, the Mixer, live moves as code, send buses, sidechain, songs in sections
* [Use more than one monitor](#use-more-than-one-monitor): Tracks, the piano roll, the Mixer or the log in windows of their own
* [Plug-ins and instruments](#plug-ins-and-instruments): CLAP and VST3 instruments and effects, presets, SFZ instruments
* [Play with others](#play-with-others): Link, MIDI in and MIDI learn, live audio input, OSC
* [Playing Sonic Pi code](#playing-sonic-pi-code): how much plays, the language, samples, synths, effects
* [Keys](#keys)
* [Reference](#reference): where things are kept, build, libraries, verification status, known gaps

The screenshots were taken in a terminal 120 columns wide, with audio off (so the bottom band says
`audio: silent`) and, in most, one other Link program on the network.

## How it works

```
  terminal UI (Go)  ──code──▶  live (Go middleman)  ──"run" / "advance to t"──▶  Ruby sandbox
        ▲                         │        ▲                                      (CRuby 4.0 in
        │ tracks, errors, puts    │        └──── timed notes, errors, puts ─────  WebAssembly)
        │                         ▼
        └──────────────── audio engine (Go) ──▶ sound card / WAV / MIDI / OSC
```

* **Real Ruby.** Your code runs in CRuby 4.0, compiled to WebAssembly and run by
  [wazero](https://github.com/tetratelabs/wazero), a pure-Go runtime. Everything Ruby can
  do works: methods, `define`, blocks, `each`/`map`, hashes, string interpolation, classes.
* **Sandboxed.** The Ruby side has no network and no file system, and 1 GB of memory. It
  can only make sound.
* **Quick to start.** Ruby is compiled for your computer once, and kept with a snapshot of
  itself with Sonic Pi's runtime loaded: a launch has it ready in about half a second, a
  restart at once (see [Starting Ruby](#starting-ruby)).
* **Sonic Pi's runtime, rewritten.** `internal/rubyvm/runtime.rb` implements Sonic Pi's
  API in Ruby: `live_loop`, `in_thread`, `sync`/`cue`, `play`, `sample`, `sleep`, `use_bpm`,
  `use_synth`, `with_fx`, synth and sample defaults, `ring`/`tick`/`look`, `chord`, `scale`,
  `spread`, `knit`, `line`, `range`, `rrand`/`choose`/`dice` (from Sonic Pi's own random stream, so
  a seed gives the same choices as in Sonic Pi),
  `define`, `at`, `density`, `set`/`get`, `puts`. Each loop is a Ruby Fiber with its own
  virtual time; `sleep` hands control back to a scheduler that always runs the thread that is
  furthest behind, so timing is exact and never depends on the real clock. Each block and
  method in your code counts its passes as it runs, so a loop that never sleeps is stopped on
  its own while the others play on.
* **The middleman** (`internal/live`) keeps Ruby's virtual time about 250 ms ahead of the
  audio (500 ms while a change is on its way in, so even a slow computer takes it in on time), turns the notes Ruby plays into sample-accurate engine hits, and brings errors and
  `puts` back to the screen.
* **The audio engine** (`internal/engine`) starts every note on its exact sample and mixes,
  records, and sends MIDI/OSC as before.
* **Plug-ins** run in a helper program, `susynth-sonicpi-plughost`, one per plug-in, so one that
  crashes cannot take susynth-sonicpi down (see [How plug-ins run](#how-plug-ins-run)).

Sonic Pi's synth, sample and effect **names** all work (see
[Playing Sonic Pi code](#playing-sonic-pi-code)). The synths are susynth-sonicpi's own voices,
modelled on Sonic Pi's designs (no SuperCollider); the samples are Sonic Pi's own. The Sounds
page lists every name. Put your own `.wav`, `.flac`, `.aiff`, `.mp3` or `.ogg` files in the samples folder to add
samples (`sample :mybank, 2`, `sample :kick`, or `sample "~/path/to/file.wav"`); a file of
your own with a built-in's name plays instead of it.

The engine works in 32-bit float to the sound card and records 24-bit WAVs. Synths have
Sonic Pi's ADSR envelope (`attack:`, `decay:`, `sustain:`, `release:` and their `_level`s) and a
24 dB resonant low-pass (`cutoff:`, `res:`); `:tb303` adds its filter envelope (`cutoff_min:`,
`cutoff_attack:`, …). Every `with_fx` effect is an effect unit as in Sonic Pi (see [Effects](#effects)).

## Install

One command downloads the latest release, checks it against its checksum and installs it (Linux; the macOS builds are not tested):

```
curl -fsSL https://raw.githubusercontent.com/CurtisD4q/susynth-sonicpi/main/install.sh | sh
```

That is the whole job: no Go, no source checkout and no access to any other repository is needed. `susynth-sonicpi` goes into `~/.local/bin`. If that folder is not on your PATH, the installer prints the line to add. Installing ends by compiling Ruby for this computer (10–15 s, once), so even the first launch starts at once. After that, run `susynth-sonicpi` from anywhere; `man susynth-sonicpi` has its manual. To install for everyone in `/usr/local` instead, add `-s -- --system` after `sh`; then each person's first launch compiles Ruby for them. On Windows, unpack the `windows-amd64` archive and put `susynth-sonicpi.exe` in a folder on your PATH.

The command makes two checks before it installs anything. The checksum shows the download arrived whole. The build attestation shows who built it: that the archive came out of this repository's release workflow. The second check needs the [GitHub CLI](https://cli.github.com), logged in; without it the script says so and goes by the checksum. Put `ATTEST=require` before `sh` to refuse the install unless both checks pass.

Or by hand, which also works on a machine with no internet: download the archive for your machine and `SHA256SUMS` from Releases, carry them over, and run `sha256sum -c --ignore-missing SHA256SUMS`. Where the GitHub CLI is available, `gh attestation verify susynth-sonicpi-*.tar.gz --repo CurtisD4q/susynth-sonicpi --signer-repo CurtisD4q/pmin` checks who built it. Then unpack it and run `./susynth-sonicpi install`. The download can be deleted afterwards.

`susynth-sonicpi version` says which release you have; the Help page shows it too.

To remove it: `susynth-sonicpi uninstall`, which takes away the program, its helper and its manual page. Your settings and data are kept.

### Prerequisites

To **run** a prebuilt binary:

| What | Needed? | Details |
|---|---|---|
| Operating system | Yes | Linux (x86-64 or ARM64): where susynth-sonicpi is developed and tested. There are macOS builds (Intel and Apple Silicon), which are not tested. On Windows only `render`, `check` and `midi` work; the live editor needs a Unix terminal. |
| Terminal | Yes | UTF-8 with 256 colours (almost any modern terminal), at least 60 × 12; 120 × 32 or larger is comfortable. |
| Sound | Recommended | Linux: PulseAudio or PipeWire, or ALSA (`libasound.so.2`, installed on nearly every desktop). macOS: nothing extra. Without sound it runs silent and can still record. |
| Disk space | Yes | About 55 MB for the program, plus about 90 MB of cache, made when it is installed: Ruby compiled for this computer (75 MB) and a snapshot of it started (16 MB). |
| Ruby, SuperCollider, Sonic Pi | No | Ruby is built in. No other music software is needed. |
| Your own samples | Optional | `.wav` (8/16/24/32-bit or float), `.flac`, `.aiff`, `.mp3` or `.ogg` files in the samples folder. |
| Plug-ins | Optional | CLAP plug-ins (Linux, macOS) and VST3 plug-ins (Linux). |
| MIDI devices | Optional | Linux: keyboards and controllers in through the ALSA sequencer or a raw MIDI device (for example `/dev/snd/midiC1D0`); a raw device for MIDI out. |
| SuperDirt | Optional | Only if you want to send notes to SuperCollider over OSC. |

To **build** from source:

| What | Needed? | Details |
|---|---|---|
| Go | Yes | 1.25 or newer. Dependencies are vendored, so no internet is needed. |
| C compiler | No | The build uses `CGO_ENABLED=0`. |
| make | Optional | For `make build`, `make dist` and `make test`; plain `go build` works too. |
| C compiler + cgo | Optional | Only for `go test -race`. |

### Build from source

Needs Go 1.25 or newer. Every library is vendored, so nothing else is fetched:

```
git clone https://github.com/CurtisD4q/susynth-sonicpi
cd susynth-sonicpi
make install        # builds, then installs into ~/.local/bin
```

After `make install` the cloned folder can be deleted. To clone over SSH instead, use `git@github.com:CurtisD4q/susynth-sonicpi.git`; when updating the vendored pmin libraries (`go get`, `go mod vendor`), tell git once to fetch them over SSH too: `git config --global url."git@github.com:".insteadOf "https://github.com/"`.

### Quick start

Once installed:

```
susynth-sonicpi                             # open the live editor
susynth-sonicpi examples/first.rb
susynth-sonicpi render -seconds 30 set.rb   # render a WAV, no sound device needed
susynth-sonicpi midi -seconds 30 set.rb     # export a Standard MIDI File
susynth-sonicpi check set.rb                # syntax check, then run 8 s silently to catch errors
susynth-sonicpi samples                     # list loaded sample banks (and the built-in count)
susynth-sonicpi samples install tr808       # download a free sample library (see: susynth-sonicpi samples packs)
susynth-sonicpi instruments                 # free SFZ instruments to download (piano, Rhodes, bass, drums)
susynth-sonicpi plugins                     # the CLAP and VST3 plug-ins found
susynth-sonicpi devices                     # audio outputs and MIDI devices
susynth-sonicpi warm                        # compile Ruby now (installing does it), so it starts at once
```

#### Starting Ruby

susynth-sonicpi compiles Ruby to machine code for your computer once (10–15 s) and keeps it in
`~/.cache/susynth-sonicpi/ruby` (about 75 MB), with a snapshot of Ruby started and Sonic Pi's runtime
loaded (16 MB). From the snapshot, Ruby is ready in about half a second at every launch,
and at once after a restart. `susynth-sonicpi install` makes both, so the first launch is as quick as
any other. `susynth-sonicpi warm` makes them on their own: for a copy that was not installed, or one
installed with `--system` or through `sudo`, which leave them to each person's first launch.
A launch that still has to compile opens the editor at once and says so in the bottom band;
code you run meanwhile plays as soon as Ruby is ready. `SUSYNTH_SONICPI_SNAPSHOT=off` starts Ruby without the
snapshot, which takes about half a second longer.

![When Ruby still has to be compiled, the editor is ready at once and the bottom band says so](screenshots/coldstart.png)

Audio is built in (PulseAudio/PipeWire, ALSA, CoreAudio, WASAPI via oto), with a fallback to
`pw-cat`/`paplay`/`aplay`. With nothing, it runs silent and `^R` still records a WAV. On Linux
with PulseAudio or PipeWire, susynth-sonicpi plays to the sound server directly and asks it what has
been heard, so the piano roll's line meets the sound.

## Guide: play live

### 1. Start it

Run `susynth-sonicpi`. The editor opens with a starter set already in it. If Ruby was not compiled
when susynth-sonicpi was installed ([Starting Ruby](#starting-ruby)), the band at the bottom says
*compiling Ruby (first run only)…* the first time; you can read and edit while it finishes,
and anything you run in the meantime starts as soon as Ruby is ready.

The screen has four parts (see the picture at the top). Each pane's first row is its heading:
a band with the pane's name on blue, and beside it what is worth knowing now.

* **Code** (left): your code. A green bar in the left margin marks lines that are running;
  a red bar marks a line with an error. A dotted bar (`┊`) marks the block `^E` will run.
  The line the cursor is on has its number in blue.
* **Tracks** (right, after a line): two rows per running `live_loop`: its number, name, meter
  and level, then a one-bar step display. The `◆` is where the bar is now. `Alt+r` then a
  number puts another tool here: the piano roll, the Mixer, the log, Sounds or Plug-ins ([more](#change-what-the-right-hand-pane-shows)).
* **Bottom band**: the page, the set (`•` when it has changes not saved), then playing or
  stopped with the tempo, the bar and its beats, and recording. At its right: Link, the song
  section playing, anything waiting, and where the sound goes. While `Esc` is waiting for a
  shortcut it shows `Esc…`.
* **Message row** (last): the latest error, `puts` or action. It stays until something newer
  replaces it. `Esc` does not clear it.

The pages are Play, Sets, Recordings, Sounds, Settings, Help, Perform, Mixer, Plug-ins, Tracks
and Piano roll. Press `m` to open them as a pop-up in the middle of the screen (in the editor
on Play, where `m` types the letter, press `Alt+m`): `↑` `↓` choose one and `Enter` opens it.
Or step through them with `Alt+f` and `Alt+b`. Nothing is drawn down the left of a page: a
page has the whole width.

**Tracks** and **Piano roll** are the two tools the pane beside the code shows first, each
with a page to itself. On the Tracks page the keys are the tracks' without `Alt+c` first:
`↑` `↓` choose a track, `←` `→` move its level, `u` mutes, `s` solos, `,` `.` close and open
its filter, `k` stops it, and `Enter` goes to its `live_loop` in the code. The steps spread
to fill the width. The Piano roll page shows more beats of the past the wider it is.

### 2. Play the starter set

Press `Alt+Enter` to run the whole buffer. Drums, hats, an acid bass and a melody
start together. Press `^G` to stop everything.

### 3. Write your first loop

Clear the starter text with `^A` then `Delete`, and type:

```ruby
live_loop :beat do
  sample :bd_haus
  sleep 1
end
```

Put the cursor anywhere inside the loop and press `^E`. A kick plays once a beat. Every
`live_loop` needs a name (`:beat`) and must `sleep` somewhere inside it.

### 4. Change it while it plays

Edit the loop and press `^E` again. You hear the new version from the next beat, and it
carries on from the same place in the loop, so the music never stops or jumps:

```ruby
live_loop :beat do
  sample :bd_haus
  sleep 0.5
  sample :drum_snare_hard
  sleep 0.5
end
```

`^E` runs the Ruby block the cursor is in: the whole `live_loop` (or other `do`/`end`),
even when that block has blank lines inside it. A dotted bar in the margin shows the lines
that will run. `Alt+Enter` runs the whole file again.

**Changes heard** in Settings says when a change reaches the music: on the **next beat** (the
default), the **next bar**, or the loop's **next pass**, which is how Sonic Pi does it. With
next beat or next bar, susynth-sonicpi quietly runs the new version from the start of the pass the
loop is in, then switches to it on the beat, so a change half-way through an 8-bar loop is
heard in place, at the right point in the loop. A change lands at least half a second after
you run it, on the first beat or bar from then: taking it in is Ruby's heaviest moment, and the
half second lets even a busy computer do that without a note coming late. The first run always
starts at once.

While you edit, the code lights up as it plays: each `play` or `sample` turns amber and bold
for a moment when its sound starts. Nothing in the code is shaded: the line the cursor is on
has its number in blue, and a line with a mistake has it written under the code in red.

**Live knobs:** put the cursor on a number and press `Ctrl+↑` / `Ctrl+↓` to nudge it
(`Shift` for ten steps: 0.8 becomes 0.9, or 1.8). While music plays, each nudge runs the loop
again, so you hear it on the next beat. One `^Z` takes back a run of nudges. Where
`Ctrl+↑` / `Ctrl+↓` are taken (macOS uses them for Mission Control), press `Alt+↑` /
`Alt+↓` instead.

### 5. Copy, cut, paste and undo

* Hold **Shift** and use the arrow keys (or Home, End, PgUp, PgDn) to select; `^A` selects
  everything.
* `^C` copies and `^X` cuts the selection. With nothing selected they copy or cut the whole
  line the cursor is on. `^V` pastes.
* `Backspace` or `Delete` removes the selection. `^Z` undoes and `^Y` redoes.
* To paste code from another app (a browser, Sonic Pi, a text file), use your terminal's own
  paste: `Ctrl+Shift+V` on most Linux terminals, `Cmd+V` on macOS. It arrives as one block,
  indentation intact. To start from an empty editor, press `^A` then `Delete` first.
* What you copy also goes to the system clipboard in terminals that support it (kitty,
  WezTerm, iTerm2, Alacritty, foot, Windows Terminal and others). Where it isn't, select
  with the mouse and use the terminal's copy.

![The :drums loop selected with Shift and the arrows, while the set plays](screenshots/select.png)

A handy live move: duplicate a loop with `^C` `^V`, rename the copy, change it and press `^E`.

### 6. Add more loops and keep them in time

A blank line between loops is for you, not for `^E`: the block follows `do`/`end`. Use
`sync` so a new loop starts on the beat of another:

```ruby
use_bpm 120

live_loop :beat do
  sample :bd_haus
  sleep 1
end

live_loop :bass do
  sync :beat
  use_synth :tb303
  play (ring :e2, :g2, :a2, :g2).tick, release: 0.3, cutoff: 90
  sleep 1
end
```

`use_bpm` sets the tempo (Sonic Pi starts at 60). `(ring …).tick` steps through the notes,
one per pass.

### 7. Add effects

Wrap sounds in `with_fx`:

```ruby
live_loop :keys do
  sync :beat
  use_synth :prophet
  with_fx :reverb, mix: 0.5 do
    play chord(:e3, :minor), release: 2, amp: 0.5
  end
  sleep 4
end
```

Available effects: `reverb`, `gverb`, `echo`, `ping_pong`, the `lpf`/`hpf` family, `bitcrusher`,
`krush`, `distortion`, `tanh`, `compressor`, `normaliser`, `eq`, `level`, `pan`, and
the moving ones, synced to the beat: `slicer`, `panslicer`, `tremolo`, `wobble`, `ixi_techno`
and `flanger`. There are also `bpf`, `rbpf`, `nbpf`, `nrbpf`, `band_eq`, `ring_mod`,
`octaver`, `vowel`, `mono`, `pitch_shift` and `whammy`. `control` on an effect (`with_fx
:slicer do |s| … control s, phase: 1`) changes it for the sounds that start after it.
`autotuner` retunes what is played in it. The Sounds page lists them all. For one effect
shared by several loops, see [send buses](#send-buses); for plug-in effects, see
[effect plug-ins](#effect-plug-ins).

### 8. Find sounds

Press `Alt+m` and choose Sounds. Groups fold open and shut with `←` / `→`. Choose
a synth or sample and press `Enter` to hear it, or `i` to insert an example into your set.
`Esc` returns to the editor.

![The Sounds page: Sonic Pi's synths with what each sounds like; Enter plays a preview](screenshots/sounds.png)

### 9. Use your own samples

Put sound files (`.wav`, `.flac`, `.aiff`, `.mp3` or `.ogg`) in the samples folder (shown on the Settings page; by default
`~/.local/share/susynth-sonicpi/samples`):

* a folder `samples/kit/` becomes `sample :kit, 0`, `sample :kit, 1`, …
* a file anywhere in there, `kick.wav`, can also be played as `sample :kick`
* or give a path: `sample "~/Music/loop.wav"`

Files at any sample rate (44.1 kHz, 96 kHz, …) are converted to 48 kHz once, when they load,
so they play at normal speed exactly as recorded. Stereo files stay stereo (`pan:` then works
as a balance), and `rate:` changes are band-limited, so fast playback doesn't alias. A sample
that starts or stops mid-sound (`start:`, `finish:`, `kill`) ramps over a millisecond, as in
Sonic Pi, so it doesn't click.

On Settings, choose *Samples* and press `Enter` to reload after adding files.

#### Free sample libraries

susynth-sonicpi can download three free (CC0) libraries into the samples folder:

```
susynth-sonicpi samples packs            # what there is
susynth-sonicpi samples install tr808    # the Roland TR-808, every drum at every setting (13 MB)
susynth-sonicpi samples install vcsl     # Versilian Community Sample Library: ~4,200 instrument recordings
susynth-sonicpi samples install vsco     # VSCO 2 Community Edition: ~3,200 orchestral recordings
```

Each folder of a library becomes a bank named after the pack and the folder,
for example `sample :tr808_bd8, 3`; `susynth-sonicpi samples` lists them. The
licence and credits go in `samples/licences/`. If a download is cut short, run
the same command again: finished files are kept. VCSL and VSCO are large, so
check your free disk space first. The TR-808 set was released as CC0 by the
TidalCycles project, but it hasn't been confirmed that the original recordist
agreed to that.

Files in the samples folder are only read when they are first played, so a
big library costs nothing until it is used. If too much is loaded at once, the
samples played longest ago are let go and read again when next needed.

For whole sampled instruments (a piano across the keyboard, say), see
[SFZ instruments](#sfz-instruments-without-a-plug-in).

### 10. Watch the piano roll

Press `Alt+r` then `2` to swap the Tracks pane for a live piano roll. It scrolls as the music plays:

* time runs left to right, and the bright line near the right edge is *now*; notes still to
  come are in a darker tone of their colour
* pitched notes sit on a grid of whole octaves, with every row named down the left by its lowest
  note, so the names step evenly (`c`, `a`, `fs`, `eb` when a row holds three notes): the C rows
  are bright and have a thin rule along their top edge, so each octave stands out; drums and
  samples get their own lanes underneath
* the grid stays put while you play: it's laid out from everything your loops have played, not
  just the notes on screen, so it only grows, by a whole octave or a new lane, when a loop goes
  somewhere new. It fits itself again when you run the whole set (`^E` with nothing selected)
  or a loop stops
* each live_loop has its own colour (key along the bottom); muted loops turn grey
* dashed lines mark the beats, and the same in bold marks each bar
* it scrolls smoothly: notes slide an eighth of a character at a time, at any tempo, and a
  note on a bar always begins on its bar line. Notes played end to end take turns at a second shade, so you can tell them apart.
  If your terminal's font draws part blocks with gaps, set **Piano roll motion** to `steps` in
  Settings and it moves a whole character at a time
* the line follows the sound itself through PulseAudio or PipeWire. With another output, if
  notes are heard before or after they reach the bright line, set **Output delay** in
  Settings: press `Enter` on it and tap `Space` on each of the clicks it plays, and susynth-sonicpi
  works out how late your output plays and moves the line to meet the sound (`←→` fine-tune it
  5 ms at a time). It's kept for each audio output

![The piano roll: the melody and bass on a pitch grid, the drums and hats in lanes of their own](screenshots/pianoroll.png)

It shows what actually plays, so it's a quick way to see what `.choose`, `rrand` or `spread`
are doing. Press `Alt+r` then `1` for Tracks again. A wider terminal shows more history.

### 11. When something goes wrong

* **Syntax error:** nothing runs; a line in red under the code names the line. Fix it and press `^E` again.
* **A change that fails** (a typo, a wrong name) does not stop the music. If it fails before
  it takes over, the old version keeps playing; if it fails later, the version that worked
  comes back, in time. The error is shown and the log says which happened.
* **An error in a loop that was already working:** that loop stops, the others keep playing.
* **A loop with no `sleep`:** that loop stops with `did not sleep`. Every other loop keeps
  playing. Add a `sleep` and press `^E` again.
* **A loop that keeps more and more:** Ruby has 1 GB. When it is full, that loop stops
  with `Ruby's memory is full`, and the others keep playing. What it kept stays until
  susynth-sonicpi is started again.
* **Ruby stuck in one long calculation** (a number with millions of digits, say), where
  the check for a loop with no `sleep` cannot step in: after 2 seconds Ruby is restarted and
  the new one is ready at once, but every loop stops, with `Ruby stopped responding and was
  restarted`. `Alt+Enter` starts the set again.
* `puts "bar #{tick}"` and `cue :drop` are written to the log, with the time. `Alt+l` opens
  it in the right-hand pane (`Alt+↑` / `Alt+↓` scroll). It lasts for the
  session. `use_cue_logging true` also logs each `live_loop`'s own cue.
* An error marker follows the code: inserting or deleting a line above it moves the red
  bar instead of clearing it. `^L` clears the markers; the log keeps the text.

![A typo on line 32 is marked in red, and :melody keeps playing the version that worked](screenshots/error.png)

### 12. Save, record and export

* `^S` saves the set (as a `.rb` file); `^O` loads one. The Sets page lists them.
* `^R` starts and stops recording what you hear to a 24-bit WAV file; the Recordings page lists them.
* `Alt+x` exports a MIDI file. It runs your code silently in a second sandbox, so the music
  keeps playing.
* Without the editor: `susynth-sonicpi render -seconds 60 set.rb` writes a WAV and
  `susynth-sonicpi midi -seconds 60 set.rb` writes a MIDI file.
* Stems: `susynth-sonicpi render -stems -seconds 60 set.rb` also writes one WAV per `live_loop`
  or thread that played (`set.drums.wav`, `set.bass.wav`, …). They line up with the full
  mix and add up to it, the master limiter included, so they drop straight into a DAW.
* A set that uses plug-ins keeps each plug-in's sound in a file beside it
  (see [A plug-in's sound](#a-plug-ins-sound)).

### 13. Perform a set list

On Sets, choose a set and press `a` to add it to the set list. On Perform,
reorder with `[` / `]` and press `Enter` to go live with a set. During a show,
`Alt+n` and `Alt+p` move to the next and previous set.

To blend from one set into the next, as a DJ would, mix it in instead: `i` on Perform, or
`Alt+i` for the next set in the list.

1. The new set starts on the next bar with every part muted, beside the set that is playing.
   That set becomes the **old set**: its tracks say `old set`, and its loops keep their own
   names, cues and `sync`s, so both sets can have a `:drums`.
2. Bring the new parts in one at a time with `Alt+u` and a track number.
3. Lower or filter the old parts as you like, stop them one by one with `Alt+k`, or press
   `Alt+o` to fade the whole old set out over 2 bars. It stops when the fade ends.

The new set's `use_bpm` sets the tempo shown on the bar; the old set keeps playing at its
own tempo until it stops.

## Mix and arrange

### Mix while you play

From the editor, without leaving the code:

* `Alt+u`, then a track number, mutes or unmutes it. The bottom band shows `mute…` while it
  waits, so a stray digit cannot mute anything.
* `Alt+k`, then a number, stops that one track. `Alt+k` then `Enter` stops the loop the
  cursor is in. `^G` still stops everything.
* `Alt+s` then a number solos a track; `Alt+s` then `0` clears solo.
* With the cursor inside a loop, `Alt+-` and `Alt+=` lower or raise its level.
* With the cursor inside a loop, `Alt+,` closes a low-pass filter on it and `Alt+.` opens
  it again (`Alt+<` / `Alt+>` in big steps), like the filter knob on a DJ mixer. It acts on
  notes that are already sounding, and the Tracks pane shows it (`lp 2.1 kHz`).
* A `live_loop` you delete (or rename) keeps playing until you stop it, and its row says
  **not in code** so it is not invisible.

### Choose a track from the Tracks pane

Press `Alt+c` and the Tracks pane takes the keys, as the Mixer's strips do. It starts on the
loop your cursor is in.

![The Tracks pane with :bass chosen: each loop in its own colour, with a level meter, M and S, and its last bar](screenshots/tracks.png)

* `↑` `↓` choose a track (`Home` / `End`: the first and last). A `▸` and a bar mark it, and
  the list scrolls to keep it in view when there are more tracks than fit.
* `←` `→` move its level, `0` puts it back at 100%, `u` mutes, `s` solos (again clears it),
  `,` `.` close and open its filter (`<` `>` in big steps), `k` stops it, and `l` ties a knob
  on your MIDI controller to its level.
* `Enter` puts the editor's cursor on that loop's `live_loop` and gives the keys back.
* `Esc` (or `Alt+c` again) gives the keys back to the editor. `^G`, `^P`, `^R` and the other
  transport keys still work while the pane has them.
* These are the same moves as the Mixer's, so `Alt+w` writes them as code.

Each row shows the loop in the same colour as on the piano roll, a meter of what it sends to
the mix, its level, `M` and `S` (lit when muted or soloed), its filter and what plays it.
Under that is the loop's last bar: the step sounding now is the brightest cell on the row.
When the pane doesn't have the keys, a faint `▸` marks the loop your cursor is in.

### Change what the right-hand pane shows

The pane beside the code shows one tool at a time. Press `Alt+r`, then its number:

| | |
|---|---|
| `1` | Tracks |
| `2` | the piano roll |
| `3` | the Mixer |
| `4` | the log |
| `5` | Sounds |
| `6` | Plug-ins |
| `0` | nothing: the code alone, the whole width |

The **Help** page (`Alt+m`) lists them too, in the Layout pane beside the keys, with a `●`
by the one shown: `Tab` moves to it, then choose one and press `Enter`.

**Code only.** `Alt+r` then `0` takes the pane away, so the editor has the whole width; a
number brings a tool back, and the bottom band says so while the pane is away. The choice is
kept between runs, and is also the **Play page** row in Settings. The Tracks page has the
track keys while the pane is away.

`Alt+r` then `+` shows the next one and `Alt+r` then `-` the one before, round the ends (the
code alone comes after the last tool). Alt can
stay held for the second key, and `Esc` changes nothing. The first four are numbered as
[`Alt+v`](#use-more-than-one-monitor)'s windows are. `Alt+l` still goes straight to the log and back.

#### Four sizes of each tool

Tracks, the piano roll, the Mixer and the log each have four layouts, and the one shown
depends only on the room the tool has. So a tool looks the same in the pane beside the code,
on its own page and in a [window of its own](#use-more-than-one-monitor), and the pane stays
beside the code down to a terminal 48 columns wide.

| | wide enough | too narrow |
|---|---|---|
| **tall enough** | full | narrow |
| **too short** | short | tiny |

| Tool | Narrow | Short | Tiny |
|---|---|---|---|
| **Tracks** (under 30 columns, 9 rows) | the name, a meter of three and `MS`; the steps a cell each | a row a track, its steps on the same row between two lines where there is room; `+N more` when they do not all fit | a row a track: the name, a meter of three, `MS` |
| **Piano roll** (under 36 columns, 9 rows) | only each C is named; the last row is each loop's number in its colour | no last row, and every drum on one row | a row a loop: when it plays, not what |
| **Mixer** (see [the Mixer page](#the-mixer-page)) | the slim upright desk, down to 24 columns | a row a strip, its fader on its side | a line a strip (name, meter, decibels, `M` `S`), the master last |
| **Log** (under 36 columns, 6 rows) | no time, and a long message wraps | a message said again and again is one row, `×N` | the newest message, under `N errors above` when there are any |

In its full layout a loop in Tracks is two rows: its number and name in its colour, a meter, its level, `MS` (red and amber when on) and what plays it; then its sixteen steps, two cells each where there is room. The loop the keys are on has `▸` before it, and the step being played is bright, or `◆` where it is silent. Nothing is shaded.

The piano roll's notes are spans on Peppermint's timeline, which places each to an eighth of a cell; the drums follow the notes with no line between, and the last row names each loop in its colour as Tracks does (`■ 1 drums`).

A line of the log is its time (minutes and seconds where the log is under 60 columns wide), a mark for its kind (`!` an error, `›` a cue, `·` something susynth-sonicpi did, nothing for what your code printed) and its words. It is drawn by Peppermint's journal, which any of its programs can use.

`Alt+c` gives the pane the keys, as it does for Tracks, and `Esc` gives them back to the editor:

* **Mixer**: the [Mixer page](#the-mixer-page)'s keys. In the pane it is the slim desk: the
  faders upright, the strips close together.
* **Sounds**: `↑` `↓` choose, `Enter` plays a preview, `←` `→` fold a group, `i` puts the example
  at the end of your set.
* **Plug-ins**: the plug-ins your set plays. `Enter` opens one's controls, laid out and with
  the keys [as on the Plug-ins page](#a-plug-ins-controls): the Play strip, groups and grids
  (a grid shows the columns that fit and follows the cursor). `Backspace` goes back, and `w`
  opens the plug-in in a window of its own. Every installed plug-in and searching are on
  the [Plug-ins page](#the-plug-ins-page).

The pane keeps its own place: the strip, sound or control it was on stays put when you visit the
pages themselves.

### The Mixer page

Open the Mixer page (`Alt+m`, then pick Mixer). It is a mixing desk: a channel strip for every
loop that is playing, then the master.

![The Mixer: a strip for each loop, showing what plays it and its effects with its fader and meter, then the master and its controls](screenshots/mixer.png)

* **A strip** has the loop's fader, a level meter beside it, mute, solo, its filter, the
  effects it plays through (`with_fx` and plug-in effects, by name), and what is making its
  sound. For a plug-in that is `◆ name` when it is ready, `◌ name` while it loads or
  restarts, and `! name` when it would not load and `:prophet` is standing in.
* **The fader** is drawn like every slider, the plug-ins' controls too: a line up to a knob `●`,
  then dots, upright. **The meter** beside it is two columns of solid blocks, filled to the
  peak: green, amber from -12 dB and red from -3 dB. A strip that went over full scale has
  `!` after its level, in red. The meter shows what the loop sends to the mix, after its
  fader and mute. Both are Peppermint's (`FaderUp`, `MeterUp`).
* **Nothing is shaded and nothing is written under the desk.** The strip the keys are on has
  `▸` before its name and its fader in the accent colour, and the Mixer's band says the rest
  of it: its number, name and level, what plays it, its effects and its filter, then the
  keys that move about the desk.
* **Keys:** `←` `→` choose a strip, `↑` `↓` move its fader, `u` mutes, `s` solos, `,` `.`
  close and open its filter, `0` puts the fader back at 100%, and `l` ties a knob on your
  MIDI controller to the fader ([MIDI learn](#midi-in-and-midi-learn)). These are the same
  moves as `Alt+-`, `Alt+u` and the rest on the Play page, so `Alt+w` writes them as code.
* **The master strip** is last: its fader is Volume, its meter is the output, and it says
  how many decibels the limiter is holding the mix down by. `Tab` moves to the master's
  controls and back.
* **On a smaller screen the desk slims, and stays a desk.** Under 100 columns, or 17 rows of
  page, the faders stay upright and the keys stay the same; the strips draw closer together
  (a name, the fader and meter, the level, `m` `s` that turn to `M` `S` when on), and what
  a strip plays, its effects and its filter are on the band only, for the strip the cursor
  is on. The master's controls are beside the strips
  when there is room for both, and otherwise come in when `Tab` asks for them (under 40
  columns there is no room for them: `Tab` still reaches them, and the band
  names the one the cursor is on and its value). The desk stays upright down to 24 columns
  and 9 rows.
* **Smaller than that, each strip is a row**, and `↑` `↓` choose a strip while `←` `→` move its
  fader. Where the desk is short but wide (50 columns or more) a row has the fader on its
  side, the level, a meter and what plays the strip. Where it is narrow too it is a line:
  the strip's number and name, a meter of three, its level in decibels and `M` `S`, with the
  master on the last line; `↓` past the last strip goes through the master's controls, which
  that line then shows one at a time.

The master's controls are Sonic Pi's master mixer: **Volume** is the fader after the limiter,
**Drive** pushes the mix into the limiter, and there are a high-pass and low-pass for the
whole mix, mono, swapped channels and the limiter switch. The same controls are in code, with
Sonic Pi's names and ranges: `set_volume! 0.5`, `set_drive! 0.7`, `set_mixer_control! hpf: 60,
force_mono: true`, `reset_mixer!`, `set_mixer_invert_stereo!`, `set_mixer_mono_mode!`,
`set_mixer_standard_stereo!`, `set_mixer_stereo_mode!`, `current_volume` and `current_drive`.
Notes and samples play a little under Sonic Pi's level (see [The synths](#the-synths)), which leaves headroom
so the limiter rarely has to work. When it does, it works as Sonic Pi's does: it looks 1.5 ms
ahead and turns the level down smoothly before a loud moment, rather than bending the wave, so
loud mixes don't distort. Everything you hear is 1.5 ms later for it, as in Sonic Pi; rendered
files are lined up so each sound lands on its own sample.

### Write your moves as code

`Alt+w` writes the moves you made by hand at the end of the set, as code that makes them
again from where it is run: a loop's level, filter and mute, the master's volume, drive
and filters, and plug-in controls, whether from the keys, the Mixer, a plug-in's page or a
learnt MIDI knob. A control that was swept (a knob turned, a key held) is written as one
glide to where it went, not as every step:

![Alt+w after a few moves: the drums fader pulled down and up again, :keys muted, and the hall reverb's Decay turned down; a quick sweep is written as one glide](screenshots/moves.png)

`over:` is in beats and works on `track_level`, `track_filter` and `plugin_set` in your own
code too, as does `amp_slide:` (and `hpf_slide:`, `lpf_slide:`) on `set_mixer_control!`. The
loop controls are susynth-sonicpi's own (Sonic Pi has no track mixer): `track_level :drums, 0.7`,
`track_filter :bass, 1200` (Hz, 0 is open) and `track_mute :keys` (`track_mute :keys, false`
to unmute).

### Send buses

A bus is an effect that stays, which any number of loops send a share of their sound to: one
reverb for the whole band instead of one each.

```ruby
bus :space, :reverb, room: 0.9                          # a built-in effect
bus :hall, plugin: "Dragonfly Hall Reverb", decay: 3    # or an effect plug-in

live_loop :drums do
  send :hall, 0.3            # 30% of what follows also goes to :hall
  sample :drum_snare_hard
  sleep 1
end
```

The bus plays only its effect's sound (`mix: 1`), at `amp:`, straight to the master; the
loop's own sound is as it was. `send :hall, 0` stops sending, `send :hall, 0.3 do … end`
sends for the block only, and loops started after a `send` carry it. What is sent is the
note as its loop's fader leaves it (a muted loop sends nothing), before any `with_fx`
around it. Saying `bus :space, room: 0.5` again changes its options; Stop ends the buses
and running the set makes them again. A few effects pass their input on as well as their
own sound (Sonic Pi's `:echo` does); a reverb plug-in usually wants its dry level at 0 on a
bus. Where plug-ins cannot run, a plug-in bus is still there to send to, and what is sent
to it is not heard. `bus` and `send` are susynth-sonicpi's own. (`send` is also Ruby's word for
calling a method by name; that still works, the bus meaning applies only to
`send :name, level` for a bus that exists.)

### Sidechain

`sidechain: :kick` has an effect listen to another loop in place of its own input, so a
compressor turns this sound down when the kick hits:

```ruby
live_loop :kick do
  sample :bd_haus
  sleep 1
end

live_loop :pad do
  with_fx :compressor, sidechain: :kick, threshold: 0.05, slope_above: 0.1, relax_time: 0.2 do
    play :a3, sustain: 4
    sleep 4
  end
end
```

It works on `with_fx :compressor`, on a `:compressor` bus, and on CLAP effect plug-ins that
have a sidechain input (the sound goes to their second input). A plug-in may need telling
to use it: LSP's Sidechain Compressor wants `"Sidechain type" => 1` (external). The effect
hears the loop as its notes and fader make it, whether or not the loop is muted, and
silence when it is not playing. VST3 plug-ins are not given a sidechain yet.

### Delay compensation

An effect that looks ahead or filters without smearing phase gives its sound out late, by an
amount it reports (a look-ahead limiter a few milliseconds, a linear-phase equaliser a good
deal more). susynth-sonicpi holds the rest of the mix back by the same amount, wherever sounds meet,
so a loop through such an effect stays in time with the others. It applies to plug-in
effects (CLAP and VST3 both report it) and to the built-in effects that oversample.
Everything is then that much later, which is not heard when playing code but adds to the
delay of live input. Instrument plug-ins are taken to be on time.

### Arrange a song

`song do … end` plays `section`s one after another, each so many bars long. A section starts
its loops; when the next section starts, loops it does not start again stop, and the last
section's loops stop when it ends (`song repeat: true` goes round again). Each section cues
its name (`sync :verse`) and shows in the log.

```ruby
song do
  section :intro, bars: 4 do
    live_loop(:drums) { sample :bd_haus; sleep 1 }
  end
  section :verse, bars: 8 do
    live_loop(:drums) { sample :bd_haus; sleep 1 }
    live_loop(:bass) { play :e2; sleep 0.5 }
  end
end
```

Running the song again while it plays changes its loops but does not start it over: stop
everything (`^G`) and run it to start from the top.

**Steer it as it plays.** The bottom band shows the section playing (`§ verse`), and where it
goes next when you have asked for somewhere (`§ verse → chorus`). `Alt+j` and `Alt+J` ask
for the next and previous section when this one ends; `Alt+}` and `Alt+{` go at the next
bar line instead; `Alt+g` asks for a section by name; `Alt+h` holds the section playing,
round and round, until pressed again. From code it is `goto_section :chorus` (also
`:next`, `:previous`, `:again`), with `at: :bar` to go at the next bar and `hold: true`
to stay there. `song`, `section` and `goto_section` are susynth-sonicpi's own.

![A song in its verse after Alt+j: the bottom band says § verse → chorus. The keys play the free Rhodes, through the built-in SFZ player](screenshots/song.png)

This set is `examples/song.rb`.

## Use more than one monitor

Any of five parts of susynth-sonicpi can have a window of its own, to put on another monitor: Tracks,
the piano roll, the Mixer, the log and the code. Press `Alt+v`, then its number, and it opens in a new
window of your terminal: `1` Tracks, `2` the piano roll, `3` the Mixer, `4` the log, `0` the code alone
(its keys are the editor's, so you can type in it; `Esc` changes your mind). Drag that window to the other screen. The **Help** page (`Alt+m`)
lists the same four in its Layout pane, under A new window: `Tab` to the pane, choose one and
press `Enter`. Each window is a place of its own: a Mixer window has its own cursor and layout, and a Tracks window its own scroll, so a small window never changes what the main window shows. A window has no footer and no menu: under its title the tool has every row and
column, and the window can be as small as 20 columns by 6 rows, where the tool's
[tiny layout](#four-sizes-of-each-tool) is what shows.

![The editor on one screen and the piano roll in a window of its own on the other](screenshots/monitors.png)

* **One susynth-sonicpi.** A window shows the susynth-sonicpi you're playing, as it plays: the same tracks,
  meters and notes as the main window, drawn at the window's own size.
* **It takes that page's keys.** Click into a window and its keys act on the music: in Tracks
  `↑` `↓` choose a track, `u` mutes, `s` solos, `←` `→` set its level, `,` `.` its filter, `k`
  stops it and `Enter` puts the main editor on its code. In the Mixer, the Mixer page's keys; in
  the log, `↑` `↓` `PgUp` `PgDn` scroll. `^P`, `^G` and `^R` play, stop and record from any
  window. Typing code, saving and quitting stay in the main window.
* **One window has the keyboard at a time.** That is how every desktop works. A MIDI controller
  doesn't care which window has it, so with [MIDI learn](#midi-in-and-midi-learn) you can mix on
  knobs while you type code.
* **`q` closes a window.** If susynth-sonicpi stops, its windows wait, and join it again when it starts.

![The Mixer in a window of its own](screenshots/viewer-mixer.png)

Inside tmux, or in kitty or WezTerm with their remote control on, the Layout pane also
asks whether to open it **beside this one**: in a new pane of the same terminal, next to the
editor. Over ssh, where there is no window to open, `Alt+v` does that without asking. If you have
named a Viewer terminal in Settings, that is used and nothing is asked.

![The editor and Tracks on the left, the Mixer in a tmux pane beside them](screenshots/beside.png)

### Which terminal opens

`Alt+v` opens the window in the terminal susynth-sonicpi is running in, if it knows how: kitty,
WezTerm, Ghostty, Alacritty, foot, Konsole and GNOME Terminal on Linux; Terminal and iTerm on
a Mac. In any other terminal it uses the first of those that is installed, then xterm.

To choose your own, set **Viewer terminal** in Settings to the command that opens a window,
with `{cmd}` where the program goes: `xfce4-terminal -x {cmd}`, say. `{cmdline}` puts it in as
one line for a shell, for a terminal that wants that. Leave it empty to let susynth-sonicpi find one.

Where no terminal can be opened (over ssh, say), susynth-sonicpi tells you the command to run in
another terminal yourself, and copies it if it can:

```
susynth-sonicpi view tracks       # or roll, mixer, log
susynth-sonicpi view mixer -to 4120   # the susynth-sonicpi with that process number, when several run
```

A window joins susynth-sonicpi through a socket in your runtime folder that only you can open. It
works on Linux and macOS. On Windows the live editor doesn't run yet, so neither do these.

## Plug-ins and instruments

### Play instrument plug-ins

CLAP and VST3 instruments on this computer play from code (CLAP on Linux and
macOS, VST3 on Linux):

```ruby
use_plugin "Surge XT"            # notes now go to it; use_plugin nil to go back
plugin_set "Cutoff", 0.4         # a control, by the name the plug-in gives it
live_loop :keys do
  play :e3, sustain: 1, vel: 0.9 # vel: how hard the key is struck, amp: how loud in the mix
  play :g3, cutoff: 0.7          # any other option is a control, set as the note starts
  sleep 2
end
with_plugin "Dexed" do
  play :c2
end
use_plugin "Six Sines", preset: "Bass 1"        # one of the plug-in's presets, by name
use_plugin sfz: "piano"                         # an SFZ instrument, played by sfizz
use_plugin "Dexed#2"                            # a second copy of Dexed, with its own sound
```

![A set played through plug-ins: ◆ beside :keys, :pad and :piano names the plug-in each plays (Dexed, Surge XT, sfizz), and the snare goes to a Dragonfly hall reverb](screenshots/play-plugins.png)

A note is held for its `attack + decay + sustain + release` (1 beat when none is given) and
then let go; the fade after that is the plug-in's own. `synth :saw` still plays a built-in
synth. `susynth-sonicpi plugins` lists the plug-ins found (CLAP in `~/.clap`, `/usr/lib/clap` and the
folders in `CLAP_PATH`; VST3 in `~/.vst3`, `/usr/lib/vst3` and `VST3_PATH`; and any folder
you add under **Plug-ins** in Settings; a folder that is a link to another is followed), and
`susynth-sonicpi plugins "Dexed"` lists a plug-in's controls with their ranges, then its presets.
Values are in each control's own range (a VST3 control always runs from 0 to 1), and part
of a name is enough when it fits one plug-in (`use_plugin "surge"`). When a plug-in is
installed as both, the CLAP one is used; `use_plugin "vst3:Surge XT"` asks for the other. A
control set before a plug-in has finished loading (`plugin_set` at the top of a set) is made
as soon as it is ready. With `SUSYNTH_SONICPI_PLUGIN_PATH_ONLY=1`, only the folders in `CLAP_PATH`
and `VST3_PATH` are searched.

A name with `#` and a tag (`"Dexed#2"`, `"Surge XT#lead"`) is a separate copy of the
plug-in, so one plug-in can play two sounds in a set.

### The Plug-ins page

The **Plug-ins** page (after Mixer) has it all in one place. First, the plug-ins the set is
playing: the loops that play each one, its preset, and how it is doing, in plain words
(`ready`, `loading…`, `couldn't load: :prophet plays instead`; `crashed once` or `gaps 3
times`, when it was too slow to be heard, only when that has happened). Then every
instrument and effect installed, with its maker; the line at the bottom says where it is.

* **Add one to your music**: `Enter` on an installed plug-in asks which `live_loop` should
  play it, or gives it a loop of its own. An instrument goes in as `use_plugin "Dexed"` at
  the top of the loop (in place of one already there); an effect wraps what the loop plays in
  `with_plugin_fx "…" do … end`. The Play page then has the cursor on that loop: `^E` runs
  it, and `^Z` takes it back.
* `→` opens its controls, `p` plays a note, `i` puts an example at the end of your set, `r`
  looks for plug-ins again, `x` starts one afresh and `l` loads its preset again.
* **`w` opens a plug-in the set plays in a window of its own**, for another monitor: its
  controls and presets, the loops that play it with their meters, and the same keys as
  here; `Enter` types a value in the window itself. `q` closes it. The [Layout
  pane on Help](#use-more-than-one-monitor) lists them too. From a terminal: `susynth-sonicpi view
  plugin:Dexed`.

![Dexed in a window of its own: the loop that plays it with its meter, then its controls, and a value being typed for Cutoff](screenshots/plugin-window.png)

![The Plug-ins page: the plug-ins the set plays, the loops that play them and how each is doing, then everything installed with its type and maker](screenshots/plugins.png)

### A plug-in's controls

`Enter` on a plug-in the set plays opens its controls. A plug-in can have three controls or
three thousand, so susynth-sonicpi lays them out from what the plug-in says of itself, the same way for
every plug-in:

* **The Play strip**, at the top: up to eight controls that matter most. They are the plug-in's
  own pages of controls where it has them (Surge XT does: `Tab` shows the next page); otherwise
  your favourites, then the ones susynth-sonicpi picks for that kind of plug-in: threshold, ratio,
  attack and release for a compressor; cutoff, resonance and the envelope for a synth.
* **Groups**, under it, that fold: `Enter` (or `←` `→`) on a heading opens and closes it, `Tab`
  goes to the next heading, `z` folds them all and `Z` opens them. The groups are the plug-in's
  own where it has them (the header says `groups from the plug-in`), and otherwise come from
  the controls' names: everything called `Sidechain …` together.
* **Grids**, for parts that repeat: an FM synth's operators, an equaliser's bands, a synth's
  oscillators are one column each, with a row for each control they share. `↑` `↓` move down a
  column, `[` `]` across, and `←` `→` change the cell.

![Dexed's controls: the Play strip, then its groups, with the six operators open as a grid, a column each](screenshots/plugin-controls.png)

Each control is shown as what it is, with its value in the plug-in's own words (`2.1 kHz`,
`-12 dB`, `Bell`):

| | | |
|---|---|---|
| a slider | `━━━━━●·····  2.1 kHz` | `←` `→` move it a small step, `Shift+←` `→` a big one |
| on or off | `[x]` | `←` `→` or `Enter` flips it |
| one of a few | `Peak [RMS] LPF SMA` | `←` `→` the next |
| one of many | `‹ Bell ›` | `←` `→` the next; `Enter` lists them all |

There, too:

* `Enter` on a slider asks for a value, in the plug-in's own units: `440` where it shows Hz,
  `-6` where it shows dB; or a part of its range (`50%`).
* `f` makes a control a **favourite**: it leads the Play strip, with a `★`, and is kept with the
  set. `h` puts a control in the Play strip, or takes it out, for every set.
* `t` says what kind of plug-in it is, when susynth-sonicpi has it wrong (the header shows what it took
  it for: `Dexed · FM synth`). The kind only chooses the Play strip.
* `i` puts `plugin_set` for it in your set, and `l` ties a MIDI knob to it.
* `/` searches the controls by name; `s` swaps to the plug-in's presets, where `p` loads one
  and plays a note and `i` puts `use_plugin …, preset:` in your set.
* `Esc` or `Backspace` goes back to the lists.

A plug-in with few controls is simply a list of them. Controls that only change the plug-in's
own picture (level meters, graphs) are kept apart, under **Screen only**. These choices are
susynth-sonicpi's reading of the plug-in, and nothing in the plug-in is changed by them.

| | |
|---|---|
| ![An 8-band equaliser: its bands as a grid, a column a band, with band 2 set to Bell and band 3's gain turned up](screenshots/plugin-eq.png) **An equaliser:** the bands are a grid. | ![A compressor: threshold, ratio, attack, release, make-up gain and knee in the Play strip, the rest in groups](screenshots/plugin-compressor.png) **A compressor:** the Play strip has what you reach for. |
| ![Odin 2: a Play strip of its filter and envelope, and groups made from its controls' names](screenshots/plugin-synth.png) **A synth with no groups of its own:** they come from its controls' names. | ![Presets saved for Dragonfly Hall Reverb with "hall" in their name, and the plug-in each is for](screenshots/plugin-presets.png) **A plug-in's presets:** `/` searches them; `p` loads one and plays it. |

### A plug-in's sound

A plug-in's sound comes four ways:

* **`preset:` by name.** `susynth-sonicpi plugins "Six Sines"` lists a plug-in's presets after its
  controls, and so does `s` on its page. Part of a name is enough when it fits one. A CLAP
  plug-in lists presets when it has CLAP's preset-load (Surge XT and Six Sines do; Dexed
  and Odin 2 do not); a VST3 plug-in lists the `.vstpreset` files in the usual folders
  (`~/.vst3/presets/<vendor>/<plug-in>/`, `/usr/share/vst3/presets/…`, `VST3_PRESET_PATH`).
  On Linux a CLAP plug-in goes on playing while a preset loads, and while its presets are
  listed (both on a thread of its own, as in a DAW); a VST3 plug-in, and any plug-in elsewhere, is silent until it is loaded.
* **`preset:` with a file**: a `.vstpreset` for a VST3 plug-in, or a file the CLAP plug-in
  reads itself (an `.fxp` for Surge XT).
* **`sfz:`**: `use_plugin sfz: "piano.sfz"` has the sfizz plug-in (VST3) play an SFZ
  instrument. Each file gets its own copy of sfizz, so several play at once. An instrument
  installed with `susynth-sonicpi instruments` works by its name: `use_plugin sfz: "piano"`.
* **Saved with the set.** On a plug-in's page, `←` `→` move the control under the
  cursor now, and `p` on a preset loads it. When the set is saved, every plug-in's own
  state is written beside it (`song.rb` gets `song.plugins.json`), and given back when the
  set is opened or rendered. This is how a plug-in with no presets keeps a sound. A
  `preset:` in the code that differs from the one saved still wins, and `plugin_set` in
  the code is applied on top.

### Effect plug-ins

Effect plug-ins take a block's sound, as `with_fx` does with a built-in effect:

```ruby
with_plugin_fx "Dragonfly Hall Reverb", mix: 0.4 do
  sample :drum_snare_hard
  sleep 1
end

with_plugin_fx "Dragonfly Plate Reverb", decay: 3, "Dry Level" => 0 do
  use_plugin "Dexed"         # an instrument plug-in, through an effect plug-in
  play :c3
end
```

`mix:`, `amp:`, `pre_amp:` and `pre_mix:` are the unit's own, as on `with_fx`;
`kill_delay:` is how many seconds its tail rings after the block (4); `preset:` loads a
preset; any other option sets the plug-in's control of that name, and `plugin_set` changes
one later. A plug-in is one effect however many blocks use it: a `live_loop` that opens it
on every pass keeps feeding the same reverb, tail and all. Effects nest inside each other
and inside `with_fx`. While an effect is loading, or if it is missing or late, the sound
goes by unchanged. Effects are on the Plug-ins page with the instruments, marked `effect`.
When stems are rendered an effect runs again for each stem, on that stem's sound alone; an
effect with chance in it (a reverb that modulates) then makes stems that add up to the mix
nearly, not exactly. Effect plug-ins can also be [send buses](#send-buses) and
[sidechained](#sidechain).

### SFZ instruments without a plug-in

`use_synth :sfz, file:` plays an SFZ instrument (the open format most free sampled
instruments come in) with a player built into susynth-sonicpi:

```ruby
use_synth :sfz, file: "piano"                  # one installed with susynth-sonicpi instruments
use_synth :sfz, file: "~/sounds/strings.sfz"   # or any SFZ file
play :c4, sustain: 2, vel: 0.9                 # vel: picks the velocity layer, amp: the level
```

`susynth-sonicpi instruments` lists free instruments that were tried with it, each with its licence,
and `susynth-sonicpi instruments install piano` fetches one (`all` fetches every one). They are
fetched from their public repositories at a fixed commit, over HTTPS or with git, and kept
in the data folder.

![susynth-sonicpi instruments: five free instruments with their sizes and licences; the piano and Rhodes are installed](screenshots/instruments.png)

The player reads what most instruments are written in: which sample plays for which keys
and velocities, tuning, level and pan, round robins and random alternatives, loops,
`#include` and `#define`, and the envelope's attack and release. It does not do filters,
LFOs, pitch envelopes, release samples, pedal samples or key switches (the first
articulation plays): loading an instrument says how many of its samples are mapped and how
many left out. sfizz does all of it. Each sample file is read the first time its note
plays; live, that note's first playing may be missed while the file is read (a render
waits). Notes on `:sfz` go through `with_fx`, buses and the mixer like any other, show on
the piano roll at their pitch, and export to MIDI as their notes.

### How plug-ins run

Each plug-in runs in a helper program of its own (`susynth-sonicpi-plughost`), so one that crashes
cannot stop susynth-sonicpi: it is started again with its settings and joins back in. Notes land on
their exact sample, live and in `susynth-sonicpi render`, and a plug-in's sound belongs to the loop
that plays it: that loop's level, filter, mute, `with_fx` and stem. A render tells the
plug-in it is not live, so a sampler loads every sample before it plays, and `-stems`
reuses what each plug-in played in the full mix, so the stems add up to it. (Some
plug-ins never play the same thing twice, Surge XT's drifting oscillators for one: two
renders of the same set then differ, as they would in any host.) While a plug-in loads its
notes are skipped; one that is not installed is played by `:prophet`, with a note saying so.
These words are susynth-sonicpi's own: Sonic Pi does not host plug-ins.

The set in the screenshots above is `examples/plugins.rb`.

## Play with others

![Settings: Link on with one other program, two MIDI knobs learnt, and the plug-ins found](screenshots/settings.png)

### Link

Turn on **Link** in Settings and susynth-sonicpi keeps time with Ableton Live, Bitwig,
Sonic Pi, phone apps and anything else on your network that speaks Link: one tempo for
everyone, and bar lines that fall together.

```ruby
use_bpm :link          # keep to the session's tempo and beat, as in Sonic Pi
live_loop :drums do
  sample :bd_haus
  sleep 1
end
# set_link_bpm! 128    # change the tempo for everyone
# link                 # wait for the session's next bar line (link 8: every 8 beats)
```

The first run waits for the session's next bar line, so you come in with the others.
When anyone changes the tempo, loops that said `use_bpm :link` follow from their next
note; a loop with a tempo of its own (`use_bpm 120`) keeps it, as in Sonic Pi. With Link on,
**Tempo** in Settings changes the tempo for the whole session, and **Link start/stop**
starts and stops your set with the other programs that share their transport. The
transport shows `Link` and how many others are there, and counts down while your first run
waits for the bar. **Link bar length** is the bar you share (4 beats unless the others use
another), and **Link offset** moves you a few milliseconds earlier or later if you are
heard out of step with them (wireless speakers add delay susynth-sonicpi cannot measure).
`susynth-sonicpi link` prints the peers, tempo and beat it sees, to check two machines can find
each other. With Link off, `use_bpm :link` keeps to susynth-sonicpi's own tempo.

susynth-sonicpi's Link is its own implementation of the protocol, written in Go; it is not
Ableton's library. It is tested against Ableton's (their LinkHut example): they find
each other across networks, agree on the beat, and pass tempo changes both ways.

### MIDI in and MIDI learn

* **MIDI input** (Settings, Linux): a keyboard or controller's messages become cues as in Sonic
  Pi: `note_on`, `note_off`, `control_change`, `program_change`, `pitch_bend`,
  `channel_pressure` and `poly_pressure`, named `/midi:midic1d0:1/note_on` (device, channel).
  A key played to a loop: `n, vel = sync "/midi*/note_on"` then `play n, amp: vel / 127.0`.
  A knob mapped to anything: `cc, val = get("/midi*/control_change") || [0, 64]` inside a loop,
  then use `val`. A note on at velocity 0 arrives as `note_off`.
* Set it to **all devices** and every keyboard and controller plays in at once, through the
  ALSA sequencer: ones plugged in later join by themselves, and so do other MIDI programs.
  Their cues carry the device's name (`/midi:arturia_keystep_32_midi_1:1/note_on`). Without
  the sequencer, every raw MIDI device found is read instead. One device can still be
  chosen by its path.
* **MIDI learn**: point at a strip on the Mixer (or the master), or at a control on a
  plug-in's page, press `l` and move a knob or fader on your controller. From then on that
  knob moves it. `L` forgets one, and **MIDI learn** in Settings forgets them all. What was
  learnt is kept in the settings; a plug-in control shows its knob (`cc21`) beside its value.
* **MIDI out:** `midi_note_on`, `midi`, `midi_cc`, `midi_pitch_bend`, `midi_program_change`
  and the rest of the `midi_*` calls go to the MIDI device chosen in Settings, on time and on
  any channel (`channel: [1, 2]` or `"*"`); with no device they stay silent. **MIDI clock**
  sends clock, start and stop to it.

### Live audio input

`:sound_in` and `:sound_in_stereo` play live audio input, and `live_audio :name` plays it until
`live_audio :name, :stop`, once **Audio input** is on in Settings. It records from the system's
default input: PulseAudio or PipeWire on Linux, Core Audio on macOS, the wave-in device on
Windows. The macOS and Windows inputs were written from the systems' documentation and have
not been run on those systems yet. Live input through effects works:
`with_fx :reverb do live_audio :mic end`.

How late the input is heard depends on the **Audio** output, and Settings shows the figure
beside Audio input. With the usual outputs it is about 150 ms: fine for sampling, looping and
effects, too late to play along to. The **lowlatency** output (Linux, PulseAudio or PipeWire)
keeps a smaller buffer with the sound server, and has the engine render only a little ahead
of it: sound is heard about 120 ms after it is made, half the usual outputs' 240 (measured
through a virtual sound card; a real one adds its own delay). Settings › **Low-latency
buffer** sets that buffer, 40 ms unless changed. Smaller is heard sooner (10 ms: about 40 ms
after) but asks more of the machine: on the machines it was tried on, 10 ms dropped out about
once a second, 20 ms every few seconds and 40 ms once in five minutes. The input side holds
as little sound in hand as it can, and a little more each time it runs short.

When the sound drops out, the bottom band counts it and says why, from what the engine saw
at that moment: **output buffer** (the sound server ran dry while sound was ready: a larger
Low-latency buffer), **no real-time priority** (other programs ran first: see below),
**held up by the system** (it ran late even at real-time priority), or **too much to play**
(rendering took as long as the sound lasts: lighten the set). The first time a cause is seen,
the message row says what to do about it.

`record_input :take, 4` records the next 4 beats of live input into a buffer, and
`sample :take` plays it. The recording starts as late as the input arrives, so what was
played on a beat sits on that beat in the take. `monitor: true` lets the input be heard as
it records.

```ruby
live_loop :looper do
  record_input :take, 4      # play for four beats
  sleep 4
  4.times do
    sample :take             # and hear them come round
    sleep 4
  end
end
```

### OSC

* `osc "/path", args…`, `use_osc host, port`, `with_osc` and `osc_send` send OSC on time, as
  Sonic Pi does (to `localhost:4560` unless you say otherwise). The Ruby sandbox still has no
  network: it hands the message to susynth-sonicpi, which sends it when the music reaches it.
* With **OSC in** on (Settings), OSC sent to this computer on port 4560 becomes cues, named as
  in Sonic Pi: `sync "/osc*/trigger/kick"` waits for one and gives its arguments, and
  `get "/osc*/trigger/kick"` reads the last. `sync` takes `*` and `?` patterns.
* **OSC → SuperDirt** in Settings sends every note to SuperCollider's SuperDirt as well.

## Playing Sonic Pi code

susynth-sonicpi aims to play a Sonic Pi song you copy off the internet as it is. It runs real Ruby
with Sonic Pi's language rebuilt on top, so most code runs unchanged. When a song uses
something susynth-sonicpi hasn't got, that part is left out with a note and the rest plays on.

### How much plays

Measured on 1,193 real Sonic Pi files, each rendered for 16 seconds: the 34 examples that
ship with Sonic Pi, and 1,159 songs found in public GitHub repositories (files that are not
valid Ruby are left out).

| | Plays with nothing left out | Plays, something left out | Stops with an error |
|---|---|---|---|
| Sonic Pi's examples (34) | 100% | 0% | 0% |
| Songs from GitHub (1,159) | 66% | 13% | 22% |

Most of what's left out is something that needs a device or the author's own files: OSC
from other programs, Ableton Link, sound files on their computer. (These figures were measured
before susynth-sonicpi could send and receive OSC, or follow a Link session.) Most of the errors would happen in Sonic Pi
too: code that loads Ruby gems, reads values from a controller, or has a typo or a missing
helper. This is measured against susynth-sonicpi, not against Sonic Pi itself.

### The language

Beyond `live_loop`, `play`, `sample` and friends, the parts of Sonic Pi that songs lean on
are there:

* `(ring 1, 2, 3)` and `(chord :e3, :minor)` written Lisp-style, as Sonic Pi allows.
* `control` changes a sound while it plays, gliding over `note_slide:`, `amp_slide:`,
  `pan_slide:`, `cutoff_slide:` and `rate_slide:`:
  ```ruby
  s = play 60, release: 4, note_slide: 1
  sleep 1
  control s, note: 65     # glides up to 65 over a beat
  ```
* `time_warp`, `with_swing`, negative `sleep`, `density` with an index, `stop :name`,
  `defonce`, `comment`/`uncomment`, `use_bpm_mul`, `use_sample_bpm`, `rand(2..5)`.
* Note arithmetic: `:c4 + 12`, `chord(:e3, :minor) + 12`, `"x-x-".ring`.
* MIDI, OSC and Link calls work (see [Play with others](#play-with-others)). Recording and
  track functions run as harmless no-ops with a note.
* Ruby's own `Set`, and `require 'json'`, `'csv'`, `'stringio'`, `'securerandom'`,
  `'ostruct'`, `'forwardable'`, `'singleton'` and a few more, work with no files on disk. A
  gem that isn't part of Ruby is still a `LoadError`, as it would be on a machine without it.
* A synth susynth-sonicpi hasn't got plays `:beep`, and a sample it hasn't got is skipped, each with
  a one-time note, instead of stopping the loop.

### Real samples

All 206 of Sonic Pi's samples are built in: `:loop_amen`, `:ambi_choir`, `:bd_haus`,
`:guit_em9`, the tabla, the bass hits, all of them. The Sonic Pi project released them under
CC0; their credits are in `internal/synth/sonicpi_samples/README.md`. They're read the first
time they play.

`sample` takes Sonic Pi's options:

```ruby
sample :loop_amen, beat_stretch: 4          # fit the loop to 4 beats (its pitch moves with it)
sample :loop_amen, pitch_stretch: 4         # fit it to 4 beats and keep its pitch (a time-stretch)
sample :loop_amen, pitch_stretch: 4, stretch_mode: :beats   # the same, keeping the drum hits sharp
sample :loop_amen, slice: 3, num_slices: 8  # play an eighth of it
sample :loop_amen, rate: -1                 # backwards
sample :loop_amen, start: 0.25, finish: 0.5, release: 0.1
sample :ambi_choir, rpitch: 7, lpf: 90
sleep sample_duration(:loop_amen)           # the real length, at the current bpm
```

`stretch_mode:` chooses how `pitch_stretch:` keeps the pitch. Left off (or `:grain`), the
sample plays faster or slower and grains shift the pitch back, as in Sonic Pi: quick, but it
smears drums and warbles on held notes. `:beats` cuts the sample at its hits, keeps each hit's
attack exactly as recorded and stretches only the ring after it: for drums and loops.
`:tones` lays overlapping windows of the sound closer or further apart, each where it best
continues the last: for melodies, chords, voices and whole mixes. Both work out a stretched
copy the first time (a fraction of a second for a loop) and keep it; samples up to 90
seconds can be stretched this way, and `start:`, `finish:` and `slice:` then cut the
stretched copy. It is susynth-sonicpi's own option.

Sample filters work too: `sample "bd_", 2` plays the third built-in whose name contains
`bd_`. `pitch:` shifts a sample's pitch without changing its speed. Not there yet: `onset:`.

For more sounds, `susynth-sonicpi samples install tr808` downloads a free sample library (see
[Free sample libraries](#free-sample-libraries)).

### Moving effects

Sonic Pi's effects that move in time with the beat are there, each with Sonic Pi's options
(`phase:`, `wave:`, `pulse_width:`, `phase_offset:`, `invert_wave:`, `smooth:`,
`probability:`, `mix:`, …):

| Effect | What it does |
|---|---|
| `:slicer` | chops the sound on and off |
| `:panslicer` | throws it from side to side |
| `:tremolo` | swells the volume up and down |
| `:wobble` | sweeps a resonant filter (the dubstep wobble) |
| `:ixi_techno` | a slow, smooth filter sweep |
| `:flanger` | the jet-plane swoosh |

```ruby
use_bpm 120
with_fx :slicer, phase: 0.25 do
  with_fx :wobble, phase: 2 do
    synth :saw, note: :e1, sustain: 8
  end
end
```

Every note inside one `with_fx` moves in step, however late it starts, as if the effect
were one unit. `control` on an effect (`with_fx :wobble do |w| … control w, phase: 1`)
changes it for the sounds that start after.

Also new: `:bpf`, `:rbpf`, `:nbpf`, `:nrbpf`, `:band_eq`, `:ring_mod`, `:octaver`, `:vowel`,
`:mono`, and `:pitch_shift` and `:whammy` (a real pitch shifter on samples, so the speed stays). `:record`,
`:sound_out` and `:scope_out` pass the sound on as it is.

### The synths

All 66 of Sonic Pi's synth names work. Forty-seven are ported straight from Sonic Pi's compiled
designs, unit generator by unit generator, and were measured against the real synth rendered
with SuperCollider (pitch, envelope and tone agree to about 1 dB): `:tb303`, `:supersaw`, `:hoover`, `:tech_saws`, `:growl`, `:zawa`,
`:bass_foundation`, `:bass_highend`, `:winwood_lead`, `:subpulse`, `:chiplead`, `:chipbass`, and the
noise synths `:noise`, `:pnoise` (pink), `:bnoise` (brown), `:gnoise` (gray), `:cnoise` (clip) and
`:chipnoise`, `:kalimba`, `:gabberkick`, `:rhodey`, `:rodeo` and `:organ_tonewheel` (drawbars and
rotary speaker), `:prophet`, `:hollow`, `:dark_ambience` (with GVerb), `:blade`, `:dsaw`, `:pretty_bell`, `:dull_bell` and the sixteen `:sc808_` drums (kick, snare, clap, claves, hats, cowbell,
cymbal, maracas, rim, toms, congas; they tune to `note:` as Sonic Pi's do). `:rodeo` has its chorus and compressor (on by default, as in Sonic Pi). `:piano` plays the
real piano's partials (stretch, level and decay for each note and velocity, measured from the
real synth) and its hammer noise (measured band by band).
They read their options by Sonic Pi's names (`cutoff:`, `res:`, `drive:`, `wave:`, `phase:`...)
and `control` moves their cutoff. `:tech_saws` picks random detunes for each note, as Sonic Pi
does, so two notes differ slightly. Every synth's volume envelope is straight lines unless
`env_curve:` says otherwise, as in Sonic Pi.

The rest (`:beep`, `:saw`, `:pulse`, `:fm`, `:pluck` and their relatives) are modelled on Sonic Pi's
designs and checked for pitch. The saws, squares, pulses and triangles (`:saw`, `:square`, `:pulse`,
`:tri`, the detuned and super saws, `:prophet` and the rest built on them) are read from band-limited
tables a quarter-octave apart, so high notes stay clean; `:fm` is made at twice the rate for a note
whose sidebands would pass half the sample rate; and the drive in `:gabberkick`, `:bass_highend` and `:chiplead` runs oversampled. `:prophet` is within about 8% of the real level;
the noise in `:hollow` and `:dark_ambience` is random, so two runs differ by a few dB.
`:sound_in` and `:sound_in_stereo` play live input (see [Live audio input](#live-audio-input)),
and `:sfz` plays an SFZ instrument (see [SFZ instruments](#sfz-instruments-without-a-plug-in)).

`:pluck` is tuned to a fraction of a sample, so it is in tune to within half a cent up to C7 (its
string a whole number of samples long, C7 was over a semitone sharp). `:chipbass` plays from
band-limited tables, so it is in tune at any pitch and its steps do not fold back into tones
that are not in the music (stepped once a sample at most, it could not go above 1500 Hz and
played A6 up at the wrong pitch). No synth leans to one side: twelve did (a pulse that is not
half and half, a noise burst that does not average to nothing, `:hoover`'s saws that run 0 to
1), by up to 3% of their level, which took headroom and pushed the limiter; each synth's own
sound is now centred before its envelope, so nothing trails after a note. A sound that drives
the limiter hard can still lean a little while it is being limited (`:hoover` at `amp: 6`,
about 1%).

`amp:` is not capped: twice the amp is twice the level, on into the limiter, as in Sonic Pi
(it was capped at 4). Only a number past 100 is held there, so a mistyped `amp: 1e9` does not
become a burst of noise.

Levels: samples and drums play 4 dB under Sonic Pi's level. Every synth at `amp: 1` plays at
the same loudness (see [The house standard](#the-house-standard)), so swapping one synth for
another does not jump the mix; Sonic Pi's closed hi-hat bursts far past full scale, and here it
peaks at full scale.

### The house standard

Every synth and effect is held to one standard, checked by the tests on each change:

- **In tune**: every synth with one steady pitch within 1 cent from C2 to C7. The ones that are not
  one steady pitch by design are named in the test with why (the detuned saws, vibrato, a rotary
  speaker, a pitch sweep, a bell's partials, a piano's stretch tuning).
- **Even**: every synth played with plain `play` at `amp: 1`, its own defaults and all, comes out
  of the master at `:beep`'s loudness, -22 LUFS (the loudest moment of a note, averaged over C3,
  C4 and C5), within 0.5 LU; any one note is within about 3 LU. The sc808 drum kit moves as one,
  so its balance stays.
- **No lean**: no synth sits to one side of zero (under -60 dB of its level; -50 for noise).
- **Clean**: what folds back above half the sample rate stays well under the note: 80 dB for the
  saws, squares and triangles (C2 to C7), 65 for `:chiplead` and `:rhodey` and 85 for `:fm` up to
  `depth: 10` (C3 to C7); the saturating effects have bounds of their own by setting (55 dB for
  `distortion` at `distort: 0.95` and `tanh` at `krunch: 5`, down to 34 for `krush` at `gain: 20`).
- **Honest effects**: an effect does what its options say.
- **Headroom**: mixes stay clear of the limiter at the levels above.

This is our own standard, not a copy of Sonic Pi: where Sonic Pi's design misses it, susynth-sonicpi
departs on purpose. What changed, before and after:

| | Before | After |
|---|---|---|
| Synth loudness at `amp: 1` | 43 LU apart: `:hoover` 13 over `:beep`, `:kalimba` 25 under, `:ambience` 30 under; 40 of 53 synths more than 1 LU out | all within 1 LU of `:beep` |
| `whammy` `transpose: 12` | an octave and a fifth (three times the pitch) | the octave: a C4 comes out centred on C5, within 1 cent |
| `ring_mod` | the dry tone 6 dB over its sidebands | true ring modulation: dry tone gone (-119 dB) |
| `pitch_shift` level | noise about 5 dB quiet; single tones -6 to -84 dB | noise and a saw within 1 dB; any single tone within 1.6 dB |
| `:chiplead` aliasing | 34 to 44 dB under the note | 73 to 81 dB under |
| `:rhodey` aliasing | 38 dB under above G5 | 65 dB or more under |
| `:pluck` tuning | C7 over a semitone sharp | within half a cent |
| `:chipbass` | wrong pitch above A6, stepped edges folded back | in tune at any pitch, band-limited |
| `amp:` | capped at 4 | not capped (held at 100) |
| `:saw`, `:square`, `:tri` aliasing | 45 to 60 dB under the note | 85 to 110 dB under |
| `:fm` aliasing at `depth: 10` | 38 dB under at C7, worse above | 100 dB or more under to C7 |
| `distortion`, `tanh`, `krush` aliasing (strong settings) | 7 to 31 dB under | 37 to 59 dB under |
| `pitch_shift` in a render | the grain shifter (its grains beat on a steady tone: 7 to 57 dB clean) | `quality: 1`: within a cent, its level, 81 to 99 dB clean |

The biggest changes are to synths that were far quieter than the rest (`:ambience` +30 dB,
`:kalimba` +25, `:hollow` +16, `:blade` +13, `:organ_tonewheel` +10) and to `:hoover`, which was
far louder (-13 dB). A set written around the old balance will sound different; turn a synth's
`amp:` back down to keep it.

`pitch_shift` now crossfades two grains and measures, as it plays, how alike they are, so two
grains of the same tone neither swell nor cancel where they overlap. `whammy` keeps its
character: each channel is one grain stream, so a steady tone picks up a flutter at the grain
rate (sidebands 13 Hz either side of the octave with the default `grainsize:`), centred on the
interval asked for in each channel. The two channels run half a grain apart; summed to mono they
partly cancel, and the centre can lean by up to a third of a semitone (put `whammy` after a
`mono` rather than before one).

### Effects

Every `with_fx` runs the way Sonic Pi's does: the block's notes and samples play into an effect
unit of their own with its own stereo bus, effects nest, the tail rings on after the block until
the effect's `kill_delay`, and `control fx, mix: 0.2` and `kill fx` work on the unit you get from
`with_fx ... do |fx|`. Stopping a track or live loop stops every unit under it. `:record` with
`buffer(:name, 8)` records into a buffer that `sample` can play back. The Mixer page shows
each loop's effects and the master level.

distortion, krush and tanh run at 4x the sample rate with their shapes anti-aliased (ADAA: each
sample is the shape's mean over the line from the last input, from its antiderivative), so their
harmonics don't fold back as harsh, unrelated tones. A strong setting folded back 7 to 31 dB under
a tone with the oversampling alone; it is now 37 to 59 dB under. `bitcrusher` does the same for
its quantiser when `sample_rate:` is the full rate; a lower rate folds back by design, and stays
sample for sample scsynth's.

`pitch_shift` has two shifters. The grain shifter (Sonic Pi's design) adds no delay worth
speaking of, so it is the one live. `quality: 1` uses a phase vocoder: each peak of the spectrum,
with the frequencies around it, moves to its new pitch keeping its shape and phases, and comes
out within a cent, at its level, and clean, where the grains beat against each other on a
steady tone. It is 85 ms late, which susynth-sonicpi makes up for by holding back what plays beside it,
so it is in time but too late to play along to. `susynth-sonicpi render` uses it unless the code says
`quality: 0`; `pitch_dis:` and `time_dis:` are the grains' own character, and keep the grains.

Compatibility: reverb, echo, ping_pong, the filters, distortion, krush, tanh, level, pan, mono,
normaliser, the moving effects, compressor, octaver, flanger, band_eq, eq,
ixi_techno and vowel were checked against scsynth running Sonic Pi's own synthdefs, within a
fraction of a dB, and so was `bitcrusher` (sample for sample)
and `gverb` (its decay and level by band, within a few dB; the reflections' exact pattern is not
GVerb's). `ring_mod`, `whammy` and `pitch_shift` depart from Sonic Pi's on purpose (see
[The house standard](#the-house-standard)). `:autotuner` is our own design (pitch tracking and granular retuning). `:chorus` is not a Sonic Pi effect and was removed.
`out_bus`/`in_bus` and `:sound_out` give a one-time warning.

## Keys

| key | action |
|---|---|
| `^E` | run the block under the cursor (the whole `live_loop` / `do`…`end`; `┊` marks it) |
| `Alt+Enter` | run the whole buffer (Sonic Pi's Run) |
| `^G` | stop every loop and thread (Sonic Pi's Stop) |
| `^P` | stop, or run the whole buffer again |
| `^R` | record a WAV · `^S` / `^O` save / load a set (`.rb`) |
| `Shift` + arrows | select text (also with Home, End, PgUp, PgDn) · `^A` selects everything |
| `^C` / `^X` / `^V` | copy / cut / paste the selection (with nothing selected: the whole line) |
| `Backspace` / `Delete` | delete the selection, or one character |
| `^Z` / `^Y` | undo / redo · `^K` deletes the current line |
| `Alt+u` then a number | mute / unmute that track. A digit with no prefix does not mute |
| `Alt+k` then a number | stop that track (`Enter` stops the loop under the cursor) |
| `Alt+s` then a number | solo that track (`0` clears solo) |
| `Alt+v` `0`–`4` | open Tracks (1), the piano roll (2), the Mixer (3), the log (4) or the code alone (0) in a new window, for another monitor ([more](#use-more-than-one-monitor)) |
| `Alt+c` | the right-hand pane takes the keys: in Tracks ↑↓ choose a track, then the Mixer's keys change it; `Esc` gives them back ([more](#choose-a-track-from-the-tracks-pane)) |
| `Alt+-` / `Alt+=` | level of the live_loop the cursor is in |
| `Alt+,` / `Alt+.` | close / open a filter on the live_loop the cursor is in (`Alt+<` / `Alt+>`: big steps) |
| `Ctrl+↑` / `Ctrl+↓` | nudge the number under the cursor (`Shift` for 10×); heard on the next beat. Or `Alt+↑` / `Alt+↓` |
| `Alt+i` / `Alt+o` | mix in the next set (it starts muted) / fade out the old set |
| `Alt+n` / `Alt+p` | next / previous set in the set list |
| `Alt+l` | session log in the right-hand pane (errors, `puts`, `cue`); Alt+↑↓ scrolls |
| `Alt+r` `0`–`6` | the right-hand pane shows Tracks (1), the piano roll (2), the Mixer (3), the log (4), Sounds (5) or Plug-ins (6), or goes away to leave the code alone (0); `Alt+r` `+` / `-` the next / previous ([more](#change-what-the-right-hand-pane-shows)) |
| `Alt+x` | export MIDI (runs silently in a second sandbox; the music keeps playing) |
| `Alt+j` / `Alt+J` | a song's next / previous section when this one ends (`Alt+}` / `Alt+{` at the next bar); `Alt+g` by name, `Alt+h` hold |
| `Alt+w` | write the live moves (faders, filters, mutes, master, plug-in controls) at the end of the set, as code |
| `m` | The pages pop-up, in the middle of the screen: ↑↓ choose, Enter open, `m` or `Esc` close. In the editor, press `Alt+m` |
| `Alt+f` / `Alt+b` | next / previous page · `Esc` alone goes back to Play |

**Alt shortcuts** (`Alt+m`, `Alt+r`, `Alt+u`, `Alt+Enter`…): hold `Alt` and press the key. On a
Mac, set `Option` to act as Meta (Terminal: Settings → Profiles → Keyboard → "Use Option as
Meta key"; iTerm: Profiles → Keys → Left Option key → Esc+). Terminals send these as an escape
byte and the key together, so they work over SSH and inside tmux. `Esc` on its own is not part
of a shortcut: it goes back to Play, gives the Tracks pane's keys back and closes questions, and
does not clear the message row or the log.

**Pages** open from the pop-up (`m`, or `Alt+m` in the editor); `Alt+f` / `Alt+b` step through
them. `Alt+]` also moves to the next page, and `Alt+M` to the previous one, where the
terminal delivers them. Each page shows its own keys along the bottom.

Re-running a `live_loop` is heard on the next beat, from the same place in the loop (choose
next bar, or Sonic Pi's next pass, in Settings). A change that fails leaves the working
version playing; an error in a loop that was working stops that loop only. A loop that never
sleeps stops with `did not sleep` and the others keep playing. A loop you delete from the text
is marked **not in code** and keeps playing until `Alt+k` (that track) or `^G` (everything).

The **Help** page has the keys and a reference to the language, with susynth-sonicpi's own words:

![The Help page: keys, then Sonic Pi's language with susynth-sonicpi's additions](screenshots/help.png)

**Themes.** Settings › Theme steps through susynth-sonicpi's own three (default-dark, large for a projector, contrast for a washed-out one) and the themes every pmin program has: default-light, nord, gruvbox, dracula, catppuccin, solarized, tokyo-night, rose-pine, everforest, one-dark, the two high-contrast themes, calm and amber. default-dark is the default; a saved `default` still means it.

The frame is banded. Nothing is above the page: its first row is its panes' headings, and each heading is a band, with the pane's name on blue and what is worth saying beside it in bold. Panes side by side have a line between them, and no line crosses a page: the words about the chosen row, at the foot of Sounds, Settings and Plug-ins, have a blank row over them. The row the cursor is on is marked with `▸`, not shaded. That holds everywhere: in the lists beside the code (Sounds, Plug-ins), in a plug-in's controls and in the code itself, the only shading is the headings'. A band short of room leaves whole things out, last first, before it cuts one short. The band at the bottom says where you are and what is going on: the page, the set (with `•` when it has changes not saved), then the tempo, the bar and its beats, and whether it is recording; at its right, what is happening now (dropouts, a change waiting for its bar, the song's section, Link, and where the sound goes). On a narrow terminal the band lets go of the set's name first, then says less (`▶ 120`), then drops the quietest words at the right. The last row is for messages. No keys are named: every key, for every page, pane and pop-up, is on the Help page.

## Reference

### Where things are kept

| What | Linux / macOS default | Change with |
|---|---|---|
| Sets, recordings, samples, instruments | `~/.local/share/susynth-sonicpi/` | `SUSYNTH_SONICPI_DATA` |
| Settings, set list, learnt MIDI knobs | `~/.config/susynth-sonicpi/` (macOS: `~/Library/Application Support/susynth-sonicpi/`) | `SUSYNTH_SONICPI_CONFIG` |
| Compiled Ruby and its snapshot | `~/.cache/susynth-sonicpi/ruby` (macOS: `~/Library/Caches/susynth-sonicpi/ruby`) | `SUSYNTH_SONICPI_CACHE` |
| A set's plug-in sounds | beside the set: `song.rb` has `song.plugins.json` | |

Deleting the cache is safe; Ruby is compiled again on the next launch, and the snapshot
taken again.

### Build

Needs Go 1.25+. Dependencies are vendored, so it builds offline. `make build` builds `susynth-sonicpi`
and `susynth-sonicpi-plughost`, the helper plug-ins run in; a release ships both, and `susynth-sonicpi install`
puts both on the PATH, with the manual page (`cmd/susynth-sonicpi/susynth-sonicpi.1`, built into the program).
A test keeps the page in step with `susynth-sonicpi help`: every command and flag there must be in it.

```
make dist     # archives for linux amd64/arm64, macOS amd64/arm64, windows amd64, with SHA256SUMS -> dist/
make test     # vet + tests (the race detector needs CGO_ENABLED=1)
```

Binaries are about 55 MB, 5 MB of which is the compressed Ruby (`internal/rubyvm/ruby.wasm.gz`,
provenance and licences in `internal/rubyvm/LICENSES`).

**Checking a change to how Ruby runs.** A change to how Ruby starts, how it talks to Go or
how the runtime writes a note must leave what Ruby says alone. `testdata/golden` holds what it
says for susynth-sonicpi's examples and for the 34 that ship with Sonic Pi, and CI compares them on
every push ([how](testdata/golden/README.md)):

```
susynth-sonicpi events -seconds 16 set.rb                            # every line Ruby sends Go, no sound
scripts/golden.sh compare examples testdata/golden/examples  # the same as recorded?
susynth-sonicpi bench set.rb                                         # Ruby's start, run, ^E and steps, timed
go test -run '^$' -bench . ./internal/rubyvm                 # a round trip, a note, each kind of note
```

### Libraries

* [wazero](https://github.com/tetratelabs/wazero) v1.11 (Apache-2.0): runs the Ruby sandbox.
* [ruby.wasm](https://github.com/ruby/ruby.wasm) 2.10.1 build of CRuby 4.0.0 (Ruby/BSD; MIT;
  the third-party parts of the build are listed in `internal/rubyvm/LICENSES`). Earlier builds
  left about 24 KB behind each time a block was left early through C (a `break` out of `each`,
  a `throw`, a loop replaced while it slept inside `each`), and ended Ruby after several
  hundred exceptions in one loop; CRuby 4.0 has the fix for both.
* [oto](https://github.com/ebitengine/oto) v3.5.1 for audio output, with purego, jfreymuth/pulse
  and x/sys.
* [min-kit](https://github.com/CurtisD4q/min-kit), pmin's terminal interface kit: it runs
  the terminal and draws everything around susynth-sonicpi's panes (the heading bands, the bottom band, the
  pages pop-up and the other pop-ups), the same way it does
  for pmin's other programs. susynth-sonicpi draws inside its panes and keeps its own keys.
* [min-base](https://github.com/CurtisD4q/min-base), the first layer of the pmin foundation:
  wording (`text`), cleaning text before it reaches the terminal (`clean`) and keeping paths
  inside a folder (`values`). susynth-sonicpi is one of the programs built with pmin (tier `example`
  in `pmin.json`). min-kit and min-base are private repositories; they are vendored like
  the rest, so the build still works offline, and updating them needs
  `GOPRIVATE='github.com/CurtisD4q/*'`. min-kit needs a Unix terminal, so on Windows the
  live editor is left out of the build, as it always was unavailable there.

The sandbox blocked the Go module proxy and checksum database, so modules were fetched from
GitHub with checksum verification off; run `go mod verify` on a networked machine.

### Real-time priority (Linux)

The thread that makes the sound asks Linux to run it ahead of ordinary programs, so the
screen, Ruby or another program cannot hold it up. Linux allows that only to programs given
the right. `susynth-sonicpi soak set.rb` says whether it was given (`priority: real-time` or
`ordinary`), and so does Settings › **Real-time priority**, where Enter gives the command for
this copy of susynth-sonicpi. To give it, either:

```sh
sudo setcap cap_sys_nice+ep "$(command -v susynth-sonicpi)"    # this one program
```

or let your user ask for it (many audio setups already do, through the `audio` group): a
file `/etc/security/limits.d/audio.conf` with the line `@audio - rtprio 95`, your user in
the `audio` group, and a new login. Without it susynth-sonicpi plays as before, at ordinary priority.
If a set is too heavy for the machine to play in real time, susynth-sonicpi gives the priority back
after a second, so it can never lock the machine up.

Voices and effects are made when a note is scheduled, a quarter of a second before it
sounds, not as it starts: asking the system for an echo's or a reverb's memory in the middle
of a block was the longest thing a block waited for (10 to 15 ms; now under 1 ms).

### The sound device is the clock

A sound card plays at its own rate, a little off the computer's clock, and the two drift
apart for as long as a set plays: a hundred parts in a million is a third of a second in an
hour. Where the output can say how much the device has taken (PulseAudio, PipeWire and the
built-in native output), susynth-sonicpi keeps time by that: the engine keeps its look-ahead in
front of what the device has taken, however fast or slow it runs, and the playhead, MIDI
clock and Link follow it. Sound is no longer thrown away or run short to make up the
difference. `susynth-sonicpi soak` reports the clock in use and the device's measured drift, and
counts the sound server's own buffer running dry as a dropout (`-clock computer` keeps the
computer's clock, to compare). The outputs that pipe into another program (`pipewire`,
`alsa`) and `none` keep the computer's clock.

### How plug-ins are driven

Each plug-in runs in a helper program of its own, so one that crashes takes only its own
sound with it. For every block susynth-sonicpi asks the helper for sound, which passes through
memory the two share. On Linux the helper's answer is a wake-up on that memory: the kernel
wakes the render thread itself the moment the block is done, where a line of text went by
way of an ordinary reader thread (a block there and back: 70 µs, against 110). While it
waits for blocks the helper is a real-time thread a little under the render's; anything
else it is asked (loading, reading controls, saving) it does at ordinary priority.

A plug-in may tell its host its delay only as it starts, so one that finds it out after
playing a little asks to be restarted (CLAP's `request_restart`); susynth-sonicpi now restarts it,
reads the delay again and lines the other sound up with it. LSP's Limiter, whose sound came
out 240 samples after everything else, is now on the sample. Plug-ins are also given the
main-thread call they ask for (`request_callback`) and `clap.thread-check`. A VST3 plug-in
that says its delay has changed (`restartComponent`) is switched off and on the same way.
Some change it without a word (LSP's VST3 Limiter does), so the delay is also read after
every block, in either format: that Limiter was 240 samples out too, and is on the sample.

### Rendering on more than one core

A block's work is shared out over the processor cores: each voice's sound, and the effects
at one depth of nesting, are made side by side, while the render's own thread waits for the
plug-ins' blocks. The pieces are then added up in the order they always were, so a set
renders bit for bit the same on any number of cores (a test checks it). An offline render
always shares its work (a minute of a six-loop set: 47 s on two cores, against 59 on one).
Playing live it shares on machines with four cores or more: Ruby, the plug-ins' helpers,
the screen and the sound server need cores too, and on two the helpers only waited their
turn (a live render there did no better, and in low-latency mode worse). `susynth-sonicpi soak`
reports the threads used, and `-share on` or `-share off` compares the two.

### Verification status

Verified in a sandbox: unit tests (with `-race`), Sonic Pi features through real Ruby (loops,
sync, ring/tick, define, hashes, interpolation, chords, spread, effects, error line numbers,
recovery from a loop that never sleeps), Ruby → engine → audio rendered offline and checked
for beats, live redefinition in real time, the editor through a pty including a first launch
with an empty cache, rendered levels (no clipping), MIDI export, cross-compiles for five targets.
Sonic Pi compatibility is measured on real Sonic Pi files (see
[How much plays](#how-much-plays)), and what Ruby says for susynth-sonicpi's examples and Sonic Pi's
is compared with golden files on every push; the FLAC decoder matches ffmpeg bit for bit on
all of Sonic Pi's samples.
Sound quality is measured by tests (`internal/audiotest`): aliasing, distortion, clicks on
changes, dither, reverb decay and density, echo, filter and EQ responses, envelopes, compression.

Whether the sound is safe while playing live is measured too: `susynth-sonicpi soak set.rb` plays a
set as the editor does and reports the share of a processor core it took, how long each block
took to render against the time it had, dropouts and their causes, how long after it is made
a sound is heard (`heard-in`), the longest wait for the engine's lock,
notes that arrived late from Ruby, memory allocations and garbage-collector pauses, and
plug-in blocks that came late, with the screen read sixty times a second as the editor
reads it. It fails when sound was lost or the engine fell behind.

A soak can also do what a player does to a set while it plays, and check that the sound holds:
`-thorough` turns on all of these, or each can be given on its own with how often.

| flag | what it does while the set plays |
|------|----------------------------------|
| `-edit 8s` | runs the code again, as `^E` does; now and then stops a loop and brings it back, or mixes the set in beside itself and fades the old one out (Alt+i, Alt+o) |
| `-mix 250ms` | moves the Mixer: levels, a mute or solo for a moment, a filter closed a step, the master volume |
| `-plugs 400ms` | turns a plug-in control within a quarter of its range; one move in ten loads one of its presets |
| `-crash 20s` | stops a plug-in's helper program as a crash would, and checks every plug-in that was playing plays again within 15 s (spread out so none is given up on) |
| `-switch 30s` | closes the sound output and opens it again, as Alt+a does, and fails if the sound does not stop within 5 s |
| `-record` | records the whole time, as `^R` does, and checks the recording is as long as the sound made |
| `-every 60s` | prints a line of figures this often, to see when something happened in a long soak |

Dropouts and late notes in the second after a switch or a crash are expected and reported
apart, not held against the sound. A thorough soak lists each second that had trouble in it, with what Ruby was
doing then (its longest step, its garbage collections, the processor time susynth-sonicpi had) and what
was done in the seconds before: the place to start when something is late. It also tells the machine's
trouble from susynth-sonicpi's: a thread above the render's priority that only sleeps a millisecond at
a time measures how long the machine keeps susynth-sonicpi off the processor (a hypervisor taking the
time, on a virtual machine), and trouble in a second when that was over 15 ms is counted
apart, as the moments after a switch or a crash are. All through, the soak keeps watch: if the engine makes no
sound for 3 s it says so and prints what every part of susynth-sonicpi was doing, and a soak of two
minutes or more fails if the goroutines, open files, memory in use after a collection, Ruby's
memory or plug-in helpers keep growing. Measuring starts once every plug-in has loaded. On the test
machine, `soak-in-vm.sh --plugins --load 1` gives the soak real plug-ins and a busy processor
beside it.

The render loops and the plug-in
helper run with denormal numbers off (amd64 and arm64), so a reverb's tail dying into silence
costs no more than the reverb with sound in it; left on, `gverb`'s tail took twenty times as
long and a set with it could not be rendered in real time.

Plug-ins were tried with real ones: Dexed, Odin 2, Six Sines and Surge XT (CLAP), sfizz with
the Salamander and Splendid grand pianos (VST3), Dragonfly Reverb (CLAP and VST3) and LSP's
compressors, sidechain included. Link was tried against Ableton's LinkHut across virtual
networks. The SFZ player was tried with the five instruments `susynth-sonicpi instruments` offers.
Live input was measured through PulseAudio with a virtual sound card.

**Not verified:** a real sound card, macOS, Windows (including their audio inputs, which were
written but never run), a real MIDI device or the ALSA sequencer (MIDI in was tested with
recorded messages only), SuperDirt, listening (every sound change was measured, not heard),
and how close each Sonic Pi synth sounds to the original (it won't sound the same).

### Known gaps

* `control` on an effect only changes sounds that start after it; sounds already playing keep
  the old settings.
* No sample `onset:`. An `.mp3` keeps the short silence its encoder put at the start.
  `midi_*` calls go to the MIDI device in Settings. OSC in listens on this computer only.
* Ruby's own `Thread` isn't available; Sonic Pi's `in_thread` and `live_loop` are.
* **Link** shares tempo, beat and start/stop. There is no Link Audio, and IPv4 networks only. Windows is written but not
  yet tested.
* **Plug-ins:** CLAP on Linux and macOS, VST3 on Linux. No Windows yet, no VST3 on macOS yet,
  and no plug-in windows: a plug-in is driven from code and from its page, by its controls'
  names (the helper is built so windows could be added later). Presets by name need the
  plug-in to offer them (CLAP preset-load, or `.vstpreset` files). VST3 effects are not given
  a sidechain. One plug-in name is one instrument: played from two loops at once, its sound
  follows the loop that played it last (its level, filter and stem); use a tag
  (`"Dexed#2"`) for a second copy. VST3 plug-ins whose two halves must exchange messages
  through the host to work are not served that yet (the ones tried here did not need it).
* **The SFZ player** leaves out filters, LFOs, pitch envelopes, release and pedal samples and
  key switches; sfizz plays those. Live, a sample's first note may be missed while its file
  is read.
