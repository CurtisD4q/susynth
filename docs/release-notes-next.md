# susynth 2.0.3

> **If you come from 1.5.2 or older, read the notes of
> [2.0.0](https://github.com/CurtisD4q/susynth/releases/tag/v2.0.0) first:** susynth has no
> language in it since then, and plays nothing until you add the Glicol module.

**If you have 2.0.2, take this one.** It mends a fault that 2.0.2 brought, and that can delete
files of yours. Every set sounds as it did in 2.0.2.

## The fault in 2.0.2

2.0.2 clears away the hidden files that a render left behind when it was killed. It took any file
in the folder it rendered into for one of them, if its name began with `.export-` or `.master-`
and it was an hour old: a file of your own called `.master-key` or `.export-list.txt` was deleted
by the next render or export there, and nothing said so. Where the folder's name had `[`, `]`, `?`
or `*` in it, the files could be taken out of another folder beside it, whose name fitted.

**What to do.** If you keep files with such names where you render or export, look whether they
are still there. susynth has no copy of them. 2.0.0 and 2.0.1 do not have the fault.

**What is mended.** Only a file with a name that susynth itself gives, whole, is cleared away
(`.export-NUMBER-LETTERS.wav`, `.flac` or `.mp3`, `.export-NUMBER.wav`, and `.master-NUMBER.f32`
with or without a second number), and the folder is read as it is named.

## If you have 2.0.2

Install it over the one you have, in the way you installed that. Your modules, sets and settings
stay as they are, and the modules have no new versions: the Glicol module is 0.4.2 and the Sonic Pi
module 0.1.1.

## Also in it

- **A module's memory grows in place** (Linux and macOS). It is for languages to come, and Glicol
  plays as it did.
- **For people who write a language for susynth:** the kit has what a language that gives notes,
  and makes no sound itself, will be asked, with a small example (`kit/example/rounds`) and tests
  such a language must pass (`langtest.CheckNotes`). susynth does not play such a language yet.

## What could not be confirmed

- **macOS and Windows.** The program is built for both, and was not run on either. The effects
  are for Linux only.
- **Listening.** Nothing here changes a sound, and that sets sound the same is taken from comparing
  them, sample for sample. This version was not listened to for these notes.
