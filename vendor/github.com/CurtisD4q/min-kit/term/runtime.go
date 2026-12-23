package term

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/CurtisD4q/min-base/util"
	"github.com/CurtisD4q/min-kit/theme"
)

// ── Multi-Terminal Capability Cache (~/.config/min-interfaces/termcaps.json) ──

// TermProfile is what Mint knows about one terminal. mint and min-g both
// read and write it in termcaps.json, so there is one definition: a second
// copy drops any field it does not list when it rewrites the file.
type TermProfile struct {
	Signature       string `json:"signature"`
	Term            string `json:"term"`
	TermProgram     string `json:"term_program,omitempty"`
	Wrapper         string `json:"wrapper,omitempty"`
	Version         string `json:"version,omitempty"`
	Level           int    `json:"level"`
	ColorDepth      int    `json:"color_depth"` // 0=mono, 16, 256, 16777216
	ASCIIOnly       bool   `json:"ascii_only"`
	AmbiguousWide   bool   `json:"ambiguous_wide"` // EA-A runes are 2 cells (CJK locale)
	AltScreen       bool   `json:"alt_screen"`
	SGRMouse        bool   `json:"sgr_mouse"`
	BracketedPaste  bool   `json:"bracketed_paste"`
	SyncOutput      bool   `json:"sync_output"`
	GraphemeCluster bool   `json:"grapheme_cluster"`
	KittyKeyboard   bool   `json:"kitty_keyboard"`
	OSC52           bool   `json:"osc52"`
	OSC8            bool   `json:"osc8"`
	FocusEvents     bool   `json:"focus_events"`
	TmuxPassthrough bool   `json:"tmux_passthrough"`
	ProbedAt        string `json:"probed_at"`
}

// TermCacheFile is the whole of termcaps.json.
type TermCacheFile struct {
	UpdatedAt string                 `json:"updated_at"`
	ActiveKey string                 `json:"active_key"`
	Default   TermProfile            `json:"default"`
	Terminals map[string]TermProfile `json:"terminals"`
}

type (
	termProfile   = TermProfile
	termCacheFile = TermCacheFile
)

func termCapsPath() string {
	if p := util.Getenv("MIN_TERMCAPS"); p != "" {
		return p
	}
	return filepath.Join(util.ConfigDir(), "termcaps.json")
}

func currentTermSignature() string {
	term := strings.TrimSpace(os.Getenv("TERM"))
	if term == "" {
		term = "dumb"
	}
	prog := detectProgram()
	wrap := detectWrapper()
	ct := strings.ToLower(strings.TrimSpace(os.Getenv("COLORTERM")))
	return term + "|" + prog + "|" + wrap + "|" + ct
}

// detectProgram names the terminal the program is running in. There is no
// standard for this, so it is the environment variables each terminal
// happens to set: TERM_PROGRAM first, then the one private variable the
// terminal publishes. "VTE" is the shared library behind GNOME Terminal,
// Terminator, Tilix, Xfce Terminal and the rest, and is the last resort
// before the name.
func detectProgram() string {
	if prog := strings.TrimSpace(os.Getenv("TERM_PROGRAM")); prog != "" {
		return prog
	}
	for _, t := range terminalProbes {
		if t.match() {
			return t.name
		}
	}
	return ""
}

// terminalProbe is one terminal's private environment variable.
type terminalProbe struct {
	name  string
	match func() bool
}

// set reports whether any of the variables is set and not empty.
func set(vars ...string) func() bool {
	return func() bool {
		for _, v := range vars {
			if strings.TrimSpace(os.Getenv(v)) != "" {
				return true
			}
		}
		return false
	}
}

