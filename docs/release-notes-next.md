# susynth 2.0.0

> **If you update, add the Glicol module, or the sets you have will not play.**
>
> Up to 1.5.2, Glicol was inside the program. It no longer is: susynth comes with no language,
> and plays nothing until you add one. These two commands bring Glicol back, once and for all:
>
> ```
> git clone https://github.com/CurtisD4q/susynth-glicol-module
> susynth modules add susynth-glicol-module
> ```
>
> Your sets stay where they are, nothing in them has to change, and they sound as they did. A
> set that uses an effect (`// keys through reverb`) needs a second module too: section 3.

This is what has changed since 1.5.2. The last section lists what could not be confirmed.

## The short of it

1. **susynth comes with no language.** You add Glicol, once. Until you do, no set plays and the
   editor does not open: susynth says what to type.
2. **The program is now called `susynth`.** It was `susynth-glicol`.
3. **The effects are a second module**, which you add if your sets use them.
4. **The licence is now Apache 2.0.** It was MIT.
5. **No set sounds different.** Every set that played before plays the same, sample for
   sample, once the modules are added. Two faults in playing live are mended (section 7).

Most of the other changes are inside the program and are not seen: it has been taken apart
so that a language, its effects and its samples can each be added and taken away.

## 1. The name

| | Before (up to 1.5.2) | Now |
|---|---|---|
| The command | `susynth-glicol` | `susynth` |
| Its helper for plug-ins | `susynth-glicol-plughost` | `susynth-plughost` |
| The manual | `man susynth-glicol` | `man susynth` |
| The repository | `CurtisD4q/susynth-glicol` | `CurtisD4q/susynth` |
| Settings folder | `~/.config/susynth-glicol` | `~/.config/susynth` |
| Sets, recordings, samples, presets, modules | `~/.local/share/susynth-glicol` | `~/.local/share/susynth` |
| Environment variables | `SUSYNTH_GLICOL_DATA`, `_CONFIG`, `_CACHE` | `SUSYNTH_DATA`, `SUSYNTH_CONFIG`, `SUSYNTH_CACHE` |

The file ending `.glicol` is the same: it is the language's, not the program's.

**What you have to change yourself:** anything that runs the program by its old name. A
script, a shell alias, a desktop launcher, or an AI agent's settings that start
`susynth-glicol mcp` must say `susynth`.

**The old address now leads somewhere else.** `github.com/CurtisD4q/susynth-glicol` is now
the address of the Glicol module, which is not the program. An install command or a link
that uses the old address does not reach susynth.

## 2. Where your folders and settings went

**They are moved for you, once.** The first time the new susynth looks for its settings
folder or its data folder, and finds one under the old name and none under the new, it
renames the old folder to the new name. Your sets, recordings, samples, presets and
settings are then where susynth looks for them, with nothing else changed in them.

- If a folder with the new name is there already, the old one is left alone and is not
  read. Nothing is merged.
- If the old folder cannot be renamed, susynth uses it where it is.
- `SUSYNTH_GLICOL_DATA`, `SUSYNTH_GLICOL_CONFIG` and `SUSYNTH_GLICOL_CACHE` are still read
  when the new names are not set.

**Three things are left behind under the old name**, and nothing removes them:

