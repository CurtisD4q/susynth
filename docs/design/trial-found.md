# The trial: what was found

What came of [the trial](trial.md): two makers, each with the pages and the program alone, on 29 December 2026.

| | A | B |
| --- | --- | --- |
| What | `orca`: sets in ORCA's notation, a language of notes | `sway`: a language of the maker's own, a voice (`reed`) and an effect (`bounce`) |
| Written in | C, with no library, 54 kB as WebAssembly | Rust, linked whole, 1.7 MB |
| How long | about 20 minutes | about half an hour |
| Read of susynth's source, kit or modules | nothing | nothing |
| Questions asked | none | none |

The candidate was built at `269d77b`, and the pages are of the same commit. ORCA is under the MIT licence (`LICENSE.md` at `223e45c`); the module has no code and no example of it. Both modules are trials: they are in no release, and nothing of them is in this repository.

**The keeper was to be somebody who has not written the pages**, and the first one had written most of them. So another, who had not, ran the points once more for both modules, by programs of their own: all twelve passed, but for A's point 4, which rests on the first
keeper's run. Which kind a finding is was judged by the first.

## The points

Run by the keeper with folders of their own, on the makers' modules as they were handed over: A's points on the candidate first, and all of both on the branch that has the mends below. Linux on x86-64, no sound card: what was played live is in the editor's own recording.

| Point | A | B |
| --- | --- | --- |
| 1 `add`, and `modules check` of each set | no mistake in five sets | no mistake in three |
| 2 `check` is ok, and names a mistake's line | line 7 of a set with a letter that is none, and of one with an operator that was left out | line 6, a misspelt option |
| 3 `render`, the same twice | the same bytes for each, with sound | the same; one set eight times |
| 4 the editor, for a minute | played, a note put two octaves up while the other channel kept its 0.375 s from note to note, stopped, played again | the tune put up an octave, the bass went on each second |
| 5 a section, a level, an effect of the Sonic Pi module, saved and opened again | the same 33 notes in 8 s, 4.4 dB quieter by the level 0.6, the effect heard; read again | the same notes; read again |
| 6 no set of its own, an empty one, 1 MB | a mistake at line 1; silence; a mistake at the line where the grid is too large | a mistake at line 1; silence; over 1 MB is refused by susynth, just under it plays |
| 7 the module taken away | the set is the same file; susynth names the ending and the module (after the mend) | the same |
| 8 the notes by hand | sets 1 to 3: 8, 19 and 16 notes in four seconds, each at its frame and pitch | |
| 9 the set by chance, twice | the same file | |
| 10 pitch, level, length | | within 0.0001 semitones, 0.001 dB, and 0.3 ms |
| 11 the change, the effect's time | | at its moment within 3 ms, the glide within 0.001 semitones of a line; the effect back after 500 ms at 60 beats a minute, 250 ms at 120 |
| 12 `kill -9` of each process, 66 s apart | | each started again, and susynth did not stop. A note may be lost as the voices are killed (one was in one of two runs), and all later ones are on their second |

For 8, a beat is 4 frames and C of octave 3 is note 60: ORCA's documents say neither, and those are the maker's choices.

## The findings

The kinds are the trial's: 1, it could not be done, or only by asking or reading the source; 2, a page is silent or unclear and the maker got there by trying; 3, it cost time and nothing was wrong.