// terminalProbes are the terminals Mint can name, in order: the most
// specific first, and VTE (the library, not a terminal) last.
var terminalProbes = []terminalProbe{
	{"kitty", set("KITTY_WINDOW_ID", "KITTY_PID")},
	{"WezTerm", set("WEZTERM_PANE", "WEZTERM_EXECUTABLE")},
	{"Alacritty", set("ALACRITTY_WINDOW_ID", "ALACRITTY_LOG", "ALACRITTY_SOCKET")},
	{"ghostty", set("GHOSTTY_RESOURCES_DIR", "GHOSTTY_BIN_DIR")},
	{"Warp", set("WARP_IS_LOCAL_SHELL_SESSION", "WARP_HONOR_PS1", "WARP_CLIENT_VERSION")},
	{"Rio", set("RIO_LOG_LEVEL", "RIO_CONFIG")},
	{"Contour", set("CONTOUR_PROFILE", "CONTOUR_LOG_FILE", "CONTOUR_LOG_LEVEL")},
	{"cmux", set("CMUX_SESSION", "CMUX_PANE")},
	{"Tabby", set("TABBY_CONFIG_DIRECTORY")},
	{"Hyper", set("HYPER_VERSION")},
	{"WaveTerm", set("WAVETERM", "WAVETERM_BLOCKID", "WAVETERM_VERSION")},
	{"DomTerm", set("DOMTERM")},
	{"Terminology", set("TERMINOLOGY", "TERMINOLOGY_VERSION")},
	{"CoolRetroTerm", set("COOL_RETRO_TERM", "COOLRETROTERM")},
	{"BlackBox", set("BLACKBOX_TERMINAL")},
	{"Foot", set("FOOT_VERSION")},
	{"DeepinTerminal", set("DEEPIN_TERMINAL")},
	{"Ptyxis", set("PTYXIS_VERSION", "PTYXIS_PROFILE")},
	{"Konsole", set("KONSOLE_VERSION")},
	{"xterm", set("XTERM_VERSION", "XTERM_SHELL")},
	{"Eterm", set("ETERM_VERSION")},
	{"rxvt", set("RXVT_VERSION")},
	{"SecureCRT", set("SECURECRT_VER")},
	{"PuTTY", set("PUTTY_SESSION", "PUTTY_SESSION_NAME")},
	{"Mosh", set("MOSH_IP", "MOSH_PID")},
	{"VTE", set("VTE_VERSION")},
}

// DetectProgram names the terminal from the environment: TERM_PROGRAM, then
// each terminal's private variable. It is what the capability cache is keyed
// on, and min-g uses it so both sides agree on the key.
func DetectProgram() string { return detectProgram() }

// termNames are the terminal names that come from $TERM when no private
// variable names the terminal: st, urxvt and the rest publish nothing.
var termNames = []struct{ prefix, name string }{
	{"alacritty", "Alacritty"},
	{"kitty", "kitty"},
	{"wezterm", "WezTerm"},
	{"ghostty", "ghostty"},
	{"foot", "Foot"},
	{"xterm-kitty", "kitty"},
	{"xterm-ghostty", "ghostty"},
	{"xterm", "xterm"},
	{"rxvt-unicode", "urxvt"},
	{"rxvt", "rxvt"},
	{"urxvt", "urxvt"},
	{"st-", "st"},
	{"screen", "screen"},
	{"tmux", "tmux"},
	{"linux", "linux"},
	{"vt100", "vt100"},
}

// programFromTerm names the terminal from $TERM alone, for the terminals
// that publish no private variable: st, urxvt, rxvt and xterm.
func programFromTerm(term string) string {
	t := strings.ToLower(term)
	for _, n := range termNames {
		if strings.HasPrefix(t, n.prefix) {
			return n.name
		}
	}
	return ""
}

func hasTrueColorEnv() bool {
	ct := strings.ToLower(strings.TrimSpace(os.Getenv("COLORTERM")))
	return ct == "truecolor" || ct == "24bit"
}

func detectWrapper() string {
	var parts []string
	if os.Getenv("TMUX") != "" {
		parts = append(parts, "tmux")
	}
	if os.Getenv("STY") != "" {
		parts = append(parts, "screen")
	}
	if os.Getenv("NVIM") != "" || os.Getenv("NVIM_LISTEN_ADDRESS") != "" {
		parts = append(parts, "nvim")
	}
	if os.Getenv("INSIDE_EMACS") != "" || os.Getenv("EMACS") != "" {
		parts = append(parts, "emacs")
	}
	if os.Getenv("SSH_TTY") != "" || os.Getenv("SSH_CONNECTION") != "" {
		parts = append(parts, "ssh")
	}
	return strings.Join(parts, "+")
}

