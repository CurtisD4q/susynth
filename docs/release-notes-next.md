# susynth 2.0.1

> **If you come from 1.5.2 or older, read the notes of
> [2.0.0](https://github.com/CurtisD4q/susynth/releases/tag/v2.0.0) first:** susynth has no
> language in it since then, and plays nothing until you add the Glicol module.

A small release. It mends faults, and holds files from other people to closer limits. **Every
set sounds as it did in 2.0.0.**

## If you have 2.0.0

Install it over the one you have, in the way you installed that. Your modules, sets and settings
stay as they are. Two modules have new versions too, each worth taking:

| Module | New version | What is new |
|---|---|---|
| [Glicol](https://github.com/CurtisD4q/susynth-glicol-module/releases) | 0.4.2 | The keys wait far less at Alt+Enter in a long song; faults in mixing one set into another are mended; a section begins with its own chord; limits |
| [Sonic Pi effects](https://github.com/CurtisD4q/susynth-sonicpi-module/releases) | 0.1.1 | Limits for effects |

Download each module's archive, and put it in the old one's place:

```
tar xzf glicol-0.4.2.tar.gz
susynth modules add -replace glicol
tar xzf sonicpi-0.1.1.tar.gz
susynth modules add -replace sonicpi
susynth modules
```

The last line should say 0.4.2 and 0.1.1. If susynth is open, close it and start it again.
susynth 2.0.1 plays with the older versions as well.

## What is better

- **Long songs are ready much sooner**, with the Glicol module 0.4.2. In a song of 48 sections and
  28 chains the keys waited 30 seconds after Alt+Enter, and wait about one now.
- **Sounds load with less memory.** A long sound, or one at a high rate or of many channels,
  took several times the memory it needed while it loaded. Some that were refused for that
  now load.
- **A long sound no longer holds the keys up.** It is read while what plays plays on, and the set
  starts when it is there. Sounds too long to play together are refused in words.
- **Opening another set asks before it drops unsaved changes.** `^O` and Enter on the Sets page
  did not ask, and the changes were lost. `^S` with the name of another set asks before it writes
  over that one.
- **Dropouts are no longer counted for ever.** After a set had been too big for a moment, the count
  went on rising for as long as susynth was open, though the sound was whole.
- **An effect plug-in started afresh works again** (`x` on the Plug-ins page). It was refused as
  an instrument.
- **A song's last moves no longer fall on the set after it.** A song that ends with a fade could
  silence the next set, minutes later. When a set is mixed into another, the moves of the one that
  goes out stop where they are.
- **Dropouts are not put down to the set where other programs had the processor.** It was told
  that it was too much to play.
- **A pack sounds as it was packed**, where you have files of your own by the same names. A preset
  of yours could play in place of the song's.
- **A section begins with its own chord.** Two faults could give its first notes the chord of the
  section before. With `// humanise`, a first note could be played early, and the first notes of
  the song could be missing: mended in the Glicol module 0.4.2. And where a section has a tempo of
  its own, a plug-in, a sampled instrument or the voice was given both chords, and held both.
- **A song whose sections are written by its JavaScript is rendered whole.** It stopped after 30
  seconds.
- **A render that is stopped leaves nothing behind**: with Ctrl+C, by `kill`, or by closing its
  terminal, and for an MP3 also while ffmpeg makes it. It left a large hidden file beside the one
  it was to write. If you have stopped renders before, look for files named `.export-…` there.
- **A set is saved where it came from.** A set opened from a folder of its own, or a file with no
  `.glicol` ending, could be saved over a set of the same name in the sets folder.
- **`susynth hear` lists noise** among the parts of a section.
- **An effect that is not there is said again** when you write its line again, and is found if you
  have added it since.
- **An effect that could not be made says why**, with the Sonic Pi module 0.1.1. The effects of
  a set may hold 1 GB of memory together, and the songs tried hold 20 MB or less. What does not
  fit is left out, and the rest plays on.
- **Effects of chains you have taken away no longer pile up in memory.** They did for every new
  name used in a session. A chain you bring back still goes on with its echo, unless more than 16
  others have gone since.

## Limits for files from other people

Each is far over what music needs, and a file past one is refused with a word on why:

- **Sounds** are read up to the longest that susynth can hold, and no further.
- **SFZ instruments** may have 16 MB of text and 10,000 `#define` names, and there is a most for
  their regions and for what the regions share.
- **A pipe under a set's or a score's name** is refused. The shell's own are read as before:
  `susynth check <(…)` and `/dev/stdin`.
- **`susynth modules check NAME SET`** holds its set to the same size as the other commands.
- **`-json`** writes control characters as `\u` and a number. A program that reads it gets the
  same text.

## For other languages

Only Glicol can be played, and with only Glicol added nothing here is seen. For someone who
makes a language module ([docs/modules.md](https://github.com/CurtisD4q/susynth/blob/main/docs/modules.md)):

- **The editor opens, saves and packs sets of any language you have added**, each under its own
  ending. It reads them, and does not play them yet.
- **`susynth check`** reads each set in the language of its ending.
- **`guide`, `chords` and `compose`** take `-lang NAME`.

## What could not be confirmed

- **macOS and Windows.** The program is built for both, and was not run on either. The effects
  are for Linux only.
- **Listening.** That sets sound the same is taken from comparing them, sample for sample. This
  version was not listened to for these notes.
- **A second language's own engine.** The part for other languages was tried with a small test
  language, which can be read and not played.
