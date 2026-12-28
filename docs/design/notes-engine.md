# How susynth could play a language that sends notes

A design for the owner to decide on, written before any of it was built. **On 27 December 2026
the owner decided: option A, with the language in the module's own helper program and not inside
susynth.** What that makes untrue here has been changed, and says so. What is built of it is in
`docs/modules.md`. The rest is as it was written, and its figures are the trial's. It was
written on 25 December 2026 from susynth at `f4b7fd2`, susynth-sonicpi at `c876f82`, susynth-sonicpi-module at
`a3fc879`, and a trial made for it, which is described at the end and is in no repository.

Every figure is from one machine with two cores of a 2.3 GHz Xeon and no sound card. "A core"
is one of those.

## The short of it

- Glicol's engine gives sound. Sonic Pi's gives notes, and susynth has no place that takes
  notes and has a module's synths play them.
- **Real Ruby can be shut in exactly as a reader is.** The trial made CRuby 4.0 with Sonic
  Pi's runtime into an ordinary `reader.wasm`. Today's susynth, unchanged, added it, read a
  set with it and found a missing bracket. This was thought to be the hardest part, and it is
  the best news here.
- **Synths cannot go in the sandbox at a fair price.** The same Go synths cost about five
  times as much there as in a program of their own.
- So the choice is **A**: the language runs shut in and gives notes ahead of time, and the
  module's helper program, which makes its effects today, makes its synths' sound too. Since the
  decision of 27 December the sandbox the language runs in is in that helper too, in a
  process of its own.
- It needs one thing of the sandbox that a reader does not have: memory that grows in place.
  Without it one step took 1.1 seconds. With it the worst of 24,000 took 12 ms.
- What it costs a person: a first start of about 15 seconds, once; about 260 MB of memory (as
  built: 11 seconds, as the module is added, and 200 MB); and
  notes from a keyboard or another program heard up to a quarter of a second late if they go
  through the language.

## The three options

| | A. Notes ahead; the module's helper sounds them | B. The module makes its own sound, shut in | C. Notes ahead; only susynth's own voices |
| --- | --- | --- | --- |
| The language runs | in a sandbox in the module's helper, beside susynth (as first written: in susynth's sandbox, off the thread that makes sound) | in the sandbox, on the thread that makes sound | as A |
| What crosses | notes and other events, with their times | sound, as Glicol's does | as A |
| The synths are | the module's, in its helper | the module's, in the sandbox | none: samples, SFZ, plug-ins, the tone and the singer |
| Sounds like susynth-sonicpi | yes: the same Go code | yes, to be proved | no: `:tb303` has nothing to play it |
| One synth voice costs | 0.6% of a core on average | 3.1% on average; the dearest 18% | nothing new |
| If the language hangs | notes stop; the rest plays on, and it is restarted | susynth goes silent and must be ended by hand | as A |
| New in susynth | a sequencer for events, voices in the helper's protocol, memory that grows in place | a second form of engine; probably running it ahead too, to hide Ruby's slow steps | the sequencer, and memory that grows in place |
| New in the module | the notes half of the runtime, and a sandbox for it in the helper; synths and samples in the helper | both, in one engine file: Ruby and Go do not link together, so two files or synths rewritten | the notes half only |
| What it rules out | sound on Windows until helpers work there; a module whose sound is fully shut in | plug-ins and SFZ instruments on a part, unless notes are given as well; large sets | Sonic Pi as itself |
| Later, Tidal or Strudel | the same road: they answer "what plays until then" | each would bring a synth compiled for the sandbox | the same road, with susynth's sounds |

**I would choose A.** It is the only one where a Sonic Pi set keeps its sound and a hung loop
cannot silence susynth. C is A without the synths, so it is a stage on the way to A and not a
different road: a first pull request could stop there and be played with samples. B looks
simplest, since `lang.Block` carries sound already, but it puts the least predictable code on
the one thread that must never wait.

**A fourth was set aside, for two reasons, and one of them still holds.** It was Ruby and the
synths together in the helper: the least work, and close to what susynth-sonicpi is.

- *The helper is not shut in, so a stranger's set would be a stranger's program with your
  rights unless the module took care of it.* The module takes care of it: its helper runs Ruby in
  a sandbox of its own, with what susynth's gives and no more. The same sets were tried on both
  roads, and got the same. On Linux the helper also gives up its own rights to files and
  programs before it runs a set.
- *susynth could not know whether it had.* **That is still so.** susynth sees a program that answers
  questions, and cannot see how it answers them. What there is for it: the module's own tests; the
  sha256, which shows that the program is the one the module names, and not that it is safe; and that
  a person is told, as a module with a helper is added, that it runs with their rights. Someone
  who writes another language for a helper has to shut its sets in too, and nothing in susynth
  makes them.

