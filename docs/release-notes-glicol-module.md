# Release notes for the first release of the Glicol module (draft)

A draft for `susynth-glicol-module`. Nothing is published. The version in its `module.json` is
0.4.0.

> **susynth needs this module to play `.glicol` sets.** susynth comes with no language of its
> own. If you have updated susynth from 1.5.2 or older, your sets play again once you have
> added this.

## Add it

```
git clone https://github.com/CurtisD4q/susynth-glicol-module
susynth modules add susynth-glicol-module
```

It is about 36 MB (a download of about 14 MB), and susynth keeps about 40 MB more of it compiled
for your computer, made the first time it is used (and 75 MB more once a set with JavaScript is read). Then start susynth again. If you added an older version of this module, use
`susynth modules add -replace susynth-glicol-module`. The folder you cloned can then be deleted.

## What it is

All of [Glicol](https://glicol.org) for susynth, in one folder:

- **the language**: it reads a set, says what is wrong in it, and answers what the editor asks;
- **the engine** that makes the sound: Glicol 0.13.4, the release glicol.org runs, and 0.13.5
  for a set that asks for it (`// glicol: 0.13.5`);
- **what runs a set's JavaScript** (between `##` and `#`), as glicol.org does;
- **Glicol's 54 samples**, by the names glicol.org gives them (`sp \808bd`).

Sets sound exactly as they did when Glicol was inside susynth: 76 sets were rendered both ways
and are the same, sample for sample (on Linux, x86-64).

It holds no effects: `// keys through reverb` needs the
[Sonic Pi module](https://github.com/CurtisD4q/susynth-sonicpi-module) as well.

## Which susynth it needs

The first release of susynth under that name, or newer. Version 1.5.2 and older have Glicol
inside them, know no modules, and need nothing from here.

## Is it safe to add?

Its code runs shut in a sandbox inside susynth, with no files and no network. The engine makes
the sound, so unlike the rest it is not stopped if it takes too long. `module.json` gives each
file's SHA-256, and susynth refuses a file that is not the one named there; that does not show
who made the module.

## Licence

MIT, as Glicol is; Glicol is by Qichao Lan and its other authors. **No licence is stated for the
samples** by those who made them: the README says where they come from. `THIRD-PARTY.md` lists the
Rust crates in the engine.

## Not checked

- Any system but Linux on x86-64. On arm64, under emulation, 24 of the 76 sets were not the
  same to the last sample.
- One set, `glass_circuit`, has been listened to.
- The release workflow has not made a release yet. On a tag that is the version in `module.json`
  it makes one archive, which unpacks to `glicol/` and holds the licences too. Its packing was run
  by hand, and susynth took what it made. These notes use `git clone`, which works today.