// parseTerminfoColors reads the compiled terminfo binary in /usr/share/terminfo
// (or $TERMINFO) to determine max_colors without spawning infocmp or tput.
func parseTerminfoColors(termName string) (maxColors int, found bool) {
	if termName == "" || termName == "dumb" {
		return 0, false
	}
	first := string(termName[0])
	hexFirst := fmt.Sprintf("%02x", termName[0])
	var dirs []string
	if custom := os.Getenv("TERMINFO"); custom != "" {
		dirs = append(dirs, custom)
	}
	if home := os.Getenv("HOME"); home != "" {
		dirs = append(dirs, filepath.Join(home, ".terminfo"))
	}
	dirs = append(dirs, "/etc/terminfo", "/lib/terminfo", "/usr/share/terminfo")

	for _, d := range dirs {
		for _, sub := range []string{first, hexFirst} {
			p := filepath.Join(d, sub, termName)
			data, err := os.ReadFile(p)
			if err != nil || len(data) < 12 {
				continue
			}
			magic := int(binary.LittleEndian.Uint16(data[0:2]))
			numSize := 2
			if magic == 0x021e { // 32-bit numbers
				numSize = 4
			} else if magic != 0x011a { // 16-bit standard ncurses magic
				continue
			}
			nameSize := int(binary.LittleEndian.Uint16(data[2:4]))
			boolCount := int(binary.LittleEndian.Uint16(data[4:6]))
			numCount := int(binary.LittleEndian.Uint16(data[6:8]))
			offset := 12 + nameSize + boolCount
			if offset%2 != 0 {
				offset++
			}
			// max_colors is numeric capability index 13 in standard terminfo.
			const maxColorsIdx = 13
			if numCount > maxColorsIdx && offset+(maxColorsIdx+1)*numSize <= len(data) {
				pos := offset + maxColorsIdx*numSize
				var val int
				if numSize == 4 {
					val = int(int32(binary.LittleEndian.Uint32(data[pos : pos+4])))
				} else {
					val = int(int16(binary.LittleEndian.Uint16(data[pos : pos+2])))
				}
				if val > 0 {
					return val, true
				}
			}
			return 8, true
		}
	}
	return 0, false
}