The rest of this describes A.

## What crosses, and in what form

Two crossings, and both exist in some form today.

```
 set ──▶ helper: language (sandbox) ──events, with times──▶ susynth ──events──▶ helper: synths ──sound──▶ mixer
                      ▲                                        │
                      └──── "run this", "give me up to T", "this came in" ┘
```

**Language to susynth.** Plain data in JSON (`kit/modwire`): the questions a reader in susynth's
sandbox is asked through three functions, here on lines to the helper and back (`kit/langhelp`),
which asks its own sandbox. The line adds about a quarter of a millisecond to a question. It is a new ability, asked of an instance of its own, so that the editor's
questions never wait for the music. As with `lang.Expander`, a module may keep it in a file of
its own. Sonic Pi would not: the reader's file is opened twice.

| susynth asks | with | and is given |
| --- | --- | --- |
| begin | the names of the samples and voices there are, and the tempo | nothing |
| run | code, the time it is heard from, whether it replaces or starts afresh | mistakes |
| until | a time | every event before it, in order |
| came in | a time, a name, values (MIDI, OSC, a button) | nothing |
| stop | a part, or all | nothing |

An event has a time, the part it is of, the line of code, and is one of these:

| Event | What it carries |
| --- | --- |
| note | a number of its own, the voice or sample, pitch, level, length, the effect it plays into, and options by name (`cutoff: 80`) |
| change | the number of a note or an effect still sounding, the options that change, and over how long |
| effect opens, closes | its number, the one around it, its name and options |
| tempo | for the bar counter |
| said | what the code printed, or a mistake while it played |

Times are seconds from the set's start. susynth turns them into samples. Beats are not
used, because each Sonic Pi loop can have a tempo of its own. A note cost about 78 characters
in the trial's form.

susynth checks what it is given as it does a reader's answers: times in order and inside
what was asked for, numbers that are numbers, names in plain characters, and a limit on how
many events one answer may hold.

**susynth to the helper.** The effects' protocol with two more things: a part, which takes
events and gives a block of sound, and the names of the voices there are. The effects a part
opens in its code (`with_fx`) are made inside that part, so sound crosses once for each part
and not once for each effect. One crossing took 0.07 ms, of a block that lasts 10.

## Time

**susynth keeps time, by the sample.** The language has no clock of its own. It is told "up to
T", works out what happens before T, and answers. It never waits. So a render gives the same
notes as playing live, and can go as fast as the machine does.

**Notes are asked for a quarter of a second ahead**, and half a second while a change is
being taken in. susynth-sonicpi uses these two figures, and its comments say why: a change
took over 250 ms on a busy computer.

**When the module is late:**

1. susynth plays what it has. Everything but the late part goes on: effects ring, plug-ins
   sound, the clock runs.
2. A note that comes after its time plays at once if it is less than 50 ms late (a figure to
   try, not one that was measured). After that it is left out, since a burst of old notes is worse than a gap. Changes, effects and tempo are
   always taken.
3. How often this happens is counted and said, as late blocks are now.
4. No answer in two seconds means it hung. It is ended and started again.

In a render susynth waits, so nothing is late.

**The price of asking ahead.** What comes in from outside reaches the code at the time it has
got to, so a loop that waits for a MIDI key plays up to 250 ms after it. A part played by hand
need not pay this: susynth can send those notes straight to the helper.

## How the language's own ideas would work

All of these are written and working in susynth-sonicpi's `runtime.rb` (3,433 lines). They
stay inside the module, and susynth knows nothing of them.

- **sleep.** Each loop is a Ruby fiber with its own time. `sleep` moves that time on and gives
  way. The loop furthest behind always goes next.
- **live loops** are parts: each has a track, a fader and a stem.
- **sync and cue** pass between loops inside the module. Only cues from outside cross.
- **random numbers** come from Sonic Pi's five fixed tables, 4.3 MB, so a seed gives the notes
  it gives in Sonic Pi. In the first 19 seconds of `pro.rb` the trial's 191 notes, random ones
  among them, had the same times, pitches, loops and lines as susynth-sonicpi's.
- **changing the code.** susynth says from what time the new code is heard. The new version of
  a loop starts where the old one's pass began, runs silently to that time, and takes over. It
  keeps its count and its place in the random numbers. If it fails, the old version goes on.
  The language is not restarted, because all that state is in it.

**What stops a program that never sleeps.** No one guard is enough. Each row was tried, the
first three in susynth-sonicpi's own sandbox and the last two in the trial's:

