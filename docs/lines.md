# What crosses between susynth and a module

This page is for who makes a module **without the kit**, in a language other than Go, or wants to know what
the kit does. With Go, `kit/README.md` and [modules.md](modules.md) are enough. It has every line and byte of interface 1 but
those of a module's voices, which are in [voices.md](voices.md).

- [Rules for all of it](#rules-for-all-of-it)
- [A reader: three functions](#a-reader-three-functions)
- [The questions](#the-questions)
- [Playing: run, until, came, stop](#playing-run-until-came-stop)
- [The events](#the-events)
- [What is left out, and said](#what-is-left-out-and-said)
- [A language in a helper: the lines](#a-language-in-a-helper-the-lines)
- [Effects: the lines and the memory](#effects-the-lines-and-the-memory)

## Rules for all of it

- **JSON is UTF-8, on one line where it crosses in a line.** Names are in small letters with `_`. An empty list may be `[]`, `null` or
  left out; so may a number that is 0 and a text that is empty, but where this page says that it is always written.
- **What you do not know, pass over in silence**: a field, a kind of event, a kind of `came`, an ability. A **line** that you do not know ends the
  talk, on either side.
- **`type` says what a value or an option is.** Without it, it is a number; with a `text` that is not empty, and no `type`, it is a text. An option of
  a type that you do not know is left out. A `came` or an event that has a *value* of such a type is left out whole. Never read one as a number.
- **Lines count from 1.** 0 is none, or the whole set. **`from` and `to` count characters of the line from 0**, `to` being just after the last one, and
  a character is a Unicode code point: not a byte, and not a UTF-16 unit. `to` 0 is the whole line. In `é = play 60` the word `play` is from 4 to 8.
- **Times are seconds from the start of the set**, never beats.
- **A part is named letter for letter as `read` named it**, in every event and every question. If your sets write `:lead` or `lead:`, choose one form (`lead` in the examples here) and use it in both.
- An *ID* in a line is a number from 1, below 2^32. It goes up, and none is used again as long as the helper runs. After it was started again they may begin anew.
- **What you may not count on**: how susynth's own tone sounds, how long it waits for something, how often it starts a thing again, and what else is in a helper's environment may change without a new interface. Promised, as the least
  there will be, are two seconds for an answer of a set that plays and for a block of an effect, and ten seconds for one that reads for the editor.
- **susynth writes lines of comment into a set**, each a line of its own that begins with the `comment_mark`, and may put one between any two lines of it: a song's sections, its mix, its takes. The set is to
  play as before with them in it.

### What 0 means

JSON leaves a number out where it is 0, so a field that is not there and one that is 0 are the same. For some that is a value like any
other, and for some it is "not said". This is each number that crosses:

| Of | Field | 0, or not there |
| --- | --- | --- |
| a description | `min_tempo`, `max_tempo` | not allowed: susynth refuses the language |
| a reading | `tempo` | the set names none |
| a part | `first`, `last` | not allowed: a line is counted from 1 |
| a comment | `line` | not allowed |
| a mistake | `line` | it is of the whole set |
| a mistake, an event | `from`, `to` | `from` is a place, counted from 0. `to` 0: the whole line |
| an event | `at` | a time: the start of the set |
| an event | `line` | nobody knows where in the set |
| an event | `pitch` | **a value: the MIDI note 0.** A note that a voice plays always has its pitch, and there is no "not said". That of a note with a `drum` is not read |
| an event | `level` | not said: the note is as loud as the voice has it. A note that is to be silent is left out, or is given a level just above 0 |
| an event | `length` | not said: the voice's own length, and a sample to its end |
| an event | `id` | the note is never changed. Not allowed of an effect, its end and a change |
| an event | `into` | into no effect |
| an event | `tempo` | not allowed of a tempo; no other kind has it |
| an event | `beats` | not said: the bar goes on as it was |
| an option | `value` | a value. What is not said is an option that is not there |
| what is given | `up_to` | a time: nothing has been given yet |
| code to run | `at` | a time |
| code to run | `tempo` | the program says none |
| code to run | `lengths` | each is of a sample whose file does not say how long it is |
| a question | `at`, `to` | a time |
| a question | `most` | as many events as you like to give at once |
| what came in | `at` | a time |
| what came in | `channel` | it has none: it is a cue |
| what came in | `number` | a value: the MIDI note 0, or the controller 0. A cue has none |
| what came in | `level` | a value: a key was let go, or a knob is at its lowest |
| a value | `number` | the number 0, where its `type` says that it is a number |
| a question, an answer | `interface` | from before it was said: read it as 1 |
| an answer | `wire` | not allowed: susynth refuses the language |
| a note of the voices | `slot` | a value: the first |
| an effect's name | `mix` | a value: nothing of the effect is heard |

### What a helper is

A file that the computer can start by itself: `add` copies it and makes it executable, and susynth starts it by its whole path. **A script with a `#!` line is one**, where what it names is there on the
person's computer. A module says which kind of computer each is for (`helper-linux-amd64`); a script is listed once for each.

- Only the files that `module.json` lists are copied. Find them beside the program itself, by the path it was started with.
- The folder it runs in is the one that susynth was started in, and may be any: do not count on it, and write nothing there.
- Its environment is small: `PATH`, `HOME`, `USER`, `LOGNAME`, `TMPDIR`, `XDG_RUNTIME_DIR` as the person has them, `LC_ALL=C`, `LANG=C`, `TERM=dumb`, `NO_COLOR=1`, and the two of susynth's
  below. An effects helper has `GOGC=25` too, which is for programs in Go.
- It runs with the person's rights. It is one program, started up to three times: for its effects with no word, with `language`, and with `voices`. Each is a process of its own.

### What susynth can do, and what you need

susynth says `"interface": 1` in `describe`, and `SUSYNTH_INTERFACE=1` to each helper. **A module that says no `needs` is of interface 1.** What is
added to an interface later has a *word*: susynth says those it knows as `"knows": ["…"]` in `describe` and, with spaces between, in
`SUSYNTH_KNOWS`. There is none yet. Without a word you do without what it is for. Where you cannot,
`module.json` says so, and a susynth that does not know it refuses the module as needing a later one:

```json
{"susynth": 1, "needs": 1, "needs-also": ["comment-end"], "name": "taps"}
```

(`comment-end` is an example: no susynth knows it.) The number goes up only if something is taken away, or comes to mean something else.

**A new line is sent only to who said that it takes it**: a language in what it can (`can`), voices and effects in their answer to `names`.

## A reader: three functions

A reader is a WebAssembly file (`"reader"` in `module.json`), built as a library, a WASI *reactor*. It has a memory of its own,
exported as `memory`, of 512 MB at most, and exports:

| Function | Type | What it does |
| --- | --- | --- |
| `_initialize` | `() -> ()` | is called once, before all else |
| `susynth_alloc` | `(size: i32) -> i32` | gives the place in memory of `size` bytes that susynth may write a question to |
| `susynth_call` | `(place: i32, size: i32) -> i64` | answers the question there. **The upper 32 bits are the answer's place, the lower 32 its size** in bytes |
| `susynth_free` | `(place: i32) -> ()` | the answer at that place has been read, and its memory is yours again |

- Question and answer are one JSON object each. susynth calls `susynth_alloc`, writes the question, calls `susynth_call`, reads the answer, and gives
  `susynth_free` the *answer's* place. The question's memory is yours to let go once you have read it.
- It may import `wasi_snapshot_preview1` and nothing else. There are clocks; there are no files, arguments, environment, network or output.
- An answer is 32 MB at most, and is to come within ten seconds; two for a set that plays. Its first start, which compiles it, may take far longer.
- One that traps, or takes too long, is stopped, and started again for the next question about another text. **The new one may be asked anything first**: `describe` is not asked again of one that reads for the editor. One
  that plays a set is asked `describe`, and then `run` with the set and an `at` of now.
- An instance is asked one question at a time. One reads for the editor, and each set that plays has one of its own.

## The questions

`ask` says which it is. A question may have `effects`, a list of the names of all effects there are: look at it if a set in your
language can name one. **An answer that cannot be given is `{"error":"why"}`**, in words for a person.

### `describe`

```json
{"ask":"describe","interface":1}
```
```json
{"wire":1,"interface":1,"can":["play"],"description":{"name":"rounds","kind":"notes","version":"1","extensions":[".rounds"],"comment_mark":"#","part_word":"round","min_tempo":30,"max_tempo":300,"words":[{"text":"play","group":"notes","about":"play 60 for 0.5 level 0.8: a note"}]}}
```

**`"wire": 1` is needed**: it is the form of the questions, and an answer without it is refused.

| In `description` | Needed | What it is |
| --- | --- | --- |
| `name` | yes | as in `module.json` |
| `kind` | yes | `notes`; or `sound`, which only the Glicol module can be |
| `version` | yes | the language's version, for a person |
| `extensions` | yes | the endings of its files, each in `module.json` too |
| `comment_mark` | yes | what starts a comment that runs to the line's end: 1 to 4 characters, no space |
| `part_word` | yes | what a part is called: one word, 24 bytes at most |
| `min_tempo`, `max_tempo` | yes | the beats a minute it plays: above 0, and up to 100,000 |
| `title` | no | its name for a person, 40 bytes at most |
| `words` | no | for the Sounds page: `text`, `group`, `about`; 5,000 at most |
| `groups` | no | the groups that `words` are listed in, in the order to show them: `name`, and `about`, a line on it |
| `cannot` | no | what the language cannot do here: a line each, for the person |
| `versions` | no | the versions a set can ask for. For Glicol's engines: leave it out |
| `notes_word` | no | what the language calls the place where a part's notes are written, for the editor's words. None: "notes" |

`can` has the abilities beyond reading. `check` and `play` are promised; the others that `kit/modwire` has may be replaced one day, each under another
name.

### `read`

Asked at every key: be quick, never fail, and give the same answer for the same text.

```json
{"ask":"read","code":"# hi\ntempo 120\nlead:\n  play 60 for 0.5 level 0.8\n  rest 1\n  hit bd\nx\n"}
```
```json
{"reading":{"parts":[{"name":"lead","first":3,"last":7,"heard":true}],"comments":[{"line":1,"text":"hi"}],"tempo":120,"samples":["bd"],"mistakes":[{"line":7,"from":0,"to":0,"text":"x is not a word of rounds"}]}}
```

- `parts`: each voice of the set, its first and last line, and whether it is `heard` (it then has a track).
- `comments`: those with a line to themselves, `text` without the mark. **susynth keeps a song's sections, mix and takes in them**: leave none out.
- `tempo`: that the set says; 0 for none. `samples`: those it names, each once. `input`: it plays the audio input.
- `mistakes`: `line`, `from`, `to`, `text`, and `warning` for one that the set still plays with: `susynth check` fails it all the same, and it is rendered. `absent`, beside `warning`: the sound is the
  language's own, and is not in this module; the set is then no worse for it.

### `mistakes`, `hints`, `aimless`

Asked with `code` as `read` is, of a language that has `check` in `can`. Each is answered with `{"mistakes":[…]}`: what cannot be done, what is done but
not as it may seem, and lines that are aimed at nothing.

### `fx-names`

Asked of one that has `fx-names` in `can`: `{"names":["echo","reverb"]}`, those of the effects in `effects` that a set can name in a comment (`# bus space reverb room 0.9`, `# lead through
echo`). A language that has no such ability has them all.

### `takes-fx`

Asked of one that has `takes-fx` in `can`: which effects a set can name, and what to write in the place of one that it cannot.

```json
{"ask":"takes-fx","names":["echo","ixi_techno"]}
```
```json
{"taken":[{"name":"echo","taken":true},{"name":"ixi_techno","taken":false,"instead":"use wobble"}]}
```

## Playing: run, until, came, stop

For a language that has `play` in `can`. susynth keeps the time; the language has no clock, and is told how far to work.

```json
{"ask":"run","code":"tempo 120\nlead:\n  play 60 for 0.5 level 0.8\n  rest 1\n","play":{"run":{"at":0,"tempo":100,"samples":["bd"],"voices":["bell"]}}}
```
```json
{}
```
```json
{"ask":"until","play":{"to":1,"most":2}}
```
```json
{"given":{"events":[{"at":0,"kind":"tempo","tempo":120},{"at":0,"kind":"note","part":"lead","line":3,"voice":"bell","pitch":60,"level":0.8,"length":0.25}],"up_to":0}}
```
```json
{"ask":"until","play":{"to":1,"most":200}}
```
```json
{"given":{"events":[{"at":0.5,"kind":"note","part":"lead","line":3,"voice":"bell","pitch":60,"level":0.8,"length":0.25}],"up_to":1}}
```
```json
{"ask":"came","play":{"came":{"at":1.1,"kind":"cue","name":"go","number":0,"level":0}}}
```
```json
{"ask":"stop","part":"lead","play":{"at":1.2}}
```

**`run`**: play `code` from `at` on.

- The answer has the set's `mistakes`. With one that is no `warning` the code is **not taken**, and what plays goes on.
- `afresh` true (susynth 2.1.0 does not send it; a later one may, and `modules check NAME SET` tries it once): forget all that played; each part starts at `at`, and `id`s may begin from 1 again. Else the code *changes* what plays: a part that is in both goes on, as your
  language has it.
- `tempo` is susynth's, for a set that says none. `samples` and `voices` are the names that can be sounded: a set that names another gets a `warning`. **Where
  `voices` is not there, say nothing of a voice**: what plays the notes has none by name, and a warning fails `susynth check`. The same goes for `samples`.
  `lengths` are the seconds that the first of `samples`, the person's own, last (0: not known).

**`until`**: give what plays before `to`, and was not given yet.

- **Every event before `up_to` has now been given.** It is `to` when that is all; less when you stopped at `most`, and you are asked again. `most` 0, or left
  out: as many as you like, up to 8,192.
- Events are in the order of their times, none before the last answer's `up_to`, all before `to`. Those of one time are in an order that is the
  same each time.
- Before any code was taken it is an error (`{"error":"no set has been run"}`), so that a language that was started again is not taken for a silent one.
- **The same notes however it is asked**: in one question or a thousand, with any `most`. So work a time out from the set, and never
  by adding up the steps you were asked in. How far ahead you are asked is susynth's to choose, and may change.

**`came`**: something came in, at `at`. It is answered with `{}`; whatever else is in the answer is passed over, for now.

| `kind` | What it has |
| --- | --- |
| `cue` | `name`, and `values`: below |
| `note` | a key: `name` of the device, `channel` from 1, `number` 0 to 127, `level` above 0 to 1; **`level` 0 is the key let go** |
| `control` | a knob: `name`, `channel`, `number`, and `level` from 0 to 1 |

`at`, `number` and `level` are always written, though they are 0.

| A value in `values` | |
| --- | --- |
| `{"number":1.5}` | a number |
| `{"type":"int","number":64}` | a whole number, of 32 bits |
| `{"type":"text","text":"loud"}` | a text, which may be empty |
| `{"type":"true"}`, `{"type":"false"}` | yes, and no. Nothing else is in it |

An `osc` event of yours has its values in the same way.

**`stop`**: the part `part` ends at `at`; without `part`, every one does. It plays again, as new, when a `run` has it.

**What was given is settled.** A `run`, `came` or `stop` of a time before the furthest you were asked for happens *at* the furthest you were asked for. One of a time to come waits
until then. Of one time, they happen in the order they were told in, and before the notes of that time.

`langtest.CheckNotes`, in the kit, holds a module to all of this, whatever it is written in (`modwire.Asked`).

## The events

Each has `at` and `kind`, and may have `part`, and `line`, `from` and `to`: where in the set it is, to light it as it plays.

| `kind` | What it says | Its fields |
| --- | --- | --- |
| `note` | a note starts | `voice`, `drum`, `pitch`, `level`, `length`, `options`, `id`, `into` |
| `tempo` | the tempo to count bars in from here | `tempo`; `beats` in a bar (0: not said) |
| `said` | the set wrote a line | `text` |
| `mistake` | something went wrong as it played | `text` |
| `effect` | an effect opens round notes | `id`, `voice` (its name), `options`, `into` |
| `effect-end` | no more plays into it | `id` |
| `change` | a note or an effect changes as it sounds | `id`, `options` |
| `midi`, `osc` | the set sends a message out | `port`, `bytes`; or `port`, `text` (the address), `values` |

| Field | |
| --- | --- |
| `voice` | what plays the note, as you name it |
| `drum` | the drum or sample that it strikes. A note without it has a `pitch` |
| `pitch` | its MIDI note, which need not be whole. **0 is a pitch**, the lowest key: a note without `drum` that has no `pitch` is at 0, and susynth always writes it on to the voices |
| `level` | how hard, above 0 and up to 1. 0 or none: not said, and the voice has its own |
| `length` | seconds. 0 or none: not said |
| `options` | what else the set says of it, by name: `{"name":"cutoff","value":80}`, or `{"name":"vowel","type":"text","text":"a"}`. `NAME_slide` is over how many seconds a change of NAME gets there |
| `id` | a number of a note that may be changed, or of an effect: from 1, **below 2 to the 40th**, and never given twice until a `run` that is `afresh` |
| `into` | the `id` of the effect that it plays into |

**How a note is changed as it sounds.** A `change` has the note's `id` and `options`, and these are names that your language and what plays its notes agree on: susynth has none of its own, for the pitch and the level neither. The kit's
example says `level` and `level_slide`; Sonic Pi says `note`, `amp`, `note_slide`. `pitch` and `level` of the event itself are not looked at in a `change`.

### What sounds the notes of a language that has no voices

Where the module has no `"voices": true`, susynth plays each part with one tone of its own, a triangle wave that dies away within a second, or with the instrument that the person gave the part (`# lead plays Surge XT`).

- It goes by `pitch` (above 0: the lowest key itself is silent), `level` (none: as loud as can be) and `length` (none: a quarter of a beat; 64 beats at the most), and slides nothing.
- **It takes no notice of `voice`, `options`, `into`, `effect`, `effect-end` and `change`.** An effect that the *person* asks for in a comment (`# lead through reverb`) is heard. `voices` is not in `run` then.
- A `drum` strikes a sample by its name: one of a module that brings `samples`, yours among them, or of the person's own. `samples` in `run` has all of those. It is played whole, as loud as `level` says; a name that nobody has is silent.

**susynth passes on the kinds and fields that it knows, and no others.** What is your language's own, for voices of your own, goes in `options`.

## What is left out, and said

An event that is not within these bounds is left out, and the rest plays. The person is told in its place, once for each reason since the set was run: "a note is left out: its level is 1.2,
and one is above 0 and up to 1".

| What | Bound |
| --- | --- |
| `level` | 0 to 1 |
| `pitch` | -1,000 to 1,000 |
| `length` | 0 to 86,400 s |
| `voice`, `drum`, an option's name or text | 400 bytes, of characters that can be shown |
| `options` | 200 of a note. Those past it are left out, and the note plays |
| `id`, `into` | 0 to 2^40 - 1; an effect, its end and a change need an `id` |
| `tempo` | from `min_tempo` to `max_tempo` |
| `beats` | 0 to 1,000, or it is as if not said |
| `at` | not before the event before it, not after `up_to`, and before `to` |
| a message sent | 1,000 of each kind in a second; 1,024 bytes of text; 64 values; no system exclusive MIDI |

**The whole answer is refused**, and the set stops with an error, where it has more events than `most`, or more than 8,192, or an `up_to` past `to` or before the last one. A `part`, `line`,
`from` or `to` that cannot be is taken off, and its event plays; a kind that susynth does not know is left out in silence.

## A language in a helper: the lines

The helper is started with the word `language`. Lines go over its standard input and output: fields are parted by one tab, a line ends with `\n`, and is 32 MB at most. **Write
nothing else to standard output**; what you have to say to yourself goes to standard error, whose last line susynth shows if the helper ends.

| The helper writes | When |
| --- | --- |
| `hello susynth-lang 1` | first, within a minute of being started, before it reads |
| `opened` *ID* | the copy is open |
| `answer` *ID N JSON* | the answer to question *N* |
| `stopped` *ID N WORDS* | in the place of either: the copy is no more, and why. *N* is 0 for one that did not open |

| susynth writes | What the helper does |
| --- | --- |
| `open` *ID MS CACHE* | opens a copy of the language, within *MS* milliseconds. *CACHE* is a folder to keep what is made of its files in; it may be empty |
| `ask` *ID N MS JSON* | has the copy answer, within *MS* milliseconds. *N* counts its questions from 1. The questions are those above |
| `close` *ID* | lets the copy go, whatever it is doing. It answers nothing |

- **Always read**, whatever a copy is doing. Copies are asked beside each other: one reads for the editor, and one is for each set that plays. A copy is asked one question at a time.
- Stop what takes longer than *MS*, and say `stopped`. A helper that has said nothing a second after that is ended, with all its copies.
- **An answer may be the set's own words.** Send on none that has a line's end, or another control character, in it.
- It ends when its input ends.

## Effects: the lines and the memory

The helper is started with no word at all. Lines are as above, and 1 MB at most.

| The helper writes | When |
| --- | --- |
| `hello susynth-fx 1` | first, within a minute, before it reads |
| `names` *JSON* | each time it is asked `names`, at once: it is also how susynth finds out whether it hangs |
| `say` *WORDS* | one line for the person, now and then: more than one in a second is not shown |

| susynth writes | What the helper does |
| --- | --- |
| `names` | answers with its effects |
| `new` *ID NAME RATE PATH OPTIONS* | makes an effect, and answers in its memory as block 1. *RATE* is frames a second, *PATH* the memory's file |
| `set` *ID NAME OPTIONS* | changes those options, and no others. It answers nothing |
| `tick` *ID FRAMES BLOCK KEYED* | makes a block of *FRAMES* frames, 1 to 4,096, and answers as block *BLOCK*. *KEYED* is `1` where there is a sidechain, else `0` |
| `free` *ID* | lets the effect and its memory go. It answers nothing |

*JSON* is a list, or an object with that list in it, which has room for more later. A susynth before 2.1.0 reads the list only:

```json
[{"name":"echo","mix":0.5}]
```
```json
{"effects":[{"name":"echo","mix":0.5}]}
```

`name` is one word.

**`mix`** is how much of the effect is heard where the set does not say, from 0 to 1. **susynth does the mixing**, and turns the result by `amp`: the helper gives the effect's sound alone, at full. If the set says `mix` or `amp`, they are in *OPTIONS* too,
and on a bus `mix` always is: take no notice of either, or they count twice.

*OPTIONS* is an object of numbers, `{"phase":0.25}`: those that the set says, and not those that it does not say. One that is no number, leave alone.

**Which options are times** an effect says itself. A set gives times in beats, and the helper is given those in seconds, worked out by the tempo as the set is run; every other option comes as the set has it:

```json
[{"name":"echo","mix":0.5,"times":["phase","decay"]},{"name":"crush","mix":1,"times":[]}]
```

**`times` left out is not the same as `[]`**: an effect that does not say has five by their names, `phase`, `decay`, `max_phase`, `attack` and `release`.

**How loud.** 1.0 in an effect's memory is full scale: what a voice writes as 1.0 comes in as 1.0, with its fader as it begins, and leaves susynth at full scale. Give the effect's sound at that level too: one that
does nothing gives what it got. Several parts on a bus may add up to more than 1.0: do not cut that off.

**A module that is a language too** (`"kind": "both"`) is always started for effects as well. One that has none greets, and answers `names` with `[]`.

### An effect's memory

*PATH* is a file of at least 98,368 bytes, all 0, that susynth made for this effect: open it to read and write, and map the first 98,368 bytes, shared. On Linux it is susynth's own open file
(`/proc/…/fd/…`), sealed, so that it cannot be made shorter; it is gone once `new` has been answered. Numbers are in the byte order of the computer.

| At byte | Size | What | Who writes |
| --- | --- | --- | --- |
| 0 | 32,768 | the sound in: 4,096 frames of two 32-bit floats, left and right | susynth |
| 32,768 | 32,768 | the sidechain, the same way: what the effect is to listen to | susynth |
| 65,536 | 32,768 | the sound out, the same way | the helper |
| 98,304 | 4 | `done`, 32 bits: the block that is finished | the helper |
| 98,308 | 4 | `status`, 32 bits: 0 it went well; 1 there is no such effect, or it could not be done | the helper |
| 98,312 | 56 | nothing yet. They stay 0, and are not to be used | nobody |

For each block:

1. susynth writes the sound in, and the sidechain if there is one, and then the line `tick`.
2. The helper reads *FRAMES* frames, and writes as many out.
3. It writes `status`, then `done` with the number of the block, both as atomic values in this order, and **wakes whoever sleeps on `done`**: on Linux with a futex, shared and not
   private. Elsewhere there is nothing to wake, and susynth looks again and again.

- susynth waits two seconds at most, and five for `new`. The sound then goes by the effect unchanged, until the block is answered after all.
- *BLOCK* goes up by 1, and comes round from the largest number to 2.
- Do the lines of one effect in their order, and effects beside each other: one that is slow is not to hold the others up. **Always read.**
- What is not a number, or is infinite, ends the effect for good. Do nothing on this thread that waits: no files, no memory from the system.
- A helper that ends, or writes a line that is none of these, is started again, a few times in a minute; its effects are made anew, with the options they had.
