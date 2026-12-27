# How susynth would choose a set's language, with no restart

A design for the owner to decide on. Written on 25 December 2026 from susynth at `a05aa4a`. Of
the five steps the first three are built, and of the fourth what opening and playing a set need;
what differs from the design is said at the step. The owner decided on 26 December 2026, and the
answers are at the end.

## The short of it

- Today susynth asks the module named `glicol` for everything, once, as it starts. A second
  language can be added and checked, and its sets are not played.
- **A set's language would be the one that has its file's ending.** Nothing in the set has to
  say it, and no set changes.
- **A module added while susynth runs would be found when it is next needed**: a set opened, or
  run again after "no language for .rb files". Nothing watches the folder.
- The work is five steps. Each can be merged alone, leaves every sound as it is, and has a
  check that can fail.
- The first three are small and mostly moving code about. The fourth is where care is needed:
  it changes what plays while something is playing.
- It does not make Sonic Pi play. That needs notes to have a way in
  ([notes-engine.md](notes-engine.md)). It is what that work stands on.

## What a person would see

| They do | Now | Then |
| --- | --- | --- |
| open `song.glicol` | it opens | the same |
| open `song.rb` with no module for it | it is read as Glicol, and refused | it opens as text, and says which module to add |
| add that module in another window, and press Alt+Enter | nothing: susynth must be started again | it is read and plays |
| start susynth with no language | it says what to add, and stops | the same (decided by the owner) |
| start a new set with two languages added | — | it is in the language last used; `^O` with a name and an ending makes one in another |
| mix a set of one language into a set of another | — | refused, in one line: a set has one language, and the mix plays both as one code |
| take away a module that is playing | the sound goes on | the same |

A first line in the set that names its language was the other way thought of. The ending is
better: every language already says its endings (`Description.Extensions`), two modules that
claim one ending are already told apart, and a line would be a new rule in every language.

## Where the one language is now

| Where | How it is asked | How much |
| --- | --- | --- |
| `internal/chosen` | the module named `glicol`, once | the whole package |
| the sequencer | two values made as the program starts (`run`, `builtIn` in `internal/live/lang.go`) | 29 uses |
| the commands | one value (`language` in `cmd/susynth/lang.go`), and the runner in `bench` | 28 uses |
| the editor | `a.language()`, which can already be another: the tests use it | 2 uses of the one built in |
| files | `.glicol` written out in the code | 46 places in 14 files |
| engines | Glicol's own calls (`gl_init`, `gl_process` …) in `internal/glicolvm` | one file |

## The five steps

**1. A shelf of languages in place of one.** `internal/chosen` becomes a shelf: `For(ending)`
gives the runner for a file's ending, `All` the ones there are. A module is loaded when it is
first asked for, and kept. The commands ask for the language of the file they are given; those
given no file (`guide`, `compose`, `chords`) ask for the only one there is, or for one named with
`-lang`.
*Check:* two modules, Glicol and the kit's example language (`kit/example/knock`), are added.
`check` reads a set of each. Nothing changes with only Glicol there.
*Built* (`internal/chosen/shelf.go`). `For` gives the language, and that gives its reader and its
runner, since a language may have a reader and no engine, as the example has. A set whose ending
no language claims is read as Glicol, as before, until step 4. Without `-lang` the commands that
are given no file speak Glicol, not "the only one there is": susynth still does not start without
Glicol.

