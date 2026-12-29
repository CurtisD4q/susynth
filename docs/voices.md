# What a module's voices must answer

For whoever writes the voices of a language: the synths and samples that its sets name, played by
the module's own helper program. susynth's end of this is `internal/voicehost` and
`internal/ahead`; both ends of the talk are `kit/voicehelp`, and a helper in Go that uses it has
to write only a `voicehelp.Source`. A small whole one is `kit/example/rounds/voices`, and
`internal/knocktest/testdata/both` a helper with it. What is written here is what a helper in
another language has to do, and what one in Go is held to.

## How a module says it has voices

In `module.json`, which is of form 2 and of kind `both`:

```json
"voices": true,
```

- **With it**, susynth starts the helper once more, with the one word `voices`, when a set of the
  language is first played. The program that plays its effects and the one that is its language are
  processes of their own, so that voices that fail stop neither.
- **Without it**, susynth plays the language's notes with a tone of its own.
- With it, **nothing of susynth's stands in for a voice**: where the helper does not start, or has
  ended for good, its notes are silent and that is said.

susynths from before this refuse a manifest that has the word, as they do any they do not know.

## Which notes are the voices'

A note comes from the language as a `lang.Event`. It strikes a sample where `drum` is not empty, and
is otherwise played by the voice it names.

1. A part whose set gives it an instrument or a plug-in (`# lead plays Surge XT`) plays that, and
   the voices' sound of it is not heard.
2. A note whose `drum` is the name of a **sample of the person's own** (or of one another module
   brings) means that one, though the helper may have one of the name. Voices that say they sound such samples
   (`own`: *The person's own samples*) are handed it, and given its notes with `own` true. To others it is not given:
   susynth plays it, with no effect of the code's round it.
3. A note whose `drum`, or `voice` where it has none, is among the names the helper gave is the
   helper's. It is marked, so that susynth does not sound it too. The roll, MIDI and the outputs
   show it as any other.
4. Any other note is silent. To say so is the language's: see below.

**The names must not change while the helper runs**, and a name must always mean the same sound. A
sound that does not exist is not in the list, and nothing is put in its place.

### What the language is told

When a set is run, `lang.Run` has `samples`: the person's own, those other modules bring, and the
helper's; and `voices`: the helper's. So the language can tell a name nobody has, and say it at the
set's line (a mistake that is a `Warning`, or an
`EventMistake` as the set plays), and can give a note for a sample of the person's own whose name it
does not know. Both lists are as they were when the set was run.
The person's own are the first of `samples`, and `lengths` has how many seconds each of them lasts, as its file is then (0: the file does not say).

A language should give **no note** for a sound that does not exist. If it gives one, that is silent.

## The lines

The helper is given one line at a time on its standard input, and answers on its standard output.
Fields are parted by one tab, a line ends with `\n`, and none is longer than 16 MiB. Standard error
is kept, and its last line shown where the helper does not start.

| The helper writes | When |
| --- | --- |
| `hello susynth-voices 1` | first, before it reads anything, within a minute of being started |
| `names` *NAMES* | once, for `names` |
| `opened` *ID* | the player is open. *PATH* opens nothing from then on, so map it first |
| `refused` *ID WORDS* | it is not, and why. What is sent for *ID* after that is passed over |
| `wrong` *ID LINE WORDS* | a note cannot be sounded, or failed. *LINE* is the note's `line` (0: it has none). It is a warning in the log, at that line. Say each thing once until the next `restart`, and no more than 40 |
| `late` *ID N* | *N* notes were left out, as they came too late |
| `took` *ID* | the sample is read, and *PATH* is not needed any more |
| `untaken` *ID WORDS* | it is not, and why. The one it had by that name, if any, is kept |
| `say` *WORDS* | one line for the person, now and then |

| susynth writes | What the helper does |
| --- | --- |
| `names` | answers with what it can sound |
| `open` *ID RATE PATH* | opens a player: *ID* is a number that is used once, *RATE* the frames a second (48000 now; 8000 to 96000), *PATH* a file of at least 8,392,704 bytes to open and to map, shared, to read and write. On Linux it is susynth's own open file (`/proc/…/fd/…`), sealed: it cannot be made shorter or longer |
| `notes` *ID GIVEN* | takes the notes, and how far all of them are given |
| `restart` *ID ERA FRAME* | forgets every note and every sound, clears the memory's rings, and has the clock go on at *FRAME* in *ERA* |
| `close` *ID* | lets the player go. It answers nothing |
| `sample` *ID NAME RATE SIDES FRAMES PATH* | has a sample of the person's own by *NAME*, in the place of the one it had by it. Only a helper that said `own` is told |
| `unsample` *NAME* | forgets it. It answers nothing. Notes that sound it go on |