// probeTerminalFeatures performs independent feature-by-feature detection:
// 1. Environment & locale inspection ($TERM, $COLORTERM, $NO_COLOR, $LANG, wrappers)
// 2. Local binary /usr/share/terminfo parsing
// 3. Optional non-blocking wire query (DECRQM + XTVERSION + DA1) when tty is interactive
func probeTerminalFeatures(interactiveWireProbe bool) termProfile {
	term := strings.TrimSpace(os.Getenv("TERM"))
	if term == "" {
		term = "dumb"
	}
	prog := detectProgram()
	if prog == "" {
		prog = programFromTerm(term)
	}
	wrap := detectWrapper()
	sig := currentTermSignature()

	p := termProfile{
		Signature: sig,
		Term:      term,
		Wrapper:   wrap,
		ProbedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if prog != "" {
		p.TermProgram = prog
	}

	// Check locale for UTF-8 vs ASCII fallback.
	if !utf8Locale(os.Getenv("LC_ALL"), os.Getenv("LC_CTYPE"), os.Getenv("LANG")) {
		p.ASCIIOnly = true
	}
	if term == "dumb" || term == "vt100" {
		p.ASCIIOnly = true
	}
	// A Japanese, Chinese or Korean locale draws East Asian Ambiguous runes
	// (- | and the corners) two columns wide.
	p.AmbiguousWide = cjkLocale(os.Getenv("LC_ALL"), os.Getenv("LC_CTYPE"), os.Getenv("LANG"))

	// Determine baseline colour depth from terminfo + environment.
	depth := 16
	if tc, ok := parseTerminfoColors(term); ok {
		if tc >= 256 {
			depth = 256
		} else if tc <= 1 {
			depth = 0
		}
	}
	lowerTerm := strings.ToLower(term)
	modernTerm := strings.Contains(lowerTerm, "direct") ||
		strings.Contains(lowerTerm, "kitty") ||
		strings.Contains(lowerTerm, "alacritty") ||
		strings.Contains(lowerTerm, "wezterm") ||
		strings.Contains(lowerTerm, "ghostty") ||
		strings.Contains(lowerTerm, "foot") ||
		os.Getenv("KITTY_WINDOW_ID") != "" ||
		os.Getenv("WEZTERM_PANE") != "" ||
		os.Getenv("ALACRITTY_WINDOW_ID") != "" ||
		os.Getenv("GHOSTTY_RESOURCES_DIR") != "" ||
		os.Getenv("VTE_VERSION") != "" ||
		os.Getenv("KONSOLE_VERSION") != "" ||
		os.Getenv("WT_SESSION") != ""
	if strings.Contains(lowerTerm, "256color") || modernTerm {
		if depth < 256 {
			depth = 256
		}
	}
	// Gate 24-bit TrueColor strictly on $COLORTERM ∈ {"truecolor", "24bit"}.
	if hasTrueColorEnv() {
		depth = 16777216
	}
	if os.Getenv("NO_COLOR") != "" || term == "dumb" || strings.HasSuffix(lowerTerm, "-mono") || strings.HasSuffix(lowerTerm, "-m") {
		depth = 0
	}
	p.ColorDepth = depth

	if term != "dumb" && term != "vt100" {
		p.AltScreen = true
		p.SGRMouse = lowerTerm != "linux"
		p.BracketedPaste = lowerTerm != "linux"
	}

	// Heuristic defaults for modern capabilities before optional wire verification.
	if depth == 16777216 || modernTerm {
		p.SyncOutput = true
		p.OSC52 = true
		p.OSC8 = true
		p.FocusEvents = true
	}
	if strings.Contains(lowerTerm, "kitty") || strings.Contains(lowerTerm, "wezterm") || strings.Contains(lowerTerm, "ghostty") || strings.Contains(lowerTerm, "foot") {
		p.GraphemeCluster = true
		p.KittyKeyboard = true
	}
	if strings.Contains(wrap, "tmux") {
		p.TmuxPassthrough = true
		p.FocusEvents = true
	}

	// Non-blocking wire probe (DECRQM ?1006, ?2004, ?2026, ?2027, XTVERSION, DA1)
	// when running interactively on a real TTY. Each capability is tested independently.
	if interactiveWireProbe && IsTerminal() && term != "dumb" {
		wireReply := queryTerminalWire(45 * time.Millisecond)
		if wireReply != "" {
			applyWireReply(&p, wireReply)
		}
	}

	p.Level = computeRuntimeLevel(p)
	return p
}

// decrqmSupported checks whether a DECRQM response `\x1b[?<mode>;<Pm>$y`
// reports the mode as supported (Pm == 1 set, Pm == 2 reset, Pm == 3 permanently set).
func decrqmSupported(reply string, mode int) (supported bool, present bool) {
	prefix := fmt.Sprintf("\x1b[?%d;", mode)
	idx := strings.Index(reply, prefix)
	if idx < 0 {
		return false, false
	}
	rest := reply[idx+len(prefix):]
	semi := strings.Index(rest, "$y")
	if semi < 0 || semi > 4 {
		return false, false
	}
	pm, err := strconv.Atoi(rest[:semi])
	if err != nil {
		return false, false
	}
	return pm == 1 || pm == 2 || pm == 3, true
}

func applyWireReply(p *termProfile, reply string) {
	if sup, ok := decrqmSupported(reply, 1006); ok {
		p.SGRMouse = sup
	}
	if sup, ok := decrqmSupported(reply, 2004); ok {
		p.BracketedPaste = sup
	}
	if sup, ok := decrqmSupported(reply, 2026); ok {
		p.SyncOutput = sup
	}
	if sup, ok := decrqmSupported(reply, 2027); ok {
		p.GraphemeCluster = sup
	}
	if sup, ok := decrqmSupported(reply, 1004); ok {
		p.FocusEvents = sup
	}
	if strings.Contains(reply, "\x1b[?") && strings.Contains(reply, "u") {
		p.KittyKeyboard = true
	}
	// Parse XTVERSION: \x1bP>|...version...\x1b\
	if start := strings.Index(reply, "\x1bP>|"); start >= 0 {
		rest := reply[start+4:]
		if end := strings.Index(rest, "\x1b\\"); end >= 0 {
			ver := strings.TrimSpace(rest[:end])
			if ver != "" {
				p.Version = ver
				if hasTrueColorEnv() {
					p.ColorDepth = 16777216
				} else if p.ColorDepth < 256 {
					p.ColorDepth = 256
				}
				p.OSC52 = true
				p.OSC8 = true
			}
		}
	}
}

// cutOff reports whether s ends inside an escape sequence.
func cutOff(s string) bool {
	i := strings.LastIndexByte(s, 0x1b)
	if i < 0 {
		return false
	}
	switch tail := s[i+1:]; {
	case tail == "":
		return true
	case tail[0] == '[':
		return !strings.ContainsFunc(tail[1:], func(r rune) bool { return r >= 0x40 && r <= 0x7e })
	default:
		return tail[0] == 'P' // its end is an escape of its own
	}
}

func queryTerminalWire(timeout time.Duration) string {
	orig, err := tcget(0)
	if err != nil {
		return ""
	}
	raw := *orig
	makeRaw(&raw)
	raw.Cc[syscall.VMIN] = 0
	raw.Cc[syscall.VTIME] = 0
	if tcset(0, &raw) != nil {
		return ""
	}
	defer func() { _ = tcset(0, orig) }()

	// Query independent features in a single batch terminated by DA1 (\x1b[c):
	// DECRQM for ?1006 (SGR mouse), ?2004 (Bracketed Paste), ?2026 (Sync Output),
	// ?2027 (Grapheme Clustering), ?1004 (Focus), XTVERSION (\x1b[>0q), and DA1 (\x1b[c).
	query := "\x1b[?1006$p\x1b[?2004$p\x1b[?2026$p\x1b[?2027$p\x1b[?1004$p\x1b[>0q\x1b[c"
	_, _ = os.Stdout.WriteString(query)

	deadline := time.Now().Add(timeout)
	var buf strings.Builder
	tmp := make([]byte, 256)
	for {
		// An answer cut in half would leave its other half to be read as
		// keys, so one that has begun gets a little longer.
		if now := time.Now(); now.After(deadline) && (!cutOff(buf.String()) || now.After(deadline.Add(100*time.Millisecond))) {
			break
		}
		n, _ := syscall.Read(0, tmp)
		if n > 0 {
			buf.Write(tmp[:n])
			// DA1 response ends with 'c' after '\x1b[?'
			s := buf.String()
			if lastEsc := strings.LastIndex(s, "\x1b[?"); lastEsc >= 0 {
				tail := s[lastEsc:]
				if strings.HasSuffix(tail, "c") && !strings.Contains(tail, "$y") {
					break
				}
			}
		} else {
			time.Sleep(2 * time.Millisecond)
		}
	}
	return buf.String()
}

// utf8Locale reports whether the locale the program is running in can
// render UTF-8, reading LC_ALL, then LC_CTYPE, then LANG: the first one set
// wins, as in the C library. A locale that names no codeset ("C", "POSIX",
// a bare "en_GB") is not taken to be UTF-8, so the ASCII fallback is used.
func utf8Locale(vars ...string) bool {
	for _, v := range vars {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		u := strings.ToUpper(v)
		return strings.Contains(u, "UTF-8") || strings.Contains(u, "UTF8")
	}
	return false
}

// cjkLocale reports whether the locale draws East Asian Ambiguous runes two
// columns wide. It reads LC_ALL, then LC_CTYPE, then LANG, as utf8Locale does.
func cjkLocale(vars ...string) bool {
	for _, v := range vars {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		u := strings.ToUpper(v)
		return strings.HasPrefix(u, "JA") || strings.HasPrefix(u, "ZH") || strings.HasPrefix(u, "KO")
	}
	return false
}

// cellWidth is the width of one instance of a glyph Mint repeats to fill a
// span: a frame edge, a rule, a badge. Repeating a glyph w times only fills
// w columns if the glyph is one cell wide, and in a CJK locale these are two.
func (p termProfile) cellWidth(glyph string) int {
	if p.AmbiguousWide && ambiguousRune(glyph) {
		return 2
	}
	return 1
}

// ambiguousRune reports whether glyph is a single East Asian Ambiguous rune:
// one column in a Western locale, two in a CJK one. It covers the glyphs
// Mint repeats to fill a span.
func ambiguousRune(glyph string) bool {
	rs := []rune(glyph)
	if len(rs) != 1 {
		return false
	}
	switch r := rs[0]; {
	case r >= 0x2500 && r <= 0x257f, // box drawing
		r >= 0x2580 && r <= 0x259f, // block elements
		r >= 0x25a0 && r <= 0x25ff, // geometric shapes
		r >= 0x2190 && r <= 0x21ff, // arrows
		r >= 0x2013 && r <= 0x2014, // – —
		r >= 0x2026 && r <= 0x2026, // …
		r >= 0x203e && r <= 0x203e: // ‾
		return true
	}
	return false
}

// repeatTo returns glyph repeated to fill at most n columns.
func (p termProfile) RepeatTo(glyph string, n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(glyph, n/p.cellWidth(glyph))
}

func computeRuntimeLevel(p termProfile) int {
	switch {
	case p.TmuxPassthrough || (p.Wrapper != "" && p.SyncOutput):
		return 5
	case p.GraphemeCluster || p.KittyKeyboard || p.OSC52 || p.OSC8:
		return 4
	case p.ColorDepth >= 16777216 || p.SyncOutput:
		return 3
	case p.AltScreen && (p.SGRMouse || p.BracketedPaste):
		return 2
	default:
		return 1
	}
}

// loadOrProbeTermProfile reads ~/.config/min-interfaces/termcaps.json for the
// current terminal signature. If missing (or forceProbe is true), it probes
// once, updates the multi-terminal cache file, and returns the profile.
func loadOrProbeTermProfile(forceProbe bool) termProfile {
	prof, _, _ := EnsureTermProfile(forceProbe)
	return prof
}

// EnsureTermProfile is what is known about the terminal in use: from the
// termcaps.json cache when this terminal is there (cached is true), or
// probed now and saved there, keeping every other terminal's entry.
// forceProbe probes even when it is cached. path is the cache file.
func EnsureTermProfile(forceProbe bool) (prof TermProfile, path string, cached bool) {
	path = termCapsPath()
	sig := currentTermSignature()

	var cache termCacheFile
	cache.Terminals = map[string]termProfile{}

	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &cache)
		if cache.Terminals == nil {
			cache.Terminals = map[string]termProfile{}
		}
	}

	if !forceProbe {
		if prof, ok := cache.Terminals[sig]; ok && prof.Signature == sig {
			return prof, path, true
		}
	}

	prof = probeTerminalFeatures(forceProbe || IsTerminal())
	cache.UpdatedAt = prof.ProbedAt
	cache.ActiveKey = sig
	cache.Default = prof
	cache.Terminals[sig] = prof

	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if encoded, err := json.MarshalIndent(cache, "", "  "); err == nil {
		_ = os.WriteFile(path, append(encoded, '\n'), 0o644)
	}
	return prof, path, false
}

