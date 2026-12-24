# Release notes for the next susynth (draft)

A draft. Nothing here is published, and the release has no number yet.

Written from the 58 pull requests merged into `main` after v1.5.2 (#22 to #82) and from the
code at `6383bd6`, on 24 December 2026. The last section lists what could not be confirmed.

## The short of it

1. **The program is now called `susynth`.** It was `susynth-glicol`.
2. **Effects and Glicol's samples are no longer inside the program.** They come from two
   modules that you add once. Until you do, a set that uses either is not played.
3. **The licence is now Apache 2.0.** It was MIT.
4. **No set sounds different.** Every set that played before plays the same, sample for
   sample, once the two modules are added.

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
  they were installed. `susynth-glicol uninstall` removes them and keeps your files;
- the old manual page;
- the old cache folder (`~/.cache/susynth-glicol`), about 40 MB. It can be deleted. The new
  susynth compiles Glicol's engine once more, into `~/.cache/susynth`.

## 3. The two modules, and how to add them

susynth itself still holds Glicol's engine and all of Glicol's own nodes. The starter set
the editor opens with, `examples/first.glicol` and `examples/glass_circuit.glicol` play
with nothing added.

Two things it no longer holds:

| A set that uses | Now needs | It was |
|---|---|---|
| one of Glicol's 54 samples, `sp \808bd` | the Glicol module | inside the program |
| one of the 40 effects named in a comment line, `// keys through reverb`, or a bus on one | the Sonic Pi module | inside the program |

**Without the module, the set is not played at all.** susynth does not play it without the
effect or the sample, since it would not sound as it was written. It says what was not
found, on which line, and which module to add. `susynth check`, `susynth render` and the
editor say the same. With no module added at all, it says that first:

```
set.glicol: this susynth has no modules added, and effects and samples come from modules: add glicol (the language of .glicol sets and 54 samples: https://github.com/CurtisD4q/susynth-glicol-module) and sonicpi (40 effects: https://github.com/CurtisD4q/susynth-sonicpi-module) with susynth modules add
set.glicol: \808bd is not found: it is a sample the glicol module brings, and that module is not added (susynth modules add; https://github.com/CurtisD4q/susynth-glicol-module)
set.glicol:3: reverb is not found: it is an effect the sonicpi module brings, and that module is not added (susynth modules add; https://github.com/CurtisD4q/susynth-sonicpi-module)
```

**Add the Glicol module.** It is a folder of files, and nothing in it is built:

```
git clone https://github.com/CurtisD4q/susynth-glicol-module
susynth modules add susynth-glicol-module
```

**Add the Sonic Pi module.** For now you build it, with Go 1.26 or newer and the internet:

```
git clone https://github.com/CurtisD4q/susynth-sonicpi-module
cd susynth-sonicpi-module
./build.sh
susynth modules add dist/sonicpi
```

**See that both are there:**

```
susynth modules                  # glicol and sonicpi, each checked
susynth modules check sonicpi    # its 40 effects, by name
```

After `add`, the folders you cloned can be deleted. `susynth modules remove NAME` takes a
module away, and `susynth modules folder` says where they are kept.

**What to know before you add the Sonic Pi module:**

- It holds a program, which susynth starts beside itself the first time a set asks for an
  effect. That program is not shut in: it runs with your rights on your computer. `add`
  tells you so. The Glicol module's reader, by contrast, is run shut in a sandbox, and its
  samples are only read.
- susynth downloads no module itself, and checks each file of a module against the SHA-256
  the module gives for it. That shows a file is the one the module names; it does not show
  who made the module.

## 4. The licence

susynth is now under the **Apache License 2.0**, copyright Curtis D4Q. Versions up to 1.5.2
stay under MIT.

Parts of the repository are still under other licences while they wait to move into
modules, and `LICENSES.md` lists each: Glicol's engine and susynth's own Glicol code are
MIT.

Two things left the program for licence reasons as well as for the modules:

- **The effects** were under GPL-3.0, because their filters follow SuperCollider's. They
  are now in the Sonic Pi module, which is GPL-3.0 and a program of its own.
- **Glicol's samples** have no licence stated for the sounds. They are now in the Glicol
  module, whose README says so.

## 5. What no longer works as it did

- **A set with an effect or a sample does not play on a fresh install** until its module
  is added (section 3).
- **Effects work on Linux only.** The Sonic Pi module has a helper program for Linux
  (amd64 and arm64) and for nothing else. On macOS and Windows, a set that uses one of
  the 40 effects is refused, where 1.5.2 played or rendered it.
- **The Sonic Pi module has no ready-built download.** Having effects needs Go, to build
  it.
- **`SUSYNTH_GLICOL_PLUGIN_PATH_ONLY` is no longer read.** Its new name is
  `SUSYNTH_PLUGIN_PATH_ONLY`, and unlike the three folder variables the old name is not
  read in its place.
- **The one-command install** (`curl … install.sh | sh`) looks for a download named
  `susynth-VERSION-…`. Every release so far is named `susynth-glicol-VERSION-…`, so the
  command finds nothing until this release is published under the new name.
- **Go code that imported the program's packages** must use the new address,
  `github.com/CurtisD4q/susynth`.

## 6. What is new

- **`susynth modules`**: lists the modules you have added, each checked; `add`, `remove`,
  `check NAME` and `folder` beside it.
- **`docs/modules.md`**: a guide to making a module.
- **`kit/`**: the packages a language in a repository of its own is built with. They are
  public, and can still change.
- **`SUSYNTH_ENGINE=module`** in the environment has susynth play Glicol from the Glicol
  module's engine file in place of the engine built in. Without it the engine built in
  plays. It is there for trying; the Glicol module published today holds no engine file.

## 7. What has not changed

- The sound of every set: the 76 sounds susynth's tests hold are the same, with every
  effect coming from the module and every sample from the other.
- The Glicol language, the `.glicol` ending, and every comment line a set can hold.
- The editor, its panes and its keys.
- Your own samples, presets and sets, and where they are kept once the folder is renamed.

## What could not be confirmed

- **The move of the folders was read in the code (`internal/paths/paths.go`), not tried**
  on a machine that had the old program installed.
- **That the old program, its manual page and its cache are left behind** is taken from
  finding no code that removes them. It was not tried.
- **The effects on macOS and Windows** were not run. That they are refused there is taken
  from the module's build script, which builds for Linux only, and from the code that
  looks for a helper for the computer it is on.
- **The one-command install** was not run. What it would look for is read from
  `install.sh`, and what the releases hold from their lists of files.
- **`SUSYNTH_ENGINE=module`** was not run for these notes; pull request #74 says all 76
  sounds are the same from the module's engine files.
- **Nothing was listened to.** The check of the two modules was run in a clean Ubuntu
  24.04 container with no sound device: susynth was built, both modules were added, and
  sets were checked and rendered to files.
- **That the editor says the same as `check` and `render`** for a set that lacks a module is
  taken from the commit that made it so (#63); it was not tried in the editor.
- **The 58 pull requests were read by their titles and their commits' own words**, and the
  facts above were then looked for in the code. A change that a person would notice and
  that no commit speaks of could have been missed.
- **Sizes.** "About 40 MB" for the cache is the README's figure.
