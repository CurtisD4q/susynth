# The trial: ORCA, from the pages alone

Interface 1 is given out with susynth 2.1.0 and is then kept. Before that, somebody who has not read susynth writes a module from the pages. **What is tried is the pages and the
interface, and not the maker.** Where they have to guess, or ask, the page is wrong.

ORCA is taken since it is unlike the two languages there are: its sets are grids of single letters, and it thinks in frames.

## Who

One agent (the *maker*) that has seen nothing of susynth: a session of its own, with no summary of another's, and an empty folder. The *keeper*, who has not written the pages, gives it what is below, answers
what it asks, and writes both down. The maker is not told what is in "What we expect to learn".

## What the maker is given

1. The program: the release candidate of susynth 2.1.0 as a person gets it, for Linux.
2. The pages, as files: `docs/modules.md`, `docs/lines.md`, `docs/voices.md`, `kit/README.md`, and the README's part on how a person plays and mixes a set.
3. The kit, **as `go get` brings it** by the commit of the candidate, if they choose Go. They may look in what they were given that way, and are to write down each time a page
   sent them there, or did not say enough: that is a finding.
4. The web, for ORCA itself.
5. The task, in these words:

   > Write a module for susynth that plays sets in ORCA, a language of notes. A person adds it with `susynth modules add`, opens a set, hears it, changes it as it plays, and renders it. Take the
   > operators that you need for the five sets below, and say in your README which you left out. Use any language to write it in. Keep a diary: each time you had to guess, to look
   > in code, or to try a thing out as no page said it, write what you looked for, where, and how long it took.

**Not given**: susynth's repository or its tests, `docs/design`, the other modules' source, or a word on how it could be done. `docs/modules.md` names files of susynth's source: following one is allowed and is a
finding too.

**ORCA is somebody's work.** The maker finds and records its licence before anything else, writes its own code from what the language is documented to do, and copies no code and no
example set into the module. If the licence does not allow what they mean to do, they stop and say so.

## What is asked of the module

Five sets, which the maker writes, each of 8 lines at least:

| | The set |
| --- | --- |
| 1 | a steady pulse of one note |
| 2 | two rhythms against each other, on two channels |
| 3 | a melody read out of the grid, that goes round |
| 4 | something by chance |
| 5 | a set of 40 lines by 80 columns, as people make |

The pages say that a set's comments run to the end of their line, and that susynth writes lines of its own into a set (a song's sections, the mix). How ORCA's grid lives with that is the
maker's to decide and to describe.

## What counts as passed

The keeper runs each of these, on a computer that has not had the module, and writes down what was seen.

**A. It works.** All are needed.

1. `susynth modules add` takes it, and `modules check NAME SET` reads each of the five sets with no mistake.
2. `susynth check` says ok for each, and names the line of a mistake put in on purpose.
3. `susynth render` writes each, with sound in it, and **the same file twice**. Set 4 too: its chance is the set's own.
4. The notes are right: for sets 1 to 3 the keeper works out the first four seconds by hand from ORCA's documentation, before the maker is done, and `susynth events` gives those.
5. In the editor, over a minute: a set plays; a letter is changed and the change is heard with the rest going on; it is stopped and played again.
6. With a section, a level in the mix and an effect asked for in susynth's own way, the set still plays its notes, and is read again after it was saved and opened.
7. A set that is not ORCA at all, an empty one, and one of 1 MB give a mistake or silence, and susynth goes on.
8. With the module taken away, the set is not lost, and susynth says what is missing.

**B. The pages were enough.** The trial is passed if no finding is of the first kind.

| Kind | What it is | What is done |
| --- | --- | --- |
| 1 | the interface cannot do it, or a page is wrong: it could be done only by reading susynth's source, by asking, or not at all | mended before 2.1.0, and that part is tried again by a maker who has not seen it |
| 2 | a page is silent or unclear, and the maker got there by trying | the page is mended before 2.1.0 |
| 3 | it cost time and nothing was wrong | written down, for later |

**Not a reason to fail**: an operator that was left out and is named, the look of the grid in the editor, how fast it was written, or code that is not pretty.

**How long.** The maker stops after a day's work at the most. What is not done by then is a finding, of the first kind if a page stood in the way.

## What the keeper writes

A page of its own, `docs/design/trial-orca-found.md`: the commit of the candidate and of the pages, which language the module is written in, each of A with what was seen, the findings with their kinds and the
diary's words, every question asked and what was answered, and what was changed for it.

The module itself is the maker's. It goes in no release of susynth's by this trial: that is a decision of its own.

## What we expect to learn

For the keeper, and not for the maker:

- whether a grid can live with lines that susynth writes, and what a person sees of it;
- whether `run`, `until`, `came` and `stop` can be done from their rules alone, by somebody who thinks in frames;
- whether "the same however it is asked" is understood without the kit's test for it;
- what a language of notes that says nothing of a voice sounds like, and whether that is a fair first impression;
- whether `lines.md` is enough without the kit. If the maker takes Go, this is not learnt, and the lines are to be tried by another: a small module in Python was, by who wrote the page.