// TermSummary says in one line what a terminal profile allows, and
// whether it came from the cache: "Level 4 (xterm-256color: TrueColor,
// SGR-mouse, bracketed-paste) [cached]".
func TermSummary(p TermProfile, cached bool) string {
	var caps []string
	switch {
	case p.ColorDepth >= 16777216:
		caps = append(caps, "TrueColor")
	case p.ColorDepth >= 256:
		caps = append(caps, "256-color")
	default:
		caps = append(caps, fmt.Sprintf("%d-color", p.ColorDepth))
	}
	if p.SGRMouse {
		caps = append(caps, "SGR-mouse")
	}
	if p.BracketedPaste {
		caps = append(caps, "bracketed-paste")
	}
	if p.SyncOutput {
		caps = append(caps, "sync-output(?2026)")
	}
	if p.GraphemeCluster {
		caps = append(caps, "graphemes(?2027)")
	}
	if p.KittyKeyboard {
		caps = append(caps, "CSI-u")
	}
	if p.OSC52 {
		caps = append(caps, "OSC52")
	}
	if p.Wrapper != "" {
		caps = append(caps, "wrapper="+p.Wrapper)
	}
	src := "probed & cached"
	if cached {
		src = "cached"
	}
	return fmt.Sprintf("Level %d (%s: %s) [%s]", p.Level, p.Term, strings.Join(caps, ", "), src)
}