- the old program and its helper, `susynth-glicol` and `susynth-glicol-plughost`, where
  they were installed. Remove them with `rm`: `install.sh` says the command. (The old
  program's own `uninstall` no longer finds them, since its list of files moved with yours);
- the old manual page;
- the old cache folder (`~/.cache/susynth-glicol`), about 40 MB. It can be deleted. The new
  susynth compiles Glicol's engine once more, into `~/.cache/susynth`.

## 3. The modules, and how to add them

A module is a folder that you add to susynth and can take away again. There are two:

| To play | You need | It was |
|---|---|---|
| any `.glicol` set at all | the Glicol module: the language, its engine and its 54 samples | inside the program |
| a set with an effect in a comment line, `// keys through reverb`, or a bus on one | the Sonic Pi module as well: 40 effects | inside the program |

**With no language added**, the editor and every command that takes a set stop with this, and
exit with 1:

```
susynth has no language yet, so it cannot play a set. Each live-coding language is a module that you add.

For .glicol sets:

  git clone https://github.com/CurtisD4q/susynth-glicol-module
  susynth modules add susynth-glicol-module

Then start susynth again. susynth modules lists what else can be added.
```

Installing or updating ends with the same words. What needs no language still runs:
`susynth modules`, `plugins`, `samples`, `instruments`, `devices`, `guide` and `version`.

**A set that asks for an effect is not played without the Sonic Pi module.** susynth does not
play it without the effect, since it would not sound as it was written. It says which effect,
on which line, and which module to add.

**Add the Glicol module.** It is a folder of files, about 36 MB (a download of about 14 MB), and nothing in it has to be
built:

```
git clone https://github.com/CurtisD4q/susynth-glicol-module
susynth modules add susynth-glicol-module
```

susynth needs version 0.4.0 of it or newer. If you added an older one, for its samples, get
the new one and add it with `susynth modules add -replace`.

**Add the Sonic Pi module**, if your sets use effects. It is for Linux only. Download the
`sonicpi-…tar.gz` of [its latest release](https://github.com/CurtisD4q/susynth-sonicpi-module/releases/latest),
and where you put it:

```
tar xzf sonicpi-*.tar.gz
susynth modules add sonicpi
```

**See what is there:**

```
susynth modules                  # what you have added, its files checked
susynth modules check sonicpi    # its 40 effects, by name
```

After `add`, what you cloned or downloaded can be deleted. `susynth modules remove NAME` takes a
module away, and `susynth modules folder` says where they are kept. Modules are each person's
own: where susynth is installed for everyone, each person adds them.

**What to know before you add them:**

- **The Glicol module** is run shut in a sandbox inside susynth, with no files and no network.
- **The Sonic Pi module holds a program**, which susynth starts beside itself the first time a
  set asks for an effect. That program is not shut in: it runs with your rights on your
  computer. `add` tells you so.
- susynth downloads no module itself, and checks each file of a module against the SHA-256
  the module gives for it. That shows a file is the one the module names; it does not show
  who made the module.

## 4. The licence

susynth is now under the **Apache License 2.0**, copyright Curtis D4Q. Up to 1.5.2 it was one
program with everything inside it, released under MIT. What is our own in those versions stays
under MIT; what came from others, such as the effects ported from Sonic Pi's, is under its own
licence. From this release susynth is modular: the language, the effects and the samples are each
in a module, with a licence of its own, that you add or take away. `LICENSES.md` lists what in the repository is under another licence, and
where it is. One such thing is in the program: the table of figures its singer's vowels are made
with. It is copied from Sonic Pi, and is under the Eclipse Public License 2.0.

Each module has its own licence:

- **The Glicol module** is MIT, as Glicol is. The licence of Glicol's samples is not stated by
  those who made them; the module's README says so.
- **The Sonic Pi module** is GPL-3.0, because its filters follow SuperCollider's.

## 5. What no longer works as it did

- **Nothing plays on a fresh install, or after an update,** until the Glicol module is added
  (section 3). A script that runs `susynth render` or `check`, and an AI agent that uses
  susynth, need it too.
- **A set with an effect does not play** until the Sonic Pi module is added.
- **Songs made from a plan need the Sonic Pi module too** (`susynth compose` and `part`, and an AI
  agent that uses them), since most of the sounds a plan can name are made with effects. Without
  it nothing is written, and what to add is said.
- **The editor opens a little later:** in about a third of a second, where it took a fiftieth, as
  it reads the language from its module. The very first command takes a few seconds, while the
  module is compiled; that is kept, in about 40 MB of `~/.cache/susynth` (a set with JavaScript
  in it adds about 75 MB, once).
- **Installing on a machine with no internet** now takes two things: the program and a copy of
  the Glicol module's folder.
- **Effects work on Linux only.** The Sonic Pi module has a helper program for Linux
  (amd64 and arm64) and for nothing else. On macOS and Windows, a set that uses one of
  the 40 effects is refused, where 1.5.2 played or rendered it.
- **`SUSYNTH_GLICOL_PLUGIN_PATH_ONLY` is no longer read.** Its new name is
  `SUSYNTH_PLUGIN_PATH_ONLY`, and unlike the three folder variables the old name is not
  read in its place.
- **The one-command install** (`curl … install.sh | sh`) has to come from the new address,
  `CurtisD4q/susynth`. It installs this release or a newer one, and not 1.5.2 or older, whose
  downloads have the old name.
- **Go code that imported the program's packages** must use the new address,
  `github.com/CurtisD4q/susynth`.

## 6. What is new

- **`susynth modules`**: lists the modules you have added, each checked; `add`, `remove`,
  `check NAME` and `folder` beside it.
- **`docs/modules.md`**: a guide to making a module.
- **`kit/`**: the packages a language in a repository of its own is built with. They are
  public, and can still change.
- **What goes wrong is said.** An effects module that will not start, an effect that stops
  answering, and one that gives broken sound are each named. A set that needs a module that
  cannot be used is refused, with the line; a render in which an effect stopped says so and
  exits with 1.
- **A render that fails leaves the file that was there.** Before, a full disk, or a set with a
  mistake in it, lost the last good render of the song. A render over an old file now needs
  room on the disk for both.
- **susynth starts when its cache cannot be used**, on a full disk say, or with a damaged file
  in it. `susynth warm` says when it could not keep the language compiled, and why.
- **A set too big for the computer is told so rightly.** susynth says how much it needs at that
  moment, and no longer blames the system for it.
- **A recording cut off by a full disk is a whole file** up to there; if nothing fitted, no empty
  file is left. A theme chosen with `Alt+t` is saved at once, and susynth says so if it cannot be.
- **A recording longer than about 4 hours is whole in other programs.** Its header counted round
  and began again, so that five hours looked like 51 minutes. ffmpeg now reads all of it; a program
  that goes strictly by the header reads the first 4 hours 8 minutes. The sound was always all in
  the file.
- **A module can be replaced or taken away while a set plays.** The sound goes on, and susynth says
  that the old one plays until you close it.
- **What was compiled for a module you have replaced or removed is deleted** from the cache, and a
  damaged file there is made again.
- **A module that is being replaced is not lost if that goes wrong**: on a full disk, by Ctrl+C or
  if susynth is killed. The one you had stays, or is put back at the next start.
- **Two susynths can be open at once without undoing each other's work.** Before, two recordings
  begun in the same second were written into one file; the second `^S` of a set threw away the mix
  the first had saved; and closing one put back the settings changed in the other. The same instrument
  or sample pack can be installed from both: one waits for the other, where files could be missing.
- **Settings says why OSC in is off** when another program has its port.
- **A misspelt effect is told of.** `// keys through revrb` passed `check` with a plain "ok". It is
  now a warning, with the nearest name (did you mean `reverb`?), in `check`, `render` and the
  editor. The editor also shows on the message row what a run warns of; before, only the log did.
- **Other mistakes in comment lines are told of too**, as warnings: an option an effect does not
  have, a time signature that is not one, `// NAME pan`, a misspelt scale, and a move to a mix that
  was never kept. The sets play as before. A warning from `render` says its line.
- **A set that is mixed out keeps playing as it did:** at its level, in its section's key, its notes
  as loud and as long as they were, and from where it was in its chords. As the next set came in it
  could get far louder at once, fall back to the pitch it is written in, and bring in chains its
  section left out. A mix always comes in on a bar line. If the next set has a mistake in it, the one
  playing is left as it was. Two things are left: a loop written longer than a bar (`speed 0.5`)
  begins again from its top as its set is mixed out, and a set that uses `mix ~t..` cannot be mixed out.
- **A chain added while a set plays has the levels and lengths (`vel`, `len`) the set gives it.**
  Before, it played every note at full level until the set was started again.
- **What you type at a question is always seen.** In a narrow terminal, or one as wide as 150, the
  questions for swing, exporting and a few more hid it.
- **Why a file could not be saved can be read.** The reason was often pushed off the end of the
  message row by the file's path.
- **`susynth find` works with the TR-808 library installed.** It stopped with a crash on a sound as
  short as a rim shot.
- **A long refusal is shown whole** under the code, and not cut at the edge.
- **The screen keeps up.** While a set plays it is drawn as often as Settings says (60 times a
  second unless you change it); before, it was ten. A key shows at once, where it could take a
  tenth of a second. In a very long set (11 KB) a key takes about a hundredth of a second while it
  plays, and now and then a tenth. This is on Linux, and takes somewhat more of the processor: choose 30 or
  15 in Settings for less.
- **On a full disk, unsaved work is not said to be kept.** Quitting offered "Keep for later"
  when no copy could be written, and the work was lost. It now says so, and stays.

**Files from other people are held to limits**, each far over what songs have. A set, a pack, an
SFZ instrument, a sample, a score or a MIDI file that asks for more is refused with a word on
why, and does not fill the memory or stall the editor
([docs/design/untrusted-files.md](https://github.com/CurtisD4q/susynth/blob/main/docs/design/untrusted-files.md) has each). Of these a person may
notice:

- **A sample fetched from the web never replaces a file of yours.** Where each came from is in
  `fetched.json`, in the data folder, and no longer in a `.url` file beside it. Samples fetched
  before this update count as your own: they play as they did, and are not replaced. If a set
  asks for that name from another address, it plays the one you have and says so.
- **The question about a site says how many samples a set asks for.** Up to 500 samples or 1 GB
  are fetched before susynth is started again.
- **Opening a pack says which sample names now play another sound**, in your other sets too.
- **What the commands print is plain text:** a set cannot change the terminal's title or colours
  through `susynth check` or `render`.

## 7. What has not changed

- The sound of every set: the 76 sounds susynth's tests hold are the same, with Glicol, its
  samples and the effects all coming from the modules. Two things sound different as you play live,
  each a fault that is mended: a set that is mixed out, and a chain that you add to a set while it
  plays (section 6).
- The Glicol language, the `.glicol` ending, and every comment line a set can hold.
- The editor, its panes and its keys.
- Your own samples, presets and sets, and where they are kept once the folder is renamed.

## What could not be confirmed

- **An update from 1.5.2 was tried on Linux only**: with its sets, a theme, a sample and a
  recording, each was found after it, and a set rendered the same bytes.
- **The effects on macOS and Windows** were not run. That they are refused there is taken
  from the module's build script, which builds for Linux only, and from the code that
  looks for a helper for the computer it is on.
- **The one-command install** was tried before this release was out, so against archives made
  for the trial and not against this release.
- **Listening.** One set, `glass_circuit`, was listened to with Glicol from the module, on
  25 December. Nothing else has been listened to.
- **The changes were read by their titles and their commits' own words**, and the
  facts above were then looked for in the code. A change that a person would notice and
  that no commit speaks of could have been missed.
- **macOS and Windows.** The program is built for both, and was not run on either.
