# Release notes for the first release of the Sonic Pi module (draft)

A draft for `susynth-sonicpi-module`. Nothing is published. Its build gives it version 0.1.0.

> **You need this module if your sets use effects in comment lines**, such as
> `// keys through reverb`. It is not a language: to play anything at all, add the
> [Glicol module](https://github.com/CurtisD4q/susynth-glicol-module) first. Songs made from a plan
> (`susynth compose` and `part`), by you or by an AI agent, need this one as well.

## Add it

Download `sonicpi-0.1.0.tar.gz` from this release, then:

```
tar xzf sonicpi-0.1.0.tar.gz
susynth modules add sonicpi
```

Go is not needed. The folder and the download can then be deleted.

## What it is

40 effects, ported from Sonic Pi's: reverb, echo, ping_pong, distortion, compressor, flanger,
pitch_shift, the filters and the rest. A comment line puts a chain through one, with its options
as words and numbers, or makes a bus that chains share:

```
// keys through reverb room 0.8 mix 0.5
// bus space reverb room 0.9
```

`susynth modules check sonicpi` lists all 40, and susynth's Sounds page has an example of each.
They were inside susynth up to 1.5.2, and sound the same.

Sonic Pi the language is not in it.

## Which susynth it needs

The first release of susynth under that name, or newer. Version 1.5.2 and older have the
effects inside them and know no modules.

## Before you add it

**It holds a program that is not shut in.** susynth starts it beside itself the first time a set
asks for an effect, and it runs with your rights on your computer. `susynth modules add` says so.
susynth refuses it if it is not the file `module.json` names by its SHA-256; that does not show
who made it.

**Linux only**, on amd64 and arm64. On macOS and Windows a set that uses an effect is not played.

## Licence

GPL-3.0. Sonic Pi as a whole is under AGPL-3.0 or later, and its parts are under licences of
their own; the module's `THIRD-PARTY.md` says what was taken from where. Sonic Pi makes its
sound with SuperCollider, which is GPL-3.0, and the filters here follow SuperCollider's closely.

## Not checked

- The release workflow has not been run; its packing was, by hand, and susynth took what it made:
  `sonicpi-0.1.0.tar.gz`, which unpacks to a folder `sonicpi`, for a tag `v0.1.0`.
- On arm64 the effects are not the same to the last bit as on amd64, measured under emulation. By
  how much was not measured, and it has not been run on an arm64 machine.
- The effects have not been listened to since they left susynth.
