# min-media

The sound-file engine. It reads what a sound file holds (its format and length) without decoding it, and decodes the whole sound into float samples. It reads WAV, FLAC, AIFF, MP3 and Ogg Vorbis, in pure Go, with no C and no other programs. It came out of susynth, whose FLAC decoder matches ffmpeg bit for bit, so sound work can grow on its own.

- **Reading a file:** `New()` gives an `Engine` with the built-in decoders. `Info(path)` reads the header: container, sample rate, channels, sample type and length. `Load(path)` decodes the whole file into a `Clip`: interleaved float32 samples, full scale ±1, every channel kept.
- **WAV:** 8, 16, 24 and 32-bit integer PCM, 32 and 64-bit float, and the extensible header. A file cut short gives what is there.
- **FLAC:** every stream the reference encoder writes (fixed and LPC predictors, Rice-coded residuals, stereo decorrelation, any sample size up to 32 bits). The decoder is the `flac` package.
- **AIFF:** AIFF and AIFF-C: 8 to 32-bit integer PCM, big-endian or little-endian (`sowt`), and 32 and 64-bit float.
- **MP3:** MPEG-1 and MPEG-2 layer III, with [go-mp3](https://github.com/hajimehoshi/go-mp3). It always gives stereo; a mono file comes out with both channels the same. The encoder's silence at the start is kept, as go-mp3 gives it.
- **Ogg Vorbis:** with [oggvorbis](https://github.com/jfreymuth/oggvorbis).
- **In pieces:** `Stream(d, r, each)` gives a sound to `each` one piece after another, the same samples `Decode` gives, so a program holds no more than it keeps. The five decoders here do it (`Streamer`); another is decoded whole and given as one piece.
- **More formats:** `Use` adds decoders (opus, for example) that satisfy min-contracts `media.Decoder`. A decoder whose name is already there is skipped, never replaced. `For(name)` finds the decoder for a file by its ending.
- **Safety:** files are untrusted. Every length is checked, a damaged file is an error and never a panic, and nothing over `MaxBytes` (1 GiB) of sound is decoded.
- **As a contract:** `*Engine` is a min-contracts `media.Engine`, for a program to hand to a module that shows or plays sound.

It never plays or records; that is a program's (through `media.Sink` and `media.Source`). It needs only min-contracts.

The files in `testdata/` were made for these tests with ffmpeg. The test file `flac/testdata/drum_heavy_kick.flac` is from Sonic Pi's samples, placed in the public domain (Creative Commons 0) by its author on freesound.org.

Tier: engine.