| Code | What stopped it | After |
| --- | --- | --- |
| a loop with no `sleep`; `while true; end` | the runtime's own count of steps: only that loop ends, and its line is named | under 10 ms |
| 900 MB in one string | the memory limit: only that loop ends | 6 ms |
| a loop that rescues every error and tries again; a slow regular expression; `7**(10**7)`; sorting 5 million numbers | nothing in Ruby: the two-second limit, which the helper keeps, and susynth should the helper not | 2 s, then a restart |
| `play` with `sleep 0.0001` | **nothing.** Each step answers, but 10 seconds of music took 31 to work out | never |
| 100 new threads every tenth of a second | the memory limit, and not cleanly: the answer was broken | 0.4 s of music |

So A needs, besides the count and the two seconds: a limit on events in a second (I would say
2,000), and a restart after an answer that cannot be read. The runtime's guard also stops a
loop after 0.25 s by the clock, which would make a render depend on how busy the machine is.
In a module it should go by the count alone.

A restart took 0.4 s (as built, 22 ms, where the helper itself goes on) and loses each loop's count and random place. To make it rare, a change
can be tried first in a second copy that nobody hears, as Glicol's changes are. That copy
costs about 125 MB more (as built, about 30 MB as it is opened).

## What makes the sound

**Sonic Pi's synths and samples are the module's.** They exist, as Go, in susynth-sonicpi's
`internal/synth`: 66 synths that play a pitch, besides the drums, and 206 samples (34 MB). (41 of the
synths and 195 of the samples turned out to have a clear licence, and only those go in.) The
package imports nothing else of that program, and builds alone. It moves into the module's
helper. The samples go in `samples.zip`, inside the 64 MiB limit.

**Effects are the 40 the module has.** `with_fx` in the code and `# lead through reverb` in a
comment would use the same code in the same helper. Two things are missing there today:
options that slide, and `pre_amp` and `pre_mix`.

**susynth's own voices stay susynth's.** `# lead plays sfz piano`, or a plug-in's name, takes
the part's notes away from the module's synth, as it does from Glicol's. The person's own
samples are found by susynth and handed to the helper.

**The sound must be held to something.** susynth-sonicpi has no `sound.txt`. One should be
taken from it before its synths move, for its own examples at least. Without it "no loss of
sound quality" cannot be checked. That it sounds like Sonic Pi itself was not looked at here.

## What runs Ruby

The study in the plan of 24 December listed what Ruby needs of the program around it: pipes,
a gigabyte, an allocator, a snapshot, a patch, stand-ins for a JavaScript bridge. It concluded
that Ruby does not fit. The trial took them one at a time. Most can be done once, when the
module is built.

| Ruby needs | What was found |
| --- | --- |
| pipes and arguments | not needed: a small WebAssembly shim gives it a reader's three functions |
| 1 GB of memory | not needed: it runs in the reader's 512 MB. 256 MB was enough for one set |
| a snapshot kept on disk | not needed: the started Ruby's memory is written into the file itself |
| the `memset` patch | done to the file as it is built |
| stand-ins for the JavaScript bridge | merged into the file as it is built |
| a time limit on each call | readers have it. It costs Ruby about a quarter more: 2.5% of a core against 2.0% |
| **an allocator that grows memory in place** | **needed, and only what runs the sandbox can give it:** the helper, now. wazero calls this experimental |

What came out:

| | |
| --- | --- |
| the file | 53 MB, against a limit of 64 MiB; 25 MB zipped |
| first start, once for each version | about 15 s, compiling |
| each start after | 0.4 s |
| reading a 52-line set | 14 ms (the Glicol module takes about 7 ms for a set, by the plan) |
| playing | 4 to 5% of a core, for two small sets over two minutes |
| the worst step | 12 ms; without the allocator 162 ms in one set and 1.1 s in the other |
| memory | about 260 MB for the first copy, 125 MB for each after |
| opening a file, running a command, loading sockets | each refused, and only that loop ended |

What I do not know:

- **Room.** The file is 11 MB under the limit. A larger Ruby may not fit. 40 MB of it is
  Ruby's memory, and I did not try to make that smaller.
- **Long play.** The longest run was two minutes of music.
- **arm64 and macOS** were not tried.
- **Large sets.** The sets were 30 and 52 lines.
- **How long the build keeps working.** It edits a WebAssembly file by hand and with Binaryen.
  It would need a script and a test, and may break with a new Ruby.
- **Other ways to run the language** (mruby, Opal, a Ruby written in Go) were not tried. Each
  runs less than all of Ruby, and with real Ruby working I saw no reason to.

## What the kit has, and what is missing

