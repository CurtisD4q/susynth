# The trial: two modules, from the pages alone

What came of it is in [trial-found.md](trial-found.md).

Interface 1 is given out with susynth 2.1.0 and is then kept. Before that, two who have not read susynth each write a module from the pages. **What is tried is the pages and the
interface, and not the makers.** Where they have to guess, or ask, the page is wrong.

| | A | B |
| --- | --- | --- |
| What | **ORCA**, a language of notes | **a small one**: a language of the maker's own, one voice, one effect |
| Why | its sets are grids of single letters, and it thinks in frames: unlike the two languages there are | all three helpers, and both pieces of shared memory, by hand |
| Written in | any language but Go | any language but Go and Python |
| Given | `docs/modules.md`, `docs/lines.md`, `docs/voices.md` | the same |

Not in Go, so that the pages are tried and not the kit; and not in Python for B, as a small module in Python was written by who wrote the page.

## Who

Each *maker* is an agent that has seen nothing of susynth: a session of its own, with no summary of another's, and an empty folder. The two do not see each other's work. The *keeper*, who has not written the pages, gives them what is
below, answers what they ask, and writes both down. The makers are not told what is in "What we expect to learn".

## What both are given

1. The program: the release candidate of susynth 2.1.0 as a person gets it, for Linux, and the README's part on how a person plays and mixes a set.
2. The pages in the table, as files.
3. The points 1 to 12 below that are theirs, as they stand, without the table of kinds of finding: they are to know what will be run.
4. The web, for ORCA itself and for the language they write in.

**Not given**: susynth's repository, its tests or its kit, `docs/design`, the source of any other module, or a word on how it could be done. The pages name files of susynth's source in places: opening one is
allowed, and is a finding.

Both keep a **diary**: each time they had to guess, to look outside the pages, or to try a thing out as no page said it, they write what they looked for, where, what they found, and how long it took.

## The task of A

> Write a module for susynth that plays sets in ORCA. A person adds it with `susynth modules add`, opens a set, hears it, changes it as it plays, and renders it. Take the operators that you need for the
> five sets below, and say in your README which you left out. You may set lines aside for comments above the grid. Use any language but Go to write it in.

The five sets, which the maker writes, each of 8 lines at least:

| | The set |
| --- | --- |
| 1 | a steady pulse of one note |
| 2 | two rhythms against each other, on two channels |
| 3 | a melody read out of the grid, that goes round |
| 4 | something by chance |
| 5 | a set of 40 lines by 80 columns, as people make |

**ORCA is somebody's work.** Before anything else the maker reads its licence in its own repository and records it: which it is, where it says so, and the commit. **If that is not plain, or does not allow what they mean to do, they stop there and say so.** They write
their own code from what the language is documented to do, and copy no code and no example set into the module.

## The task of B

> Write a module for susynth that is a language, its voice and an effect. The language is yours, as small as you like: a set has two parts at least, notes with a pitch, a level and a length, one option of a note that the voice goes by, and one that changes it as
> it sounds. The effect has an option that is a time, which a set gives in beats. Take any language but Go and Python. Use nothing of susynth's kit.

The maker writes three sets: one with the two parts, one with the change, one with the effect on a bus. **Their README says how loud the voice is at level 1**, as a peak in dB of full scale with every fader as it begins, **and by what rule a lower level is quieter**.

## What counts as passed

The keeper runs each of these, on a computer that has not had the module, and writes down what was seen. All are needed.

**For both**

1. `susynth modules add` takes it, and `modules check NAME SET` reads each set with no mistake.
2. `susynth check` says ok for each, and names the line of a mistake put in on purpose.
3. `susynth render` writes each, with sound in it, and **the same file twice**.
4. In the editor, over a minute: a set plays; something in it is changed and that is heard with the rest going on; it is stopped and played again.
5. With a section, a level in the mix and an effect of the Sonic Pi module asked for in susynth's own way (the keeper has that module on their computer; the makers are not given its source), the set still plays its notes, and is read again after it was saved and opened.
6. A set that is none of its language, an empty one, and one of 1 MB give a mistake or silence, and susynth goes on.
7. With the module taken away, the set is not lost, and susynth says what is missing.

**For A**

8. The notes are right: for sets 1 to 3 the keeper works out the first four seconds by hand from ORCA's documentation, before the maker is done, and `susynth events` gives those.
9. Set 4 is the same file twice as well: its chance is the set's own.

**For B**

10. A note's pitch, level and length are what the set says: measured in the file, the pitch to a hundredth of a semitone, the level to 0.5 dB of what the README says of it, the start and the length to 5 ms.
11. The change is heard at its moment, and the effect's time is right at 60 and at 120 beats a minute, to 5 ms.
12. Killed as it plays (`kill -9`, each of its processes in turn, **with a minute between**, as susynth lets one be that stops again and again), it is started again and heard again, and susynth does not stop.

**The pages were enough.** The trial is passed if no finding is of the first kind.

| Kind | What it is | What is done |
| --- | --- | --- |
| 1 | the interface cannot do it, or a page is wrong: it could be done only by reading susynth's source, by asking, or not at all | mended before 2.1.0, and that part is tried again by a maker who has not seen it |
| 2 | a page is silent or unclear, and the maker got there by trying | the page is mended before 2.1.0 |
| 3 | it cost time and nothing was wrong | written down, for later |

**Not a reason to fail**: an operator that was left out and is named, the look of the grid in the editor, how fast it was written, or code that is not pretty.

**How long.** Each maker stops after a day's work at the most. What is not done by then is a finding, of the first kind if a page stood in the way. A maker who stops at ORCA's licence is no finding: another language of a grid is then chosen by the coordinator.

## What the keeper writes

A page of its own, `docs/design/trial-found.md`: the commit of the candidate and of the pages, which languages the modules are written in, each point above with what was seen, the findings with their kinds and the
diaries' words, every question asked and what was answered, and what was changed for it.

The modules are the makers'. They go in no release of susynth's by this trial: that is a decision of its own.

## What we expect to learn

For the keeper, and not for the makers:

- whether a grid can live with lines that susynth writes, and what a person sees of it;
- whether `run`, `until`, `came` and `stop` can be done from their rules alone, by somebody who thinks in frames;
- whether "the same however it is asked" is understood without the kit's test for it;
- what a language of notes that says nothing of a voice sounds like, and whether that is a fair first impression;
- whether two pieces of shared memory, with their marks and wakes, can be done from two tables;
- whether three processes of one program are understood from the pages.
