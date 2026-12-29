# susynth 2.1.0

**susynth plays Sonic Pi now, beside Glicol.** Open a file that ends in `.rb`, and it is played as a
Sonic Pi set: with tracks, a mix, effects, recording and export, as a Glicol set has them. The language is in the
[Sonic Pi module 0.2.0](https://github.com/CurtisD4q/susynth-sonicpi-module/releases/tag/v0.2.0), and it is for Linux only.

> **If you come from 1.5.2 or older, read the notes of
> [2.0.0](https://github.com/CurtisD4q/susynth/releases/tag/v2.0.0) first:** susynth has no
> language in it since then, and plays nothing until you add one.

## If you have 2.0.3

1. **Update susynth first**, in the way you installed it. Your sets, mixes, settings and modules stay as they are, and
   2.1.0 plays with the modules you have.
2. **Then the modules**, if you want what is new in them. susynth does not download them itself: get each file from its release,
   and type the lines in the folder where you put it.
   - [Sonic Pi 0.2.0](https://github.com/CurtisD4q/susynth-sonicpi-module/releases/tag/v0.2.0), for `.rb` sets, on Linux only: `tar xzf sonicpi-0.2.0.tar.gz`, then
     `susynth modules add -replace sonicpi`. It is a download of 63 MB, and takes about 90 MB once added and 79 MB more compiled for your computer.
   - [Glicol 0.6.0](https://github.com/CurtisD4q/susynth-glicol-module/releases/tag/v0.6.0): `tar xzf glicol-0.6.0.tar.gz`, then `susynth modules add -replace glicol`.
     **It has no samples any more** (`\808bd` and the rest), as nobody states a licence for them. A set that names one
     plays on, silent there, and `susynth check` counts it as a mistake. If your sets use them, read its notes first, or stay with 0.5.0, which works with 2.1.0 too.

Both modules' notes say which sounds have changed: 27 of the Sonic Pi module's 40 effects sound different from before, as they are now made as Sonic Pi makes them.

**The starter sets.** With Glicol 0.6.0, a starter set that you never changed is replaced by its new version, as the old
one played samples that are gone. One that you changed stays as it is. So does one that you mixed or gave a plug-in, and the new one is put
beside it, as `template-house-2.glicol`, say.

**To go back to 2.0.3**, put the older modules back first, while 2.1.0 is still there: download [Sonic Pi 0.1.1](https://github.com/CurtisD4q/susynth-sonicpi-module/releases/tag/v0.1.1) and
[Glicol 0.5.0](https://github.com/CurtisD4q/susynth-glicol-module/releases/tag/v0.5.0), unpack each, and type `susynth modules add -replace sonicpi` and
`susynth modules add -replace glicol`. 2.0.3 cannot use Sonic Pi 0.2.0 (it says `json: unknown field "voices"`), and sets with effects do not play there with it. Glicol 0.6.0
plays in 2.0.3, but not the sets that name its old samples.

## Sonic Pi sets

- **As in Sonic Pi 5.1:** a set that names no tempo starts at 120. One written for an older Sonic Pi wants `use_bpm 60` at its top.
- **Change a loop and run the set again:** the round that is playing ends as it was, and the new one follows, as in Sonic Pi.
  A loop that you take out ends at once.
- **Your own samples** play by their names, from susynth's samples folder. One that you add as a set plays is heard the next time you run it.
- **Some sounds are left out**, `:bd_haus` and `:loop_amen` among them, as their licence is not clear. They are silent, and that is said
  at the line. A file of your own by that name plays instead.
- **MIDI and OSC:** a set's notes go to the MIDI output that you choose in Settings. OSC is off until you turn on *OSC from sets* there, since a
  set from someone else could send commands to other programs on your computer.
- **`# bpm 90`** sets the tempo of a set whose code names none. Where the code names one, the code's is played. After a change of tempo as a set plays, its loops can stand between
  susynth's bars; stop and run the set to have them together again.
- **Not there yet:** `onset:`, `live_audio` and the rest of live input, a tempo of a section's own, and mixing one set into another (`Alt+i`). susynth says so where a
  set or you ask for them. Glicol sets have both of the last two.

What else differs from Sonic Pi is on [the language's page](https://github.com/CurtisD4q/susynth-sonicpi-module/blob/main/language/README.md).

## Also new

- **Every command takes a set of any language you have added**, and so do the set list and the editor, which opens
  with whichever language is there. A set whose language is missing is told which module plays it.
- **A song is packed in two ways:** one to go on with, which has its undo history, and one to share, which does not.
- **A plan's drums are the set's language's own.** In a Glicol set `kick` is Glicol's `bd`. For a word it has no drum for, a sample of yours by
  that name plays.

## What is mended

- **A script (`##…#`) that never ends held the whole editor** for ten seconds and more. Now it holds up nothing.
- **An export gives the same file each time** with many samples, long ones or slow disks, and names those there is no room for.
- **What goes wrong in a file of susynth's own no longer costs you your work.** A settings file with a mistake in it, or a mix that cannot
  be read, is kept beside the new one, and that is said.
- **A MIDI device that is not plugged in** when susynth starts stays chosen.
- **A song's first beat** was cut off now and then when it was started from silence.
- **A set saved on Windows**, or with characters nobody can see from a web page, is read by every command as the editor reads it.
- **A MIDI file or a score of so many seconds** no longer has a note in it that begins just as the time ends.
- **A slow disk no longer makes a gap in the sound while you record.** The recording is written beside the sound, and one that cannot keep up says where it is silent.
- **On a computer with a single processor** the sound could stop for a second now and then.
- **A terminal that is closed** ends held MIDI notes and keeps a recording whole.
- **An effects helper that hangs** is started again.

Your `.glicol` sets sound as they did in 2.0.3, with the modules that you had.

## If you write a module

**The interface between susynth and its modules is version 1, and is kept for two years at least.** A module can bring a language, voices, effects and samples, and
run in a sandbox or in a helper program, in any language you can write one in. Start at
[docs/modules.md](https://github.com/CurtisD4q/susynth/blob/v2.1.0/docs/modules.md).

## What could not be confirmed

- **macOS, Windows, and Linux on ARM64.** The program is built for them, and was not run on any. Sonic Pi sets and the effects
  are for Linux only.
- **Listening.** Sounds were compared with Sonic Pi's own designs, and the language with Sonic Pi's own code, by measuring. Nobody listened to
  this version for these notes.
- **Real MIDI instruments, sound cards and plug-ins** were not tried with it.