| There now | Missing |
| --- | --- |
| `lang.Notes`, a kind of language; `modules check` accepts it | anything that plays one: outside checks, tests and examples nothing asks for the kind |
| `lang.Block.Notes` and `lang.Note`: part, frame, pitch, voice, length, level, line | a note's number, its options, its effect; changes; effects opening and closing |
| `lang.Player`, asked for each block on the thread that renders | a player asked ahead, on another thread. This is a new ability, and `Player` stays as it is for sound |
| the reader's sandbox, its limits and its wire (`internal/modhost`, `kit/modwire`) | memory that grows in place; a start again after a hang, with what was playing (a reader that stops is started again, and has nothing to go on with); questions about playing |
| `internal/modengine`, for engines that give sound | nothing: a notes language does not use it |
| `kit/fxhelp` and `kit/fx`: effects in a helper | voices, and parts that hold their own effects |
| `kind`: `language` or `effects`, and since form 2 of `module.json` `both` | nothing: a module that is both was missing here |
| tests every language must pass (`langtest`) | tests of a player asked ahead: the same events however often it is asked, none before their time |

Built since, by 27 December: what plays such a language ahead of the sound (`internal/ahead`),
its questions (`lang.NotePlayer`), its tests (`langtest.CheckNotes`), memory that grows in place,
and a language in a helper (`kit/langhelp`, `internal/langhost`). A module's own voices are not.

`docs/modules.md` says a language's reader is asked with no more than a clock. That stays true.

## Not ruling out Tidal and Strudel

Both work out what plays between two times, which is the `until` question. Nothing in the
events is Sonic Pi's: options are names and numbers, and effects are optional. A bridge to an
outside program would give the same events. Nothing was designed for either.

## Licences

Facts, as the files say them. None of this is advice.

| Part | Licence | Bears on |
| --- | --- | --- |
| susynth | Apache 2.0 | all |
| CRuby | Ruby's licence or 2-clause BSD; parts with notices of their own | A, B, C: in the module's file |
| ruby.wasm | MIT, with a `NOTICE` for LibYAML, zlib, wasi-libc, OpenSSL and wasi-vfs | A, B, C |
| Binaryen, used to build the file | Apache 2.0; it is not in the file | A, B, C |
| susynth-sonicpi's runtime and synths | GPL-3.0, as that repository has said since 25 December 2026 (Apache 2.0 before) | A, B; C the runtime only |
| the Sonic Pi module | GPL-3.0; its README gives the reason: its filters follow SuperCollider's, which is GPL-3.0 | A, B |
| Sonic Pi | AGPL 3.0 or later as a whole, and its parts under licences of their own: most of the desktop app's code is under MIT. By its `LICENSE.md` as read on 25 December 2026. Which file the random tables come from was not looked up here | the random tables |
| Sonic Pi's samples | CC0, as their README says | A, B, C |

Three things follow for the owner to weigh:

- The synths follow SuperCollider's formulas as the effects do, and say so in their comments
  (`native.go`). The effects were moved to GPL-3.0 for that reason, and susynth-sonicpi, with the
  synths, is under GPL-3.0 as a whole too.
- In A, GPL code runs only in the helper, a program of its own. (The language is under GPL-3.0 in
  the module, so this holds since the language is in the helper too.) In B it would run inside
  susynth's own process.
- `module.json` has one `license` for the whole module, where A would have files under
  different ones.

## What to decide

Decided on 27 December 2026: A, with the language in the helper (1), and one module for both (5).

1. A, B or C; and if A, whether to stop first at C.
2. Whether 260 MB and a 15-second first start are acceptable for this module.
3. Whether a second copy, for trying changes, is worth 125 MB more.
4. The synths' licence, before any of them moves.
5. Whether one module may be a language and bring effects, or whether Sonic Pi becomes two.

## The trial

So that it can be made again:

1. Take `ruby.wasm` from susynth-sonicpi (npm `@ruby/4.0-wasm-wasi` 2.10.1), apply that
   repository's `memset` patch, and rename its `_initialize`.
2. Write a WebAssembly shim that exports `susynth_alloc`, `susynth_call`, `susynth_free` and an
   empty `_initialize`, and calls Ruby's own `rb-eval-string-protect` and `rstring-ptr`. Write
   stand-ins for the imports that are not WASI's. Join all of them with Binaryen's
   `wasm-merge`.
3. Start it, load `stdlib.rb` and `runtime.rb` without the last line, about 100 lines of Ruby
   that answer `describe`, `read`, `run` and `until`, and the random tables.
4. Write its memory, where it is not zero, into the file as its data.
5. `susynth modules add` it, then `susynth modules check trial a.trb`.

The notes were asked for from a test in a copy of `internal/modhost`, 12,000 steps of 10 ms for
each of susynth-sonicpi's `first.rb` and `pro.rb`. Synths were measured one voice at a time for
a second of sound, the same Go program run as it is and in wazero.