| | Finding, in the diaries' words where they are quoted | From | Kind | What was done |
| --- | --- | --- | --- | --- |
| 1 | Slips in susynth's own lines go unsaid: "check ends with ok", and the set "renders as SILENCE, by the section that names nobody" | A, B | 1 | susynth says them itself, for every language of notes; so too the lines that do nothing for one. The page lists which reach it |
| 2 | "`// time 3/4` makes a set at 120 play at 160" | A | 1 | mended: a language of notes gets the tempo that is written |
| 3 | A section's tempo: "nobody says a word". `tempo` in `run` is "for a set that says none": "the page has it the wrong way round" | A, B | 1 | the page says which tempo is given, and `check` that a section's does nothing for a language of notes |
| 4 | "asked for what plays until 0.45999999999999996, it gives it until 0.46": renders failed now and then, and "some wrote a file all the same" | B | 1 | what is within half a frame is taken; a render that fails at its very end leaves no file; the page says 64-bit floats, and where rounding loses a note |
| 5 | "my set began from its first note again"; "my bass came 0.41 s off its beat": what `at` above 0 in a first `run` means | A, B | 2 | the page says it, for each case; the message no longer says that the set begins anew |
| 6 | "The three folders do not hold everything: another's unsaved set was offered to me" | A, B | 2 | copies of unsaved work go into `SUSYNTH_DATA` where it is set |
| 7 | The set on the command line "waits behind" the question about unsaved work, and the row says that its language takes a moment | B | 2 | the row says what is waited for |
| 8 | With the module away nothing says "that *.orca* is what is missing" | A, B | 2 | the ending and the module that had it are named |
| 9 | "on the next bar", and `at` was no bar line | A, B | 2 | the page says who waits; the editor says that the parts take a change up |
| 10 | What the other words of `can` are, "and what each lets a person do, is in no page" | A | 2 | a table |
| 11 | When to use `read`, `run` or `mistakes` | A, B | 2 | the page says it |
| 12 | What `until` of the voices is while a note sounds | B | 2 | the page says it |
| 13 | "all effects there are" had 40 of a module that is not added | B | 2 | a language of notes is given those there are |
| 14 | `check` shows the first mistake alone | B | 2 | "(and 2 more)" |
| 15 | Whether parts may share lines; what a part that `read` did not name does; how large a set may be | A, B | 2 | on the page |
| 16 | How a reader is built without Go | A | 3 | an example, tried |
| 17 | Where to begin with a voice of one's own: "I read it twice" | B | 3 | a table at the start of the page |
| 18 | The log speaks of SFZ in a set that has none | A | 3 | mended |

Looking into 18, the keeper found what neither maker had: with susynth's own tone the **first note of each pitch was not heard** as a set was played live. That is mended too.

## The third maker

Findings 1 to 4 are of the first kind, so those parts were tried again by a maker who had seen nothing of this, with the pages and the program as they were after the mends (`8d6a0bf`). C wrote `tread`, a small language of notes, in C, as a reader alone, in about 15 minutes, and
asked nothing. Before running them, C wrote down from the pages at which tempo each of five sets plays (its own, susynth's, both, a section's, none) and what `check` says of each, slips and 3/4 among them. **All of it came as written.** The notes of four sets in their first eight
seconds were where C had worked them out.

What C found:

| | Finding | Kind | What was done |
| --- | --- | --- | --- |
| 19 | After a change of tempo a copy that is started anew cannot know where the bars are: "I found no way to mend that from the reader's side" (0.13 s and 1.28 s off) | 1 | `run` has `beat`, with a worked example |
| 20 | "on the next bar" was still said of a run | 2 | mended |
| 21 | `at` is not "the furthest that you were asked for": 15.94, where 16.18 had been | 2 | the page says what it is |
| 22 | The two pages were not of one mind about `check`'s status | 2 | the page says which is which |
| 23 | `add` "runs nothing", and compiled a reader; the version in the example of `modules check` | 2 | the page says what it does |
| 24 | What the first number of `events` is, and that it has the notes of a part that a section leaves out: "for a minute I thought that sections did not work" | 2 | on both pages |
| 25 | What a part may be called, and how many there may be | 2 | on the page |
| 26 | A socket in `/tmp` | 3 | the README has it in its table |
| 27 | "did not answer in time" of a reader that had trapped | 3 | it says that it stopped, and why |

## Is it passed?

The twelve points are, and findings 1 to 4 are answered by one who had not seen them. Finding 19 is one of the first kind that came of the third trial. It is one field, so C was given the page as it was then, and put it in from its words alone: right the first time, in five
minutes. After a change from 113 to 90 a copy that is started again is on susynth's bars, where it had been 1.28 s off. Two things C had to settle alone, and the page has them now: that `afresh` starts the parts at `at` whatever `beat` is, and that beat 0 stays where it is while the tempo has not moved.