// ── Unexported Level 1..5 Inheritance Hierarchy ──────────────────────────────

// baseRuntime owns the core screen dimensions, resize signal listener,
// Unicode lineBuffer, and 100k+ entry virtualList engine.
type baseRuntime struct {
	profile   termProfile
	winchOnce sync.Once
	resized   atomic.Bool
	focused   atomic.Bool
}

func (b *baseRuntime) initSignals() {
	b.focused.Store(true)
	b.winchOnce.Do(func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGWINCH)
		go func() {
			for range ch {
				b.resized.Store(true)
			}
		}()
	})
}

func (b *baseRuntime) consumeResize() bool {
	return b.resized.Swap(false)
}

// level1Runtime embeds baseRuntime and adds 16/256-colour SGR quantisation
// and ASCII glyph fallback for non-UTF-8 / dumb / Linux-console terminals.
type level1Runtime struct {
	baseRuntime
}

// MonoPalette is the palette for a terminal with no colour. Emphasis that
// would have been colour becomes bold or reverse. Text and Muted stay empty
// on purpose: they are the roles such a terminal shows plainly, and empty is
// how a role is left unstyled. Complete() is false for it by design, so
// loadPalette's fallback never mistakes it for a loaded theme.
func MonoPalette() theme.Palette {
	return theme.Palette{
		Accent: "",
		Bright: "\x1b[1m",
		Text:   "",
		Muted:  "",
		On:     "\x1b[1m",
		Amber:  "\x1b[1m",
		SelBg:  "\x1b[7m",
		Bold:   "\x1b[1m",
		Dim:    "",
		Err:    "\x1b[1m",
	}
}

func (l1 *level1Runtime) quantizePalette(p theme.Palette) theme.Palette {
	if l1.profile.ColorDepth == 0 {
		return MonoPalette()
	}
	if l1.profile.ColorDepth > 16 {
		return p
	}
	quant := func(seq string, isBg bool) string {
		if idx, ok := parse256SGR(seq); ok {
			return ANSI16From256(idx, isBg)
		}
		return seq
	}
	return theme.Palette{
		Accent: quant(p.Accent, false),
		Bright: quant(p.Bright, false),
		Text:   quant(p.Text, false),
		Muted:  quant(p.Muted, false),
		On:     quant(p.On, false),
		Amber:  quant(p.Amber, false),
		SelBg:  quant(p.SelBg, true),
		Bold:   p.Bold,
		Dim:    p.Dim,
		Err:    quant(p.Err, false),
		Page:   quant(p.Page, true),
	}
}

