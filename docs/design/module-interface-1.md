# The module interface, version 1

**Decided on 29 December 2026; [what was decided](#what-was-decided) is at the end.** Nothing in it was built when it was
written, on that day, from susynth at `e95d07f`, by
reading `kit/lang`, `kit/modwire`, `kit/voicehelp`, `kit/fxhelp`, `kit/langhelp`, `internal/modules`,
`docs/modules.md` and `docs/voices.md` as somebody would who wants to write a module for ORCA, for Csound, or
a bridge to TidalCycles. No such module was written: what is said of those three is read, not tried.

## The short of it

- **What crosses can be frozen, and the Go packages need not be.** A module holds the kit it was built with.
  What two sides built years apart must agree on is `module.json`, the JSON questions, the helper's lines and the
  shared memory. That is the interface.
- **Twelve things are to be put right first.** Four matter most: a name for a text value (`Option`), a comment that
  has an end, a word for the interface that both sides say, and a clear statement that the engine and some twenty
  abilities are not in version 1.
- **The good news:** the part a new language needs is small, and already nobody's own: `describe`, `read`,
  `mistakes`, the four questions of notes, and the voices. Notes, effects and changes can already grow
  without a new version.
- **Two things are being added before the freeze:** a set that sends MIDI and OSC. **One is left room for** and not
  built: a language that plays what comes in as it comes.
- **Csound and Tidal fit as languages of notes in a helper.** ORCA does too, but cannot show its grid
  change as it plays. A language whose engine makes its own sound does not fit in version 1.

## Who would come, and where they would stop

| | How it would fit | Where it stops today |
| --- | --- | --- |
| **ORCA** | a language of notes; a reader and a player, small enough for WebAssembly | a set is a grid. A comment is `#…#`, with an end, and susynth writes its own comments with a mark at the front only (6). The grid changes as it plays, and nothing says so (a new kind of event could, later). A language of notes in a sandboxed `reader` is read and not played: it needs a helper (4) |
| **Csound** | the score gives notes and the voices are Csound itself, in the helper | an instrument that is always on and hears the others (a global reverb) belongs to no part, and there are only slots of parts. Text p-fields do not cross (1). Its sound cannot come from an `engine` (3) |
| **A bridge to Tidal** | a helper that runs GHCi and asks it for the events of each stretch of time, which is how Tidal works | many of its parameters are text (`vowel "a"`, `unit "c"`), and an option is a number (1). It thinks in cycles, and a set's bar is susynth's (7). The helper has to find a Haskell that is not in the module, and nothing says where it may look |

## (a) What to put right before it is frozen

"Later" is what it costs once modules by others are out.

| | What | Now | Later |
| --- | --- | --- | --- |
| **1** | **An option can be a number only** (`lang.Option`). Add a text beside the number, as `lang.Value` has already for a cue | a field, and a line in each end's checks | high: an older voice helper passes over a field it does not know, so it would play `vowel "a"` as `vowel 0`, and nobody would be told |
| **2** | **There is no one version, and susynth never says its own.** `module.json` has a form (1, 2), the questions a `Wire` (1), three greetings a 1 each, and the engine a "form 0". A module cannot ask what the susynth it runs in knows | one more word in `describe` and in what starts a helper | high: a module cannot find out from a susynth that never learnt to say it |
| **3** | **The engine is Glicol's.** What an `engine` file is asked (`gl_init`, `gl_update`, `gl_process`…) is written in `internal/glicolvm`, not in the kit. `Conductor`, 19 calls, is how susynth drives it | say that it is no part of version 1. Refuse an `engine` of any other module in plain words | high if left unsaid: somebody copies it, and Glicol's engine can then not change |
| **4** | **Where a language runs decides what it can do.** Notes and voices need `kind: both`, which must have effects' helper too; a sandboxed `reader` that gives notes is read and not played | either play those as well, or allow a helper with a language and no effects. At the least, allow a `both` whose `names` of effects is empty, and say so | middle: a new form of `module.json`, and older susynths refuse it |
| **5** | **`module.json` refuses a field it does not know.** So one more optional word needs a new form, or shuts out every older susynth (`voices` did). Take unknown fields that begin `x-` in silence, and tell the person of others without refusing. Keep refusing in `files`, whose programs are run | small | high: older susynths stay as strict as they are now for ever |
| **6** | **A comment has a mark and no end** (`CommentMark`). susynth keeps a song's sections, mix and takes in comments, and writes them itself. Add `CommentEnd`, empty for most | small in the interface; every place that writes a comment has to use it, and there are many | high: an older susynth would write lines that break the set |
| **7** | **Bars are 4/4 but for a `time` comment.** A language can say its tempo (`tempo`) and not its bar. Add beats in a bar to that event, 0 for not said | a field | low: a field that is not said means as before |
| **8** | **Two styles of names in one JSON.** Events are `at`, `up_to`; readings, mistakes, edits, grids and descriptions are `Line`, `Text`, `MinTempo`, only because Go wrote them so. A module in another language has to know which is which. Name all in small letters | tags on some 20 structs. Go reads either case, so modules made before go on being read. One that is not in Go and reads capitals in a *question* has to change; Sonic Pi's should be looked at | high: it is every field at once |
| **9** | **What each end does with what it does not know is not the same.** Voices pass over an unknown kind and field, and end at an unknown line. The effects' helper passes over an unknown line. `kit/langhelp` ends. Write one rule (below) and hold all three to it | small | middle |
| **10** | **0 is "not said" for some numbers, and a value for others.** `level` 0 is not said for a note and "let go" for a key that came in; `pitch` 0 is a real MIDI note and is left out as if not said. Say it field by field in the docs, and decide `pitch` | a page of docs, perhaps one field | middle |
| **11** | **What a language will not take is asked by a trick.** Glicol leaves some effects of the Sonic Pi module out, as it has its own (`ixi_techno`: use `wobble`). `// bus b ixi_techno` without that module tells the person to add it, and with it says that there is no such effect. susynth could tell already: it gives `fx-names` every effect it knows of, and those that do not come back are not taken. It does not look there. The reason is got by checking a made-up set (`// bus asked ixi_techno`) and reading the mistake. Add one question: names in, and for each whether it is taken, and if not a word on what to use | a question under a name of its own in `Can`, and the check in susynth. Without the question susynth can stop the wrong advice today | low, but the trick would be frozen with the rest: a module's mistake for that made-up line is part of the interface as long as susynth reads it |
| **12** | **The docs and the code disagree.** `voices.md` says that a number (`id`) is below 2 to the 53rd; `kit/lang` and susynth's check hold it below 2 to the 40th, and leave out the event otherwise. `modules.md` says under "not built yet" that susynth's own voices play such a language, and further up that the module's may | words | a module written from the page loses notes without a word |

**Other questions of the kind in 11.** I looked for more places where susynth guesses what a language would say:

- *A drum's or a voice's name*: `drum-names` and `sounds` say it.
- *A sound left out of the module*: `Mistake.Absent`, since #330. It is a good example of how a field is added: it is left out
  where it is not set, an older module goes on as it was, and only the language can say it.
- *The options of an effect*: from susynth's own list (below).
- *Which commands a language can do*: from `Can`, and that holds.

**Smaller, and worth doing in the same go:**

- An answer to many questions is by position (`Counts`, `Yes`, `Names`): `note-at` gives its index in `Counts[0]`.
  Each needs a line in the docs, or a name of its own.
- `describe` has `Kind`, `sound` or `notes`; susynth looks at the second only.
- An empty list may cross as `null`. Say that both are none.
- An effect's helper says a name and a mix, and not which options an effect takes. susynth has a list of the
  options of Sonic Pi's effects (`internal/modules/options.go`), so a slip in another module's is not told of. Let
  `names` carry them. A field, cheap later as well.
- `new` is refused with no reason (`Refused`), and an effect cannot say how long it holds sound back.
- The effects that susynth knows are sent with every question (`Question.Effects`). Once, when it changes, is enough.

## What is added before the freeze: sending

The Sound builder is building it. Two kinds of event, `midi` and `osc`, beside `note` and the rest. A susynth that does
not know them passes over them whole.

| Field | In | What it is |
| --- | --- | --- |
| `port` | both | where the set would have it go: a MIDI port's name, or `host:port`. It is a wish: the program decides, and says at the event's line when it does not send. (Not `to`, which an event has already: a place in the line) |
| `bytes` | `midi` | one whole message, 1 to 3 numbers, the channel in the first. No system exclusive |
| `text` | `osc` | the address, which begins with `/` |
| `values` | `osc` | its arguments: `lang.Value`, with a `type` |

What belongs in the interface, and not only in the program: the message leaves as what sounds at `at` is heard; one that is late is
left out, but the end of a note never is; susynth ends the notes it began when a set stops, so a language need not; a render sends nothing.
A `type` that somebody does not know leaves out the whole event, so that others can be added.

If `type` and `text` are how a value that is no number is written there, an option (1) should be written the same way.

## What is left room for: playing what comes in

A key or a knob reaches a language today by `came`, and what it plays in answer is heard up to a quarter of a second late: notes are
asked for that far ahead, and what was asked for is not taken back. That is no fault for a cue, and is too late for a
keyboard. It is not to be built now. These keep the way open, and cost nothing:

- **The answer to `came` is empty, and may one day hold events**, to be heard at once. Say now that susynth passes over whatever is in it.
- **How far ahead a language is asked is susynth's to choose**, and may be less one day. A language must not count on a quarter of a second. `CheckNotes`
  asks in pieces of many sizes already.
- **Sound that comes in** has no way to a module's voices. It would be one more ring in the shared memory. So: say that the memory is *at
  least* so many bytes, and that bytes 576 to 4095 of its first page are 0 and not to be used.

## What is left room for: what is worked out from a sound

Sonic Pi's `onset:` starts a sample at the third or the fifth beat that is heard in it. Where those are is worked out from the sound, which the
voices' helper has and the language has not, and the language has to know before the note is due. Nothing goes that way today. It is not to be built
now. What keeps the way open:

- **`names`, the helper's answer, is an object, and may one day hold more** than `voices` and `samples`: facts about a sample, by
  its name. Each end passes over a field there that it does not know.
- **`run` may one day hold them for the language**, beside `samples` and `voices`, which are lists of names and stay so.
- What takes long to work out can come later, in a question of its own in `Can`, or a kind of `came`: a language passes over a kind that it does not know.

## What version 1 is, and what it is not

**In it**, and promised:

1. `module.json`, of both forms.
2. `describe`, `read`, `mistakes`, `hints`, `aimless`: what every language needs.
3. `run`, `until`, `came`, `stop`, and every kind of event there is.
4. The three helpers' lines and memory: effects, language, voices.
5. The three exported functions of a `reader`.

**In it and marked "may change"**: the abilities that write a language's code for the editor (`write`, `steps`, `notes`,
`takes`, `parts`, `solo`, `catalog`, `example`, `sets`, `tell` and the rest). One is offered by name in `Can`, and a susynth that
does not know the name does without. So each can be replaced by another under a new name, and old modules keep
working with less. They need no freezing, and they are the part with the most of Glicol in it.

