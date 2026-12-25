package modules

import "slices"

// everyOption are the options any effect takes: how much of its sound is
// joined to what went in, and how loud what comes out is.
var everyOption = []string{"amp", "mix"}

// options are what each effect of a known module can be told, sorted, but
// for everyOption. An effect says nothing of an option it does not know
// (it is given it, and passes it over), so this is how a misspelt one is
// told of.
var options = map[string][]string{
	"autotuner":   {"formant_ratio", "grains_period", "max_formant_ratio", "min_freq", "note", "retune", "strength", "time_dispersion", "transpose"},
	"band_eq":     {"db", "freq", "res"},
	"bitcrusher":  {"bits", "cutoff", "sample_rate"},
	"bpf":         {"centre", "res"},
	"compressor":  {"clamp_time", "relax_time", "slope_above", "slope_below", "threshold"},
	"distortion":  {"distort"},
	"echo":        {"decay", "max_phase", "phase"},
	"eq":          {"high", "high_freq", "high_note", "high_q", "high_shelf", "high_shelf_freq", "high_shelf_note", "high_shelf_slope", "low", "low_freq", "low_note", "low_q", "low_shelf", "low_shelf_freq", "low_shelf_note", "low_shelf_slope", "mid", "mid_freq", "mid_note", "mid_q"},
	"filter":      {"high_cut", "low_cut", "res"},
	"flanger":     {"decay", "delay", "depth", "feedback", "invert_flange", "invert_wave", "max_delay", "phase", "phase_offset", "pulse_width", "stereo_invert_wave", "wave"},
	"gverb":       {"damp", "dry", "max_room", "pre_damp", "ref_level", "release", "room", "spread", "tail_level"},
	"hpf":         {"cutoff"},
	"ixi_techno":  {"cutoff_max", "cutoff_min", "phase", "phase_offset", "res"},
	"krush":       {"cutoff", "gain", "res"},
	"level":       {},
	"lpf":         {"cutoff"},
	"mono":        {"pan"},
	"nbpf":        {"centre", "res"},
	"nhpf":        {"cutoff"},
	"nlpf":        {"cutoff"},
	"normaliser":  {"level"},
	"nrbpf":       {"centre", "res"},
	"nrhpf":       {"cutoff", "res"},
	"nrlpf":       {"cutoff", "res"},
	"octaver":     {"sub_amp", "subsub_amp", "super_amp"},
	"pan":         {"pan"},
	"panslicer":   {"invert_wave", "pan_max", "pan_min", "phase", "phase_offset", "prob_pos", "probability", "pulse_width", "seed", "smooth", "smooth_down", "smooth_up", "wave"},
	"ping_pong":   {"feedback", "max_phase", "pan_start", "phase"},
	"pitch_shift": {"pitch", "pitch_dis", "quality", "time_dis", "window_size"},
	"rbpf":        {"centre", "res"},
	"reverb":      {"damp", "room"},
	"rhpf":        {"cutoff", "res"},
	"ring_mod":    {"freq", "mod_amp"},
	"rlpf":        {"cutoff", "res"},
	"slicer":      {"amp_max", "amp_min", "invert_wave", "phase", "phase_offset", "prob_pos", "probability", "pulse_width", "seed", "smooth", "smooth_down", "smooth_up", "wave"},
	"tanh":        {"krunch"},
	"tremolo":     {"depth", "invert_wave", "phase", "phase_offset", "pulse_width", "wave"},
	"vowel":       {"voice", "vowel_sound"},
	"whammy":      {"deltime", "grainsize", "max_delay_time", "pre_amp", "transpose"},
	"wobble":      {"cutoff_max", "cutoff_min", "filter", "invert_wave", "phase", "phase_offset", "prob_pos", "probability", "pulse_width", "res", "seed", "smooth", "smooth_down", "smooth_up", "wave"},
}

// Options are the options the effect called name takes, sorted; known is
// false for an effect of no module susynth knows, of which it cannot say.
func Options(name string) (names []string, known bool) {
	own, known := options[name]
	if !known {
		return nil, false
	}
	names = append(slices.Clone(own), everyOption...)
	slices.Sort(names)
	return names, true
}