var ASCIIReplacer = strings.NewReplacer(
	"╭", "+", "╮", "+", "╰", "+", "╯", "+",
	"┌", "+", "┐", "+", "└", "+", "┘", "+",
	"─", "-", "━", "=", "│", "|", "┃", "|",
	"▸", ">", "▾", "v", "‹", "<", "›", ">",
	"●", "*", "○", "o", "◉", "(*)", "☐", "[ ]", "☑", "[x]",
	"█", "#", "░", ".", "┃", "|", "◈", "*", "…", "~",
	"✓", "+", "✕", "x", "◆", "*",
	"┏", "+", "┓", "+", "┗", "+", "┛", "+",
	"╔", "+", "╗", "+", "╚", "+", "╝", "+",
	"═", "=", "║", "|", "╌", "-", "╎", "|",
	"┄", "-", "▪", "#", "■", "#", "▶", ">", "·", ".", "▐", "#",
)

func (l1 *level1Runtime) sanitizeGlyphs(s string) string {
	if !l1.profile.ASCIIOnly {
		return s
	}
	return ASCIIReplacer.Replace(s)
}

// level2Runtime embeds level1Runtime and adds alternate screen, SGR mouse
// (?1000h/?1006h), and Bracketed Paste (?2004h) sequences.
type level2Runtime struct {
	level1Runtime
}

func (l2 *level2Runtime) enterSeq() string {
	var b strings.Builder
	if l2.profile.AltScreen {
		b.WriteString(Esc + "?1049h")
	}
	b.WriteString(Esc + "?25l")
	b.WriteString(pageOnSeq())
	b.WriteString(mouseOnSeq())
	if l2.profile.BracketedPaste {
		b.WriteString(Esc + "?2004h")
	}
	b.WriteString(Esc + "2J" + Esc + "H")
	return b.String()
}

func (l2 *level2Runtime) leaveSeq() string {
	var b strings.Builder
	b.WriteString(pageOffSeq())
	if l2.profile.BracketedPaste {
		b.WriteString(Esc + "?2004l")
	}
	if l2.profile.SGRMouse {
		// ?1003l even when it was not asked for: a no-op then, and it
		// never leaves the terminal reporting motion to the shell.
		b.WriteString(Esc + "?1006l" + Esc + "?1003l" + Esc + "?1000l")
	}
	b.WriteString(Esc + "?25h")
	if l2.profile.AltScreen {
		b.WriteString(Esc + "?1049l")
	}
	b.WriteString(Reset)
	return b.String()
}

// level3Runtime embeds level2Runtime and adds ?2026 Synchronized Output
// frame-tearing elimination and 24-bit TrueColor pass-through.
type level3Runtime struct {
	level2Runtime
}

func (l3 *level3Runtime) wrapFrame(frame string) string {
	frame = l3.sanitizeGlyphs(frame)
	if !l3.profile.SyncOutput {
		return frame
	}
	return Esc + "?2026h" + frame + Esc + "?2026l"
}

// level4Runtime embeds level3Runtime and adds Mode 2027 Unicode grapheme
// clustering, Kitty CSI-u keyboard disambiguation, and OSC 52 clipboard copy.
type level4Runtime struct {
	level3Runtime
}

func (l4 *level4Runtime) enterSeq() string {
	s := l4.level2Runtime.enterSeq()
	if l4.profile.GraphemeCluster {
		s += Esc + "?2027h"
	}
	return s
}

func (l4 *level4Runtime) leaveSeq() string {
	var prefix string
	if l4.profile.GraphemeCluster {
		prefix += Esc + "?2027l"
	}
	return prefix + l4.level2Runtime.leaveSeq()
}

// level5Runtime embeds level4Runtime and adds multiplexer/editor awareness
// (tmux DCS passthrough and terminal focus-in auto-refresh).
type level5Runtime struct {
	level4Runtime
}

func (l5 *level5Runtime) enterSeq() string {
	s := l5.level4Runtime.enterSeq()
	if l5.profile.FocusEvents {
		s += Esc + "?1004h"
	}
	return s
}

func (l5 *level5Runtime) leaveSeq() string {
	var prefix string
	if l5.profile.FocusEvents {
		prefix += Esc + "?1004l"
	}
	return prefix + l5.level4Runtime.leaveSeq()
}

var rt = func() *level5Runtime {
	r := &level5Runtime{}
	r.profile = loadOrProbeTermProfile(false)
	r.initSignals()
	return r
}()

// ── 256 -> 16 Colour Quantiser Helpers ──────────────────────────────────────

func parse256SGR(seq string) (idx int, ok bool) {
	if !strings.HasPrefix(seq, "\x1b[") || !strings.HasSuffix(seq, "m") {
		return 0, false
	}
	body := seq[2 : len(seq)-1]
	parts := strings.Split(body, ";")
	if len(parts) != 3 || (parts[0] != "38" && parts[0] != "48") || parts[1] != "5" {
		return 0, false
	}
	n, err := strconv.Atoi(parts[2])
	return n, err == nil
}