**Not in it**: `engine`, `conduct`, `expand`. They stay Glicol's and susynth's between themselves.

## (b) What freezing means

**One number, the interface, now 1.** The numbers there are become details of it that a module's maker need not think
of:

| Number | Where | When it goes up |
| --- | --- | --- |
| **Interface** | `describe` and each greeting, said by both sides; `docs/modules.md` | when something that was promised is taken away or changes its meaning. Never for something added |
| Form | `"susynth"` in `module.json` | when an older susynth must not take the module at all |
| `Wire` | the questions | only with the interface |
| `susynth-fx`, `-lang`, `-voices` | a helper's first line | a new *line*, or another layout of the memory |
| The kit | a Go version, `kit/v1.x` | as any Go package's |
| A module's own | `version` | its maker's to say |

**An older susynth with a newer module.** Today: refused, if a word in `module.json` is new; refused, if a greeting has
another number, as the first line is compared whole. The rest that is new is passed over: an ability, a field, a kind of
event. What it should be: the module is taken and does less, and it is refused only where the form says so, with the
words "needs a later susynth" and the least one that will do. For that, `module.json` gets `"needs"`: the interface it
needs.

**What is added has a word** (decided after a maker's reading of the pages). The number goes up for a break only, so it cannot say that something was added. susynth says
the words that it knows (`knows` in `describe`, `SUSYNTH_KNOWS` to a helper), and a module that cannot do without one says that in `needs-also`.

**A newer susynth with an older module.** It must play as it did. So susynth goes on speaking interface 1 when there is
a 2, for as long as is promised. I suggest two years, and never less than until the known modules have moved.

**How a field is added later:**

1. It is optional, and *not said* means exactly what it meant before.
2. Whoever does not know it can pass over it, and what results is less and never wrong. If it would be wrong (as
   with 1), it is a new kind of event or a new ability, which is passed over whole.
3. An unknown field, kind or ability is passed over in silence; an unknown *line* ends the talk. All three helpers alike. A new line is sent only
   to a helper that says it takes it: in `names`, or a language in `can`.
4. No field changes its meaning, and no name is used again.
5. It is in the docs with the susynth it came with, and in the frozen examples below.

**The kit in Go.** It cannot be taken by number today: `go get …@main` is the only way, since the program is past
2.0.0 and its address does not end in `/v2`. The kit imports nothing of the rest of susynth, and nothing from outside but
Go's own library (checked with `go list -deps`). So it could be a Go module of its own (`kit/go.mod`, tags `kit/v1.0.0`), with
the same import paths. The one thing to mind is that `go test ./...` at the top then passes it by, so CI has to run it too.
That can be done at any time. It comes after 2.1.0; until then a module names the commit of a release, as `docs/modules.md` says.

**The test that holds it.** Four parts, each of which would fail on a mistake that the others let by:

1. **Frozen lines.** `kit/testdata/interface-1/`: every question, answer, event, line and memory offset, as bytes,
   written once. A test reads each with today's code, and compares what today's code writes with it. A field that is
   added gets a new file; no file in the folder is ever changed, and a test holds the folder's sums.
2. **Frozen modules.** Two small modules built at the freeze and kept as files: a reader in WebAssembly and a helper that is all
   three, with a set and the events and sound it gave. Each susynth after it adds them and has to get the same. This
   is what finds a change of meaning, which the bytes do not.
3. **The other way.** A module that answers with an unknown field, kind, ability and `module.json` word in every place there is one:
   today's susynth has to take it and do the rest.
4. **The shape.** `plain_test.go` already walks every type that crosses. It is to write down each field, its name in JSON and its
   type, and to compare that with a list in the folder, so that a field that goes or is renamed fails by name.

The Glicol and Sonic Pi modules' last releases, run against each new susynth, are a fifth. It exists in part today: the tests
fetch the modules at pinned commits.

## (c) What is still Glicol's or Sonic Pi's own

**Glicol's:**

| Where | What |
| --- | --- |
| `internal/glicolvm`, `modengine` | the engine's calls, all `gl_…` |
| `lang.Conductor`, `Readied`, `Steps.Fresh` | how susynth changes a set in Glicol's engine: two sets in one code, engines side by side, code tried first |
| `lang.Expander` | JavaScript in a set |
| `lang.SiteWriter` | glicol.org |
| `lang.Sender` | "a part's node and the node's number" |
| `lang.DrumNames` | `Shown`, for Glicol's `@sp.` |
| `lang.NoteWriter`, `Stepper`, `GridCell`, `TakeKeeper` | a part is one line of steps, with `vel` and `len` lines beside it, and a take is written as one |
| `module.json` | sets are played with the module *named* `glicol`, whichever other claims `.glicol`; the cache folder is `susynth/glicol` |

**Sonic Pi's:**

| Where | What |
| --- | --- |
| `_slide` (`lang.Slide`) | the way it says that an option glides. It is fit to keep: it is written down, and any language can write it |
| `with_fx`, `control` as `effect`, `effect-end`, `change` | the same: general enough, and Tidal's and Csound's would fit |
| `kill` in a change (`kit/voicehelp/effects.go`) | an option named `kill` ends an effect at once. It is in no page. **To be written down, or to be a kind of its own** |
| `internal/modules/options.go`, `known.go` | the effects and their options, by name |
| an effect is made anew for each part | because of how a `live_loop` is a part. It is in `voices.md` |

**susynth's own, and a language has to live with it:** 64 parts sounding at once, 256 notes together, notes a quarter of a second ahead,
48,000 frames a second, comments as the place for a song's own lines.

## What was decided

| | |
| --- | --- |
| 1 | Yes. An option's text is written as a value of MIDI and OSC is: `type` and `text` |
| 2 | Yes |
| 3 | The engine, `conduct` and `expand` are not in version 1. An `engine` of any other module than Glicol's is refused in plain words |
| 4 | Yes. A language of notes in the sandbox is played, with the voices that susynth has. A `both` may have no effects |
| 5 | Yes, with `needs` |
| 6 | Yes, if it is under a day's work. If not it is kept out of version 1 in plain words: a language needs a comment to the line's end. **Kept out**: some 50 places in 25 files write or strip a comment, and there is no language to try them with. It would not be enough for ORCA, whose grid a line put in moves. Later it costs less than this page thought, as a module that has an end says a word for it (`needs-also`): an older susynth does not take it |
| 7 | Yes |
| 8 | Yes: all in small letters. What there is now is read in either case |
| 9, 10, 12 | Yes |
| 11 | Yes: the question |
| `kill` | Written down as it is |
| The memory | At least so many bytes, and those named above kept 0 |
| `came` | Whatever is in its answer is passed over |

- **Interface 1 is kept for two years** once there is a 2.
- **The kit becomes a Go module of its own** with the freeze, and CI runs its tests too.
- **All of it is in susynth 2.1.0** and in the two modules that go with it, as an older susynth stays as strict as it is for ever.
- **The trial comes before the release.** Somebody who has not read susynth writes a language for ORCA from the page alone.
