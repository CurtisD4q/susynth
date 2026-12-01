# pmin-media

The sound-file engine. It reads what a sound file holds (its format and length) without decoding it, and decodes the whole sound into float samples. It reads WAV and FLAC on its own, in pure Go, with no C and no other programs. It came out of susynth, whose FLAC decoder matches ffmpeg bit for bit, so sound work can grow on its own.

- **Reading a file:** `New()` gives an `Engine` with the built-in decoders. `Info(path)` reads the header: container, sample rate, channels, sample type and length. `Load(path)` decodes the whole file into a `Clip`: interleaved float32 samples, full scale ±1, every channel kept.
- **WAV:** 8, 16, 24 and 32-bit integer PCM, 32 and 64-bit float, and the extensible header. A file cut short gives what is there.
- **FLAC:** every stream the reference encoder writes (fixed and LPC predictors, Rice-coded residuals, stereo decorrelation, any sample size up to 32 bits). The decoder is the `flac` package.
- **More formats:** `Use` adds decoders (mp3, ogg, aiff) that satisfy pmin-contracts `media.Decoder`. A decoder whose name is already there is skipped, never replaced. `For(name)` finds the decoder for a file by its ending.
- **Safety:** files are untrusted. Every length is checked, a damaged file is an error and never a panic, and nothing over `MaxBytes` (1 GiB) of sound is decoded.
- **As a contract:** `*Engine` is a pmin-contracts `media.Engine`, for a program to hand to a module that shows or plays sound.

It never plays or records; that is a program's (through `media.Sink` and `media.Source`). It needs only pmin-contracts.

The test file `flac/testdata/drum_heavy_kick.flac` is from Sonic Pi's samples, placed in the public domain (Creative Commons 0) by its author on freesound.org.

Tier: engine.