- The helper **always reads**, whatever a voice is doing. Lines for one player are done in the order
  they came. Players are apart from each other, and are made beside each other: there is one for each
  set that plays, and one that tries sets and is never heard.
- A line that is none of these ends the helper, on either side. When its input ends, it ends.

*NAMES*, as JSON on one line:

```json
{"voices":["beep","saw"],"samples":["bd_tek","ambi_choir"]}
```

With `"own":true` beside them it sounds samples of the person's own too (below). A susynth from before that leaves it alone.

*GIVEN*:

```json
{"up_to":1.25,"notes":[{"slot":0,"at":1.0,"kind":"note","part":"lead","line":4,"voice":"saw","pitch":57.5,"level":0.8,"length":0.5,"options":[{"name":"cutoff","value":80}]},
                       {"slot":1,"at":1.0,"kind":"note","part":"drums","line":9,"voice":"bd_tek","drum":"bd_tek","options":[{"name":"rate","value":0.5}]}]}
```

| Field | What it is |
| --- | --- |
| `up_to` | every note before this time has now been given. There may be no notes with it |
| `slot` | where in the memory the note's part sounds, 0 to 63. Several notes share one |
| `at` | when it starts, in seconds from where the clock is 0. It never waits to be told so: the notes come about a quarter of a second before |
| `voice`, `drum`, `pitch`, `level`, `length`, `options` | as the language gave them (`lang.Event`). A note without `drum` always has a `pitch`, and **0 is one**, the lowest key. [What 0 means](lines.md#what-0-means) in other fields is on that page. Any other that is missing was not said, and the voice then has its own; `level` is above 0 and up to 1, `pitch` a MIDI note that need not be whole, `length` in seconds |
| `own` | with true, `drum` is a sample that was handed over, whatever the helper has by that name |
| `part`, `line`, `from`, `to` | which part, and where in the set. For `wrong` |
| `id`, `into` | the note's number, if it may be changed, and that of the effect it plays into: below |

**There is more to come.** Each entry of `notes` is an event of the
language's with its `slot`, in the order the language gave them. **susynth passes on the kinds and fields that it knows** ([lines.md](lines.md)
has them), and no others: what is your language's own goes in `options`. A later susynth may
send other kinds than those here, and other fields. So:

- **A kind that the helper does not know, it passes over,** and plays the rest. It does not refuse the line, say
  `wrong`, or count it in `late`. Look at `kind` before anything else of an entry.
- **A field that it does not know, it leaves alone,** in an entry, beside `up_to`, and beside `at`.
- Neither makes a new version of the protocol: the first line stays `hello susynth-voices 1`. A new *line* would.

**None of this is a set's text**: it is names and numbers.

### The person's own samples

A helper opens no file of the person's. susynth reads it, and hands over what is in it: *FRAMES* 32-bit floats of the left
side and, where *SIDES* is 2, as many of the right after them, in the byte order of the computer, at *RATE* frames a second, as the file has
them. On Linux *PATH* is susynth's own open file, sealed: nobody can write to it. Open it to read, and copy it.

- One is no more than 64 MB, and those a helper has are no more than 256 MB and 1,024 together. susynth lets go
  (`unsample`) of those struck longest ago. One that is too long stays susynth's to play.
- They come as a set that names them is run, or as the first note strikes one. **A note may come before its sample**, which
  takes a moment to read: it is silent, and the next are heard. The helper says nothing of it: susynth does, which knows why. Who makes a
  file waits.
- A file that has changed is handed over again when a set is run. A note that sounds goes on with what it had.
- A helper that is started again is handed those that are struck, anew.

A helper in Go gives its `Voices` a method `Sample` (`voicehelp.Sampler`) and says `Own` in its `Names`; `Serve` does the rest.

### Effects in the code, and what changes

