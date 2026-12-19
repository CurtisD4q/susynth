package export

import (
	"bytes"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/min-media/flac"

	"github.com/susynth/susynth-glicol/internal/engine"
)

// a second of two tones, as the engine would give it
func sound() []float32 {
	s := make([]float32, 2*engine.SampleRate)
	for i := 0; i < len(s); i += 2 {
		s[i] = 0.5 * float32(math.Sin(float64(i/2)*2*math.Pi*440/engine.SampleRate))
		s[i+1] = 0.25 * float32(math.Sin(float64(i/2)*2*math.Pi*330/engine.SampleRate))
	}
	return s
}

func write(t *testing.T, path string) {
	t.Helper()
	w, err := Create(path)
	if err != nil {
		t.Fatal(err)
	}
	s := sound()
	for len(s) > 0 {
		n := min(960, len(s))
		if err := w.Write(s[:n]); err != nil {
			t.Fatal(err)
		}
		s = s[n:]
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

// A FLAC of a sound holds the very samples a WAV of it holds, in less room.
func TestAFLACIsTheWAVToTheBit(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.wav"))
	write(t, filepath.Join(dir, "A.FLAC"))
	wav, _ := os.ReadFile(filepath.Join(dir, "a.wav"))
	fl, _ := os.ReadFile(filepath.Join(dir, "A.FLAC"))
	st, err := flac.Decode(fl)
	if err != nil {
		t.Fatal(err)
	}
	pcm := wav[44:]
	if st.Rate != engine.SampleRate || st.Bits != 24 || st.Channels != 2 || len(st.Samples[0]) != engine.SampleRate || len(pcm) != 6*engine.SampleRate {
		t.Fatalf("%d Hz, %d bits, %d channels, %d frames; the WAV has %d bytes", st.Rate, st.Bits, st.Channels, len(st.Samples[0]), len(pcm))
	}
	for i := 0; i < 2*engine.SampleRate; i++ {
		want := int32(pcm[3*i]) | int32(pcm[3*i+1])<<8 | int32(int8(pcm[3*i+2]))<<16
		if got := st.Samples[i%2][i/2]; got != want {
			t.Fatalf("sample %d: the FLAC has %d, the WAV %d", i, got, want)
		}
	}
	if len(fl) > len(wav)*2/3 {
		t.Errorf("the FLAC is %d bytes, the WAV %d", len(fl), len(wav))
	}
}

func TestTheEndingSaysTheFormat(t *testing.T) {
	for name, want := range map[string]string{"a.wav": ".wav", "b.FLAC": ".flac", "c.d.Mp3": ".mp3"} {
		if got, err := FormatOf(name); got != want || err != nil {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	for name, why := range map[string]string{"song": "has no ending", "song.ogg": "not .ogg", "song.glicol": "not .glicol"} {
		if _, err := FormatOf(name); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := Create(filepath.Join(t.TempDir(), name)); err == nil {
			t.Errorf("%s was begun", name)
		}
	}
	if _, err := Create(filepath.Join(t.TempDir(), "no", "such", "folder.flac")); err == nil {
		t.Error("a file in a folder that is not there was begun")
	}
}

// An MP3 is the sound, near enough, and as long: read back by ffmpeg,
// where there is one. With neither ffmpeg nor lame, it is refused at
// once, and nothing is left behind.
func TestAnMP3IsMadeWhereThereIsAToolForIt(t *testing.T) {
	dir := t.TempDir()
	if ffmpeg, err := exec.LookPath("ffmpeg"); err == nil {
		out := filepath.Join(dir, "a.mp3")
		write(t, out)
		raw, err := exec.Command(ffmpeg, "-v", "error", "-i", out, "-f", "s16le", "-ac", "2", "-ar", "48000", "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		frames := len(raw) / 4
		if frames < engine.SampleRate || frames > engine.SampleRate+4000 {
			t.Errorf("the MP3 is %d frames long, the sound %d", frames, engine.SampleRate)
		}
		var l, r float64
		for i := frames / 4; i < 3*frames/4; i++ {
			l = max(l, math.Abs(float64(int16(uint16(raw[4*i])|uint16(raw[4*i+1])<<8)))/32768)
			r = max(r, math.Abs(float64(int16(uint16(raw[4*i+2])|uint16(raw[4*i+3])<<8)))/32768)
		}
		if math.Abs(l-0.5) > 0.03 || math.Abs(r-0.25) > 0.03 {
			t.Errorf("the MP3 peaks at %.3f and %.3f, the sound at 0.5 and 0.25", l, r)
		}
		if b, _ := os.ReadFile(out); len(b) < 10000 || len(b) > 40000 || !(bytes.HasPrefix(b, []byte("ID3")) || b[0] == 0xFF) {
			t.Errorf("a second of MP3 at %d kbit/s is %d bytes", MP3Kbps, len(b))
		}
	} else {
		t.Log("ffmpeg is not installed: the MP3 itself is not tried")
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := Create(filepath.Join(dir, "b.mp3")); err != ErrNoMP3 {
		t.Errorf("with no tool: %v", err)
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	for _, f := range left {
		if filepath.Base(f) != "a.mp3" {
			t.Errorf("%s was left behind", f)
		}
	}
}

// A FLAC and an MP3 say what they are: the tags are read back by ffprobe,
// where there is one, and the tagged FLAC holds the same samples as before.
func TestAFileSaysWhatItIs(t *testing.T) {
	dir := t.TempDir()
	tags := Tags{Title: "Night  Drive\n(take 2)", Artist: "Curtis = D", Album: " "}
	writeTagged := func(path string) {
		t.Helper()
		w, err := CreateTagged(path, tags)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Write(sound()); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
	}
	tagged, plain := filepath.Join(dir, "t.flac"), filepath.Join(dir, "p.flac")
	writeTagged(tagged)
	write(t, plain)
	a, _ := os.ReadFile(tagged)
	b, _ := os.ReadFile(plain)
	sa, err := flac.Decode(a)
	if err != nil {
		t.Fatalf("the tagged FLAC is not read: %v", err)
	}
	sb, _ := flac.Decode(b)
	if len(sa.Samples[0]) != len(sb.Samples[0]) || len(a) <= len(b) {
		t.Fatalf("%d frames tagged, %d plain; %d and %d bytes", len(sa.Samples[0]), len(sb.Samples[0]), len(a), len(b))
	}
	for c := range sa.Samples {
		for i := range sa.Samples[c] {
			if sa.Samples[c][i] != sb.Samples[c][i] {
				t.Fatalf("channel %d, frame %d: the tags changed the sound", c, i)
			}
		}
	}
	if !bytes.Contains(a[:400], []byte("TITLE=Night Drive (take 2)")) || !bytes.Contains(a[:400], []byte("ARTIST=Curtis = D")) || bytes.Contains(a[:400], []byte("ALBUM")) {
		t.Errorf("the FLAC's tags: %q", a[42:200])
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Log("ffprobe is not installed: the tags are not read back by another program")
		return
	}
	files := []string{tagged}
	if _, _, ok := MP3Tool(); ok {
		mp3 := filepath.Join(dir, "t.mp3")
		writeTagged(mp3)
		files = append(files, mp3)
	}
	for _, f := range files {
		out, err := exec.Command(ffprobe, "-v", "error", "-show_entries", "format_tags=title,artist,album", "-of", "default=nw=1", f).CombinedOutput()
		got := strings.ToLower(string(out))
		if err != nil || !strings.Contains(got, "title=night drive (take 2)") || !strings.Contains(got, "artist=curtis = d") || strings.Contains(got, "album=") {
			t.Errorf("%s: ffprobe says %q (%v)", filepath.Base(f), out, err)
		}
	}
}