func ANSI16From256(idx int, isBg bool) string {
	base := 37
	if isBg {
		base = 40
	}
	switch {
	case idx == 237 || idx == 236 || idx == 238:
		if isBg {
			return "\x1b[100m"
		}
		return "\x1b[90m"
	case idx == 114:
		return "\x1b[92m"
	case idx == 214:
		return "\x1b[93m"
	case idx == 203:
		return "\x1b[91m"
	case idx == 141 || idx == 183:
		return "\x1b[95m"
	case idx == 245:
		return "\x1b[90m"
	default:
		return fmt.Sprintf("\x1b[%dm", base)
	}
}

// HoverWanted reports whether Mint asks the terminal for motion reports.
func HoverWanted() bool {
	// Hover redraws the screen as the pointer moves, which a screen
	// reader reads out: with MIN_ACCESSIBLE the screen changes only on a
	// key.
	if v := util.Getenv("MIN_ACCESSIBLE"); v != "" && v != "0" {
		return false
	}
	return rt.profile.SGRMouse && !mouseOff.Load() && util.Getenv("MIN_HOVER") != "0"
}

// The terminal's own background.
//
// A program draws in whole cells, but a terminal's window is seldom a
// whole number of them, and most add a little padding: a strip round the
// edge that no program can draw on, in the terminal's own background. On
// a theme that paints its page that strip would frame the page in another
// colour. So while such a theme is on, the terminal is asked to make its
// own background the page's (OSC 11), and to put its own back when the
// screen is left (OSC 111). A terminal that knows neither ignores both.

var page struct {
	sync.Mutex
	rgb  [3]int
	want bool // a theme that paints its page is on
	sent bool // the terminal has been asked for it
}

// SetPageColour says what the page of the theme in use is (red, green and
// blue), or with nil that the theme leaves the background to the
// terminal. On a screen already taken over the terminal is told at once.
func SetPageColour(rgb *[3]int) {
	page.Lock()
	if rgb == nil {
		page.want = false
	} else {
		page.want, page.rgb = true, *rgb
	}
	page.Unlock()
	if screenActive {
		if s := pageOnSeq(); s != "" {
			Out(s)
		} else {
			Out(pageOffSeq())
		}
	}
}

// pageOnSeq asks the terminal for the page as its background: "" when
// the theme paints none, or there are no colours.
func pageOnSeq() string {
	page.Lock()
	defer page.Unlock()
	if !page.want || rt.profile.ColorDepth == 0 || util.Getenv("MIN_PAGE") == "0" {
		return ""
	}
	page.sent = true
	return fmt.Sprintf(Esc[:1]+"]11;rgb:%02x/%02x/%02x"+Esc[:1]+"\\", page.rgb[0], page.rgb[1], page.rgb[2])
}

// pageOffSeq gives the terminal its own background back, if it was
// asked for another.
func pageOffSeq() string {
	page.Lock()
	defer page.Unlock()
	if !page.sent {
		return ""
	}
	page.sent = false
	return Esc[:1] + "]111" + Esc[:1] + "\\"
}

// mouseOff is set while the program has given the mouse back to the
// terminal (SetMouse).
var mouseOff atomic.Bool

// mouseOnSeq asks the terminal for mouse reports, as the profile allows
// and SetMouse has it: "" when they are off.
func mouseOnSeq() string {
	if !rt.profile.SGRMouse || mouseOff.Load() {
		return ""
	}
	s := Esc + "?1000h"
	if HoverWanted() {
		// Every motion, button held or not: hover and pressed looks.
		s += Esc + "?1003h"
	}
	return s + Esc + "?1006h"
}

// SetMouse takes the mouse (on), or gives it back to the terminal (off),
// so the terminal's own select and copy work again. It acts at once on a
// screen already taken over, and on every one taken over after. Clicks,
// the wheel and hover all stop while it is off. Mouse is on to start.
func SetMouse(on bool) {
	if mouseOff.Load() == !on {
		return
	}
	if !on && screenActive && rt.profile.SGRMouse {
		Out(Esc + "?1006l" + Esc + "?1003l" + Esc + "?1000l")
	}
	mouseOff.Store(!on)
	if on && screenActive {
		Out(mouseOnSeq())
	}
}

// MouseOn reports whether the program has the mouse: the terminal can
// report it (the profile) and SetMouse has not given it back.
func MouseOn() bool { return rt.profile.SGRMouse && !mouseOff.Load() }