A language may open effects round some of its notes, and change a note or an effect as it sounds
(Sonic Pi's `with_fx` and `control`). These come among the notes, in the order in which they happen, with
`slot` -1:

```json
{"slot":-1,"at":0,"kind":"effect","part":"lead","line":2,"id":7,"voice":"echo","options":[{"name":"phase","value":0.25}]}
{"slot":0,"at":0,"kind":"note","part":"lead","line":3,"id":8,"into":7,"voice":"saw","pitch":57}
{"slot":-1,"at":0.5,"kind":"change","id":8,"options":[{"name":"cutoff","value":80},{"name":"cutoff_slide","value":2}]}
{"slot":-1,"at":4,"kind":"effect-end","id":7}
```

| `kind` | What it says |
| --- | --- |
| `effect` | an effect opens, that notes play into by its `id`. `voice` is its name, and `into` the effect that it lies in |
| `effect-end` | no note that comes after this one plays into it: by the order of the events, not by when a line arrives. A later note with its `into` is played without it. Those before it are in it to their end, and it rings on until it is over |
| `change` | the `options` of the note or the effect `id` change, from that moment |

- A number (`id`, `into`) is above 0 and **below 2 to the 53rd** here. The language gives one below 2 to the 40th, and susynth adds to it which
  copy of the language it is from. None is used again while anything of what had it can sound.
- **An `into` or an `id` that names nothing you know**: play the note without it, or leave the change be, and say nothing.
- **`NAME_slide`** is over how many seconds the option `NAME` gets to where a change has it. It holds for the
  changes after it too.
- **Each part has an effect of its own.** The code says no more than which effect a note plays into, and an effect
  may be round several parts. So a part gets one, of the same options, with its first note into it, and a change goes
  to each part's. An effect that moves by itself is then where it would be, had it run since it opened. What answers to
  how loud its sound is does not do the same for two parts as for their sum: whoever writes the effects says so.
- **`kill`**, in a `change` of an effect, ends it at once where it is not 0: what plays into it is not heard from then on, and
  neither is what it rings on for. It cannot be taken back, and an effect needs no option of that name for it. In a `change` of a note it is an
  option as any other, and the voice's to do.
- These three are **never left out for being late**: one that is late is done at once.
- An effect that the helper has not, or that fails, is left out: what plays into it is heard without it, and that
  is `wrong`, once, at its line.
- `until` counts what an effect rings on for.
- A helper that is started again is told of the effects that are open, with the `at` they opened at, and then in one
  `change` of what they were changed to.

A helper in Go gives its `Voices` a method `Effect` (`voicehelp.Effects`), and a `Voice` a method `Change`
(`voicehelp.Changer`); `voicehelp.Serve` does the rest.
Where the effects of a player may hold only so much memory, `Voices` says how much each holds and how much all may
(`voicehelp.Sized`). Which are left out then goes by the frame each begins on, so a set is the same each time.
An `Effect` that has a `Release` (`voicehelp.Releaser`) is told when it is done with, so that what it holds can be used
for the next: a set may open effects for hours.

## What a set sends

A language may have the program send messages of its own, with two more kinds of `lang.Event`. They are not given to the helper that
sounds the notes: susynth sends them, or does not.

| Kind | What is in it |
| --- | --- |
| `midi` | `bytes`: one whole message as numbers, the status first: one to a channel, or clock, start, continue or stop. `port`: the MIDI port the code names, if it names one |
| `osc` | `text`: the address, which starts with `/`. `values`: up to 64 arguments. `port`: `"host:port"`, or nothing for `127.0.0.1:4560` |

A value is `{"number":0.5}`, sent as a 32-bit float, or `{"text":"go"}`; or it says its `type`: `int` (`number` is whole, 32 bits),
`text` (it may be empty), `true` or `false`. A type that susynth does not know leaves the whole event out.

- `port` is a wish. The person says where a set may send to, and the set is told, at its line, what does not go.
- The end of a note is an event of its own, with its own time. susynth ends what a set began and did not end, when the set is stopped or
  replaced, and never leaves out the end of a note for being late.
- `lang.Event.SentWrong` says why an event is no message, and susynth asks it of every one.

## The memory

Each player has one piece of memory with the helper, in the byte order of the computer. All of it is
0 when it is opened. It is **at least** 8,392,704 bytes: a later susynth may put more behind the rings, so do not refuse a
longer one.

| At byte | What | Who writes |
| --- | --- | --- |
| 0 | `made`, 64 bits: how far every slot's sound is made, as a **mark** | the helper |
| 8 | `read`, 64 bits: how far susynth has read, as a mark | susynth |
| 16 | `tick`, 32 bits: 1 more at each change of `made` | the helper |
| 20 | `turn`, 32 bits: 1 more at each change of `read` | susynth |
| 64 | `until`, 64 times 64 bits: for each slot, the frame its sound ends at, as far as it is made. It says whether a part still rings | the helper |
| 576 | nothing yet, up to 4096. These stay 0, and are not to be used: a later susynth may give them a meaning | nobody |
| 4096 | the rings: 64 slots of 16,384 frames each, a frame being two 32-bit floats, left and right | the helper |

**A mark** is an era in its top 24 bits and a frame in the 40 below. The first era is 0 and starts at
frame 0. `restart` begins another. susynth takes nothing from an era that is not its own, so a mark
of before says nothing after it.

**`until` is how far the slot's sound has been made, and not where a note is to end**: while something sounds in the slot it goes up with `made`, and it stays where it is once the last of the sound has been written.
Written ahead, as a note's own end, it does no harm: the part is shown as sounding until then.

`until` is a plain frame, with no era, and **0 where nothing has sounded** since the last `restart`.

**After `restart` *ID ERA FRAME***, in this order: forget every note, sound and effect; write zeros in the ring of each slot that has been used; write 0 in all of `until`; write `made` as the mark of *ERA* (its lowest
24 bits) and *FRAME*; add 1 to `tick`, and wake. The clock is the same: `at` 1.5 is still the frame 1.5 × *RATE*, and *FRAME* may be any, 0 among them. Until `read` has a mark of the new era, *FRAME* counts for it. Before the first
`restart` the era is 0 and the frame 0, as the memory is when it is opened.

**A frame's place** in a ring is its number modulo 16,384. Frame *f* is played *f* / *RATE* seconds
after the clock was 0, and a note at `at` starts on the frame nearest to `at` × *RATE*.

**What the helper does, over and over:**

1. It takes the lines that have come.
2. It may make sound up to the lesser of `up_to` (× *RATE*, rounded to the nearest frame, as `at` is) and `read` + *RATE* / 10. Where `read` is
   of another era, the *FRAME* of `restart` counts for it. It never makes more: the ring would be
   written over before it is read.
3. If there is nothing to make, it sleeps until `turn` changes or a line comes, and at most a few
   milliseconds, then goes to 1.
4. It makes at most 480 frames of **every slot that has ever had a note** since the last `restart`,
   silence too: a part that is over is written with zeros, since the ring is read again and again. A
   slot that gets its first note is cleared whole first.
5. It writes `until` for each slot that sounded in those frames, then `made`, then adds 1 to `tick`,
   and wakes whoever sleeps on `tick`. The marks and counts are written and read as atomic values,
   in this order.

On Linux both ends sleep on `tick` and `turn` with a futex (shared, not private); elsewhere they look
again every tenth of a millisecond (`kit/beside`, `Sleep` and `Wake`).

## The sound

- **Level.** 1.0 is full scale at the master with every fader as it begins, as Glicol's own sound is.
  Write what the voice is to sound like; susynth's fader, effects and master come after it. Its
  `level`, pan and envelopes are the voice's to do: susynth turns nothing by a note's `level`.
- **What comes last in a part** (a mixer's level or filters) is done to the slot's sum, after the effects: a helper in
  Go gives its `Voices` a method `Part` (`voicehelp.Parts`), and each part has one of its own from `Serve`.
- **Add** the notes of a slot together. Do not limit or clip the sum.
- **What is not sound** (NaN, an infinity) must not be written. susynth reads such a value, and any
  past 65,536, as silence. `voicehelp.Serve` ends a voice that gives one, and says so.
- **A note is late** when its frame was made more than 0.05 s ago, or has been read past. One that is less late starts at once, from its beginning, and is not counted. **You may leave out every late
  note, and count it in `late`. You may instead begin one part-way that has half a second or more to come; it is then not counted.** `voicehelp.Serve` begins those of which as much is to come as has passed: a pad,
  or a long loop, for voices that have a method `Skip` (`Skipper`).
- **A helper that is late.** Where `read` has gone past what is made, what is past is not made: go on from *RATE* / 10
  after `read`, with silence before it. A helper that
  worked through the past first would stay late for as long as that takes. Write `until` for each slot that goes on, or whose note has yet to start, before `made`: else its part seems to be
  over, and the slot may be given to another. `voicehelp.Serve` does this.
- **Quick to start.** What takes long, such as reading a sample's file, is done as the note comes, on
  another thread (`voicehelp.Preparer`), and not as it starts. A note comes about 0.15 s before it is
  made, when a set plays.
- **The same each time.** The same notes give the same sound, to the bit, whatever the sizes that
  they are made in, or two renders of a set differ. `voicehelp.Serve` therefore gives an effect its sound in steps of
  128 frames, counted from where the era began, once a set has one; it may then have made up to 127 frames less
  than it might. Where a voice uses chance, it begins from
  something of the note's.
- **Numbers too small to matter** are zero on the thread that makes the sound (`kit/fpu`).

## If it hangs or ends

- susynth's thread only copies. What is not in the memory in time is silence, and it goes on.
- A helper that has sound to make and makes none for 2 seconds is ended. One that ended, or was
  ended, is started again, is told of each player anew (`open`, then `restart` at the frame that has
  come) and given the notes from then on, but for those of the 10 ms it was at. What was ringing is
  lost. That is said, with the reason.
- After the third time in a minute it is left stopped until everything is stopped (`^G`) and a set is
  run again.
- A render to a file waits for the sound, for up to 4 seconds. If it does not come, or the helper
  ended, the render stops and says at what second of the set.

## Trying it

`voicehelp.Serve(source, os.Stdin, os.Stdout)` with a source of yours, and at the other end
`voicehelp.Talk` and `Line.Open`: `kit/voicehelp/voicehelp_test.go` does so in one process and holds
every rule above that it can. With the module in a folder:

```
susynth modules add FOLDER
susynth render -seconds 8 -stems set.EXT
```

writes each part's sound alone, straight from the helper but for the fader.
