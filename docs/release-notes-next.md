# susynth 2.0.2

> **If you come from 1.5.2 or older, read the notes of
> [2.0.0](https://github.com/CurtisD4q/susynth/releases/tag/v2.0.0) first:** susynth has no
> language in it since then, and plays nothing until you add the Glicol module.

A small release. It mends what a review of 2.0.1 found. **Every set sounds as it did in 2.0.1.**

## If you have 2.0.1

Install it over the one you have, in the way you installed that. Your modules, sets and settings
stay as they are, and the modules have no new versions: the Glicol module is 0.4.2 and the Sonic Pi
module 0.1.1, as with 2.0.1. If you come from 2.0.0, take those two as the notes of
[2.0.1](https://github.com/CurtisD4q/susynth/releases/tag/v2.0.1) say.

## What is better

- **A render that is stopped leaves nothing behind, in all of its writing.** The notes of 2.0.1
  said so, and it was not so for a mastered render (`-master`, or a set with a `// master` line).
  Such a render goes through its sound again to set its loudness, which takes as long again, and
  stopped then it left two hidden files beside the one it was to write, as large as the sound.
  The stop is now watched until the file is whole.
- **Hidden files that a render left are taken away.** A render that is ended with no time to clear
  up (`kill -9`, the computer turned off) still leaves `.export-…` and `.master-…` files. The next
  render into that folder takes away those that are an hour old and of no program that is
  running. That clears what 2.0.1 and older left, too.
- **Ctrl+C twice.** A second Ctrl+C ended the render in the moment the first took to clear up,
  and left the files. It now does so only where a render has not stopped three seconds on.
- **Quitting the editor while it exports** (Alt+X, then `^Q`) asks first. The export is then
  stopped and what it had written is taken away; it was left as a hidden file.
- **A render that an agent calls off** (MCP) is told to stop, and clears up. It was ended outright.
- **Long sounds that are no longer wanted are not read.** Run a set with long sounds, change which
  it plays and run it again: each run's sounds were read in turn, wanted or not, and the ones that
  were wanted came last. Sounds that were read and never played are let go when the playing is
  stopped.
- **The Sets page and Tab are quicker in a large sets folder.** Every file's language was looked up
  from the modules' files each time: 3,000 files took a tenth of a second, and take a fifth of
  that now.
- **A pack opened beside a set file that cannot be read says so.** It tried 998 other names and
  then said the folder had too many sets of that name.
- **A long preset name with letters such as é or ü** could be cut in the middle of a letter when a
  pack brought a preset of the same name as one of yours.
- **A sound file whose channels or rate change part-way is refused.** No WAV or FLAC does that; it
  is for formats added later.

## What could not be confirmed

- **macOS and Windows.** The program is built for both, and was not run on either. The effects
  are for Linux only.
- **Listening.** Nothing here changes a sound, and that sets sound the same is taken from comparing
  them, sample for sample. This version was not listened to for these notes.
- **Quitting the editor while it exports** was tried by its parts in tests, and not by hand in a
  terminal. An editor that is ended by `kill`, or whose terminal is closed, still leaves the
  export's hidden file, until a render takes it away.
- **A render called off by an agent** was tried with a stand-in for the render, and not with an
  agent.