**2. The sequencer holds its language.** `run` and `builtIn` become a part of `live.Seq`.
*Check:* two sequencers in one test, each with its own language. The 76 sounds are the same.
*Built* (`internal/live/lang.go`). `NewIn` starts a sequencer in a language that is given it;
`New` starts one in the main language, as before, and the editor still calls that. What a set
lacks (`Missing`), its doubtful comments (`Doubts`) and its starter sets are asked with the
language they are asked in. *Found by the check, and left for step 4:* a set's tempo is taken from
its `bpm` comment alone. A tempo that the code itself sets (`lang.Reading`'s `Tempo`) reaches the
language's own engine and not the program's clock.

**3. Endings from the language.** The 46 places ask for the set's own ending, or for all the
endings there are where files are listed. `.glicolpack` stays as it is.
*Check:* the editor lists, opens, saves and packs a set of the example language. Each set and
pack that exists opens as before.
*Built* (`internal/chosen/endings.go`; the editor's part is `speak` in `internal/ui/lang.go`).
- **What the design did not see: two sets of one name.** `door.glicol` and `door.knock` would both
  have had `door.state` and `door.sound` beside them, and one's mix would have been put on the
  other. So a set of another language is called by its whole file name: `door.knock` in the lists
  and the settings, `door.knock.state` beside it. Glicol's sets and packs are called what they
  were.
- **It was not enough (#215, #216).** `door.knock.glicol` was called `door.knock` too, and was
  saved over it. Now no two files have one name: where what is left without `.glicol` could be
  another's file, the whole name is used. A test holds some two hundred names against each other. A
  set that is open is saved to its own file by that file, not by its name, and a language that was
  asked something stays until susynth is closed.
- The editor reads such a set with its own reader, loaded when the first is opened. Until step 4
  it does not play it: Alt+Enter, an export and the set list say so, and what plays goes on.
- The Sets page shows no count of parts for a set whose language is not the one in hand: it does
  not load a language to fill a list.
- A pack of a language that has not been added is not opened, and says so.
- What makes a set from something else (`import`) writes Glicol, as before.

**4. Opening a set of another language, and a module added meanwhile.** The sequencer already
changes its engine while it runs: a set that asks for Glicol 0.13.5 has new engines started
beside the playing ones, and then put in their place (`useVersion`). A change of language is the
same road with another runner. What plays stops, as it does there. The modules folder is looked
at again when a set has no language, or lacks an effect or a sample. A module that was not there
is then loaded; one that is loaded already is not looked at again until susynth is started.
*Check:* a set of each language in turn, twenty times, with the race detector on and the memory
measured: it must settle. A module added while susynth plays is used at the next Alt+Enter.
*Built, but for what is named last* (`internal/live/another.go`; the editor's part is `tongue` and
`speak` in `internal/ui/lang.go`).
- `RunIn` runs a set in a language that is said. The new language's engines are started beside what
  plays, **and take the set before anything stops**. So a mistake in the new set is marked, and the
  music goes on. A stop, or a run in the old language, before the new one is ready drops the change.
- Opening a set changes nothing that plays: running it does. In the set list one key does both.
- An empty set is in the language last used (`language` in the settings), if it is there still.
- A language added while its set is open is found when the set is run. Two languages are not mixed:
  the set list says so and leaves both as they were.
- The tempo that a set's code sets is the program's clock's too (step 2 had left this).
- The commands (`render`, `check`, `soak`) still play Glicol alone.
- *Not built:* a set whose ending no language has is still read as Glicol, and not opened as text
  with the module to add; effects and samples of a module added meanwhile still need a restart.

**5. Engines asked by neutral names.** The calls get names that are not Glicol's, written down
for module authors, with a test an author can run. **Glicol's old names must stay accepted**: its
engine files are held to their sums, and building them again could change the last bit of a
sample.
*Check:* a small engine written from the guide alone plays. Glicol's files are not built again,
and the 76 sounds are the same.

## What could go wrong

- **A module's files are hashed as they are looked at**: 36 MB, 24 ms for Glicol's. Looking
  "again when it is needed" must not mean at every key or every run. So: only when something is
  missing, and a module's kind and endings are read before its files are.
- **Memory.** Each language loaded holds its reader and its engines. One that no open set uses
  is closed when another is loaded.
- **Two susynths.** One may replace a module that the other plays. What is loaded goes on, and a
  file that is wanted later is held to the sums of the module as it is then. That is so already.
- **A set's memory** (mixer, plug-in sounds) goes by the names of its parts, not by its language,
  so nothing there changes. This was read in the code, not tried.

## What the owner decided

All as proposed, on 26 December 2026.

1. **The ending alone says the language.** I would say yes.
2. **What a new, empty set is in when there are several.** I would say the one last used.
3. **Opening a set of another language stops what plays.** I would say yes, for now: a way to
   mix two languages is two clocks and two mixers, and is a design of its own.
4. **When.** Steps 1 to 3 change nothing a person sees and can go in at any time after the
   release. Steps 4 and 5 are best done with a second real language in hand, so with Phase 4.

## Not looked into

How the plan's writer (`compose`) would choose among languages that can each write a set, beyond
`-lang`. What `susynth mcp` should tell an agent when there are several. Neither is needed until
a second language can write sets.
