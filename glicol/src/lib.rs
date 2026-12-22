//! Glicol's engine behind a plain C interface.
//!
//! susynth-glicol compiles this crate to WebAssembly (wasm32-wasip1) and runs
//! it inside wazero. The host calls the `gl_*` functions below; nothing here
//! calls out, so the engine can make sound and nothing else.
//!
//! There are two engines. `main` is the one that is heard. `scratch` takes
//! each change first: code that does not parse, or names a sample or a
//! reference that is not there, is refused with its message and `main` goes
//! on playing what it had.
//!
//! All calls come from one thread.

use std::cell::RefCell;
use std::collections::{HashMap, HashSet};

#[cfg(not(target_arch = "wasm32"))]
pub mod tools;
pub mod ver;
use ver::{Chains, Engine, EngineError};

/// Frames in one block. Glicol renders whole blocks only.
pub const BLOCK: usize = 128;

struct Host {
    main: Engine<BLOCK>,
    scratch: Engine<BLOCK>,
    out: [f32; BLOCK * 2],
    err: Vec<u8>,
    // The chains that are heard (those whose names do not start with ~), in
    // the order of their names, and each one's own sound for the last block.
    chains: Vec<String>,
    names: Vec<u8>,
    taps: Vec<f32>,
    // The code `main` will take with the next change, read for its notes.
    next_ast: Option<Chains>,
    // Code `main` has yet to be given: a Glicol that takes code in the
    // moment it is given is given it with the block it is to land on.
    held: Option<String>,
    // Every seq whose notes are played, and the notes of the last block.
    seqs: Vec<SeqTap>,
    voices: Vec<u8>,
    notes: Vec<f32>,
    // What `~input` plays in the next block: the left channel's frames,
    // then the right's. Silence until the host writes it.
    input: Vec<f32>,
    // Notes played by hand, for the next block: LIVE buses of BLOCK frames
    // each for where a note starts (2^((note-60)/12) on its frame, as a seq
    // marks one), then LIVE more for how loud each bus's notes are. The
    // nodes are `main`'s `~midi_note1`… and `~midi_level1`…
    live: Vec<f32>,
    live_nodes: Vec<petgraph::graph::NodeIndex>,
    changed: bool,
    generation: u32,
    sr: u32,
    bpm: f32,
    seed: u32,
    clock: usize,
}

impl Host {
    fn new() -> Self {
        let mut h = Host {
            main: Engine::new(),
            scratch: Engine::new(),
            out: [0.0; BLOCK * 2],
            err: Vec::new(),
            chains: Vec::new(),
            names: Vec::new(),
            taps: Vec::new(),
            next_ast: None,
            held: None,
            seqs: Vec::new(),
            voices: Vec::new(),
            notes: Vec::new(),
            input: vec![0.0; BLOCK * 2],
            live: vec![0.0; LIVE * 2 * BLOCK],
            live_nodes: Vec::new(),
            changed: false,
            generation: 0,
            sr: 44100,
            bpm: 120.0,
            seed: 42,
            clock: 0,
        };
        // The host decides when a change lands; Glicol's own wait for the
        // next bar is turned off.
        h.main.livecoding = false;
        h.scratch.livecoding = false;
        h.live_nodes = add_live(&mut h.main);
        add_live(&mut h.scratch);
        h
    }
}

/// How many notes played by hand can sound at once: each has a bus for
/// where it starts and one for how loud it is.
pub const LIVE: usize = 4;

/// Gives an engine the buses that notes played by hand come in on, as
/// Glicol gives itself `~input`: chains it can name (`~midi_note1 >>
/// sawsynth 0.01 0.2 >> mul ~midi_level1`) whose sound the host writes.
/// They are not chains of the code, so no change of code takes them away.
fn add_live(e: &mut Engine<BLOCK>) -> Vec<petgraph::graph::NodeIndex> {
    let mut nodes = Vec::new();
    for kind in ["note", "level"] {
        for k in 1..=LIVE {
            let node = e.context.add_stereo_node(ver::glicol_synth::Pass {});
            e.index_info.insert(format!("~midi_{kind}{k}"), vec![node]);
            nodes.push(node);
        }
    }
    nodes
}

/// A `seq` that plays something: where it is in the graph, what plays its
/// notes (the node after it) and which heard chains its notes are heard in.
struct SeqTap {
    node: petgraph::graph::NodeIndex,
    owners: Vec<u32>,
    pitch: Pitch,
}

/// Where a note's pitch comes from.
#[derive(Clone, Copy)]
enum Pitch {
    /// the tapped value is 2^((note-60)/12), as a seq writes it
    Tap,
    /// an oscillator at this frequency, switched on by the seq's envelope
    Hz(f32),
}

impl Pitch {
    fn note(self, v: f32) -> f32 {
        let hz = |f: f32| 69.0 + 12.0 * (f / 440.0).log2();
        match self {
            Pitch::Tap => 60.0 + 12.0 * v.log2(),
            Pitch::Hz(f) => hz(f),
        }
    }
}

/// What a chain's signal is, as far as notes go: a seq's triggers (scaled
/// by numbers), an envelope those triggers start, or something else.
#[derive(Clone)]
enum Kind {
    Gate { key: String, at: usize, k: f32 },
    Env { key: String, at: usize, len: f32 },
    Other,
}

/// What chain `key` carries, following `~ref >> ...` (Glicol's get) back.
fn kind(ast: &Chains, key: &str, seen: &mut HashSet<String>) -> Kind {
    let Some(nodes) = ast.get(key) else { return Kind::Other };
    if !seen.insert(key.to_string()) {
        return Kind::Other; // a loop
    }
    let mut k = Kind::Other;
    for (i, n) in nodes.iter().enumerate() {
        let name = n.name.as_str();
        k = match (name, k) {
            ("speed", Kind::Other) if i == 0 => Kind::Other,
            ("seq", Kind::Other) if nodes[..i].iter().all(|n| n.name == "speed") => Kind::Gate { key: key.to_string(), at: i, k: 1.0 },
            ("get", Kind::Other) if i == 0 => match &n.first_ref {
                Some(r) => kind(ast, r, seen),
                _ => Kind::Other,
            },
            ("mul", Kind::Gate { key, at, k }) => match n.num(0) {
                Some(x) if x > 0.0 => Kind::Gate { key, at, k: k * x },
                _ => Kind::Other,
            },
            ("mul", e @ Kind::Env { .. }) if n.num(0).is_some() => e,
            // an envelope with another added (the start-up twin a song
            // takes away: envperc fires once when the song starts) is
            // still the envelope its seq starts
            ("add", e @ Kind::Env { .. }) => e,
            ("envperc", Kind::Gate { key, at, .. }) => match (n.num(0), n.num(1)) {
                (Some(a), Some(d)) => Kind::Env { key, at, len: a + d },
                _ => Kind::Other,
            },
            _ => Kind::Other,
        };
        if matches!(k, Kind::Other) && !(name == "speed" && i == 0) {
            return Kind::Other;
        }
    }
    k
}

/// Sources a seq's envelope can switch on: `sin 48 >> mul ~kickenv` plays
/// a note at 48 Hz each time ~kickenv's seq fires; noise is a hit.
const OSCILLATORS: &[&str] = &["sin", "saw", "squ", "tri"];
const NOISES: &[&str] = &["noiz", "noise"];

/// Nodes that turn a seq's notes into sound. A seq followed by one (with
/// only muls between) plays notes; followed by anything else, or by
/// nothing, it is steering something.
const VOICES: &[&str] = &["sawsynth", "squsynth", "trisynth", "sp", "bd", "sn", "hh", "psampler"];

/// Finds the seqs that play notes in `ast`, as `main` has laid it out, and
/// the heard chains (`chains`, in order) each one is heard in. Also returns
/// each seq's voice, one a line: the node that plays it, and for `sp` the
/// sample (`sp:808bd`).
fn find_seqs(ast: &Chains, main: &Engine<BLOCK>, chains: &[String]) -> (Vec<SeqTap>, Vec<u8>) {
    let refs: HashMap<&str, Vec<&String>> = ast.iter().map(|(k, nodes)| (k.as_str(), nodes.iter().flat_map(|n| &n.refs).collect())).collect();
    // every chain each heard chain reaches
    let reach: Vec<HashSet<&str>> = chains
        .iter()
        .map(|c| {
            let mut seen = HashSet::new();
            let mut todo = vec![c.as_str()];
            while let Some(x) = todo.pop() {
                if seen.insert(x) {
                    for r in refs.get(x).into_iter().flatten() {
                        // ~t.. is every chain whose name begins with ~t, as
                        // Glicol's mix has it
                        match r.strip_suffix("..") {
                            Some(p) => todo.extend(ast.keys().map(|k| k.as_str()).filter(|k| k.starts_with(p))),
                            None => todo.push(r.as_str()),
                        }
                    }
                }
            }
            seen
        })
        .collect();
    let mut keys: Vec<&String> = ast.keys().collect();
    keys.sort();
    let (mut seqs, mut voices) = (Vec::new(), Vec::<String>::new());
    for key in keys {
        let code = &ast[key];
        let names: Vec<&String> = code.iter().map(|n| &n.name).collect();
        let Some(nodes) = main.index_info.get(key) else { continue };
        if nodes.len() != names.len() {
            continue; // laid out in a way this does not follow
        }
        for (i, name) in names.iter().enumerate() {
            if *name != "seq" {
                continue;
            }
            // the voice: right after the seq, or after muls that scale its
            // notes (seq ~a >> mul 1.5 >> sp \guitar plays them a fifth up)
            let Some(v) = (i + 1..names.len()).find(|&j| names[j] != "mul") else { continue };
            let next = names[v];
            if !VOICES.contains(&next.as_str()) {
                continue;
            }
            let owners: Vec<u32> = (0..chains.len() as u32)
                .filter(|&c| reach[c as usize].contains(key.as_str()))
                .collect();
            if owners.is_empty() {
                continue;
            }
            let mut voice = next.clone();
            if next == "sp" {
                if let Some(s) = &code[v].sample {
                    voice = format!("sp:{}", s.trim_start_matches('\\'));
                }
            }
            // a synth's attack and decay: how long its notes last
            if let (Some(a), Some(d)) = (code[v].num(0), code[v].num(1)) {
                if next.ends_with("synth") {
                    voice = format!("{voice}\t{}", a + d);
                }
            }
            // what reaches the voice: the notes as they are played
            seqs.push(SeqTap { node: nodes[v - 1], owners, pitch: Pitch::Tap });
            voices.push(voice);
        }
    }
    // A sound made from an oscillator or noise, switched on by a seq's
    // envelope: ~e: ~gate >> envperc 0.001 0.1, then sin 48 >> mul ~e. Its
    // notes are the seq's, at the oscillator's pitch.
    let mut keys: Vec<&String> = ast.keys().collect();
    keys.sort();
    for key in keys {
        let code = &ast[key];
        let Some(src) = code.first().map(|n| &n.name) else { continue };
        let osc = OSCILLATORS.contains(&src.as_str());
        if !osc && !NOISES.contains(&src.as_str()) {
            continue;
        }
        // the first mul by an envelope a seq starts
        let env = code.iter().skip(1).find_map(|n| match (n.name.as_str(), &n.first_ref) {
            ("mul", Some(r)) => match kind(ast, r, &mut HashSet::new()) {
                Kind::Env { key, at, len } => Some((key, at, len)),
                _ => None,
            },
            _ => None,
        });
        let Some((gkey, at, len)) = env else { continue };
        let owners: Vec<u32> = (0..chains.len() as u32).filter(|&c| reach[c as usize].contains(key.as_str())).collect();
        if owners.is_empty() {
            continue;
        }
        // a fixed frequency is the note; anything else (noise, a kick's
        // sweep, a seq's triggers, which hold no pitch between notes) is a
        // hit, at the seq's note
        let pitch = match code[0].num(0) {
            Some(f) if osc && f > 0.0 => Pitch::Hz(f),
            _ => Pitch::Tap,
        };
        let Some(node) = main.index_info.get(&gkey).and_then(|n| n.get(at)) else { continue };
        seqs.push(SeqTap { node: *node, owners, pitch });
        voices.push(format!("{src}\t{len}"));
    }
    (seqs, voices.join("\n").into_bytes())
}

thread_local! {
    static HOST: RefCell<Host> = RefCell::new(Host::new());
}

fn with<R>(f: impl FnOnce(&mut Host) -> R) -> R {
    HOST.with(|h| f(&mut h.borrow_mut()))
}

/// The message for an error, as `line<TAB>column<TAB>words`. Line and column
/// count from 1; both are 0 when the error has no place in the code.
#[cfg_attr(not(feature = "v0134"), allow(unused_variables))]
fn describe(e: EngineError, code: &str) -> String {
    match e {
        EngineError::ParsingError(v) => {
            let (line, col) = match v.line_col {
                pest::error::LineColLocation::Pos(p) => p,
                pest::error::LineColLocation::Span(p, _) => p,
            };
            let words = match &v.variant {
                pest::error::ErrorVariant::ParsingError {
                    positives,
                    negatives,
                } => {
                    if positives.is_empty() && negatives.is_empty() {
                        "this is not Glicol".to_string()
                    } else if negatives.is_empty() {
                        format!("expected {positives:?}")
                    } else {
                        format!("expected {positives:?}, and not {negatives:?}")
                    }
                }
                pest::error::ErrorVariant::CustomError { message } => message.clone(),
            };
            format!("{line}\t{col}\t{words}")
        }
        EngineError::NonExistReference(name) => {
            format!("0\t0\tthere is no chain called {name}")
        }
        #[cfg(not(feature = "next"))]
        EngineError::NonExsitSample(name) => {
            format!("0\t0\tthere is no sample called {name}")
        }
        #[cfg(feature = "next")]
        EngineError::NonExistSample(name) => {
            format!("0\t0\tthere is no sample called {name}")
        }
        #[cfg(feature = "v0134")]
        EngineError::BadNode(chain, node, why) => {
            let line = node_line(code, &chain, &node);
            format!("{line}\t0\t{node}: {why}")
        }
    }
}

/// The line (from 1) of a node in a chain: the first line that has the
/// node's word, from the line that names the chain. 0 when it is not found.
#[cfg(feature = "v0134")]
fn node_line(code: &str, chain: &str, node: &str) -> usize {
    let is_word = |l: &str, w: &str| {
        l.match_indices(w).any(|(i, _)| {
            let before = l[..i].chars().next_back();
            let after = l[i + w.len()..].chars().next();
            !before.is_some_and(|c| c.is_alphanumeric() || c == '_' || c == '~')
                && !after.is_some_and(|c| c.is_alphanumeric() || c == '_')
        })
    };
    let mut inside = false;
    for (i, l) in code.lines().enumerate() {
        let l = l.split("//").next().unwrap_or("");
        if !inside {
            inside = l.trim_start().strip_prefix(chain).is_some_and(|r| r.trim_start().starts_with(':'));
        }
        if inside && is_word(l, node) {
            return i + 1;
        }
    }
    0
}

/// Room for `len` bytes inside the engine's memory, for the host to write
/// code, names and samples into. Give it back with `gl_free`.
#[no_mangle]
pub extern "C" fn gl_alloc(len: usize) -> *mut u8 {
    let mut v = Vec::<u8>::with_capacity(len.max(1));
    let p = v.as_mut_ptr();
    std::mem::forget(v);
    p
}

/// Gives back what `gl_alloc` gave.
///
/// # Safety
/// `ptr` and `len` must be those of one `gl_alloc` call, not yet freed.
#[no_mangle]
pub unsafe extern "C" fn gl_free(ptr: *mut u8, len: usize) {
    drop(Vec::from_raw_parts(ptr, 0, len.max(1)));
}

/// Starts again from nothing: no code, no samples, the given sample rate,
/// tempo and random seed.
#[no_mangle]
pub extern "C" fn gl_init(sample_rate: u32, bpm: f32, seed: u32) {
    fixed_filters(false);
    with(|h| {
        *h = Host::new();
        (h.sr, h.bpm, h.seed) = (sample_rate, bpm, seed);
        for e in [&mut h.main, &mut h.scratch] {
            e.set_sr(sample_rate as usize);
            e.set_bpm(bpm);
            e.set_seed(seed as usize);
        }
    })
}

/// Forgets the code and starts the clock again from nothing, keeping the
/// sample rate, the tempo, the seed and every sample added.
#[no_mangle]
pub extern "C" fn gl_clear() {
    with(|h| {
        let samples = h.main.samples_dict.clone();
        let (sr, bpm, seed, wait) = (h.sr, h.bpm, h.seed, h.main.livecoding);
        *h = Host::new();
        (h.sr, h.bpm, h.seed) = (sr, bpm, seed);
        for e in [&mut h.main, &mut h.scratch] {
            e.set_sr(sr as usize);
            e.set_bpm(bpm);
            e.set_seed(seed as usize);
            e.samples_dict.clone_from(&samples);
        }
        h.main.livecoding = wait;
        // The chains are gone: the host must read their names again.
        h.generation = h.generation.wrapping_add(0x10000);
    })
}

/// Fails, as Glicol does when it meets something it was not written for,
/// so the host can be tested on what it does then. Nothing else calls it.
#[no_mangle]
pub extern "C" fn gl_fail() {
    panic!("gl_fail was called");
}

/// Only the Glicol kept here (0.13.4) has both ways of filtering: 0.13.5
/// is before the fix, and Glicol's repository has it always.
fn fixed_filters(on: bool) {
    #[cfg(feature = "v0134")]
    ver::glicol_synth::filter::set_fixed_filters(on);
    #[cfg(not(feature = "v0134"))]
    let _ = on;
}

/// The Glicol this was built on (`0.13.4`), for the host to check it has
/// the engine it asked for: where the words are, and how many bytes.
#[no_mangle]
pub extern "C" fn gl_version() -> *const u8 {
    ver::VERSION.as_ptr()
}

/// The length of `gl_version` in bytes.
#[no_mangle]
pub extern "C" fn gl_version_len() -> u32 {
    ver::VERSION.len() as u32
}

/// Says how `hpf` and `lpf` filter: as Glicol's fix of December 2026 has
/// them (1), or as every release up to 0.13.5 does, where `hpf` lets the
/// bass through and louder (0, and what `gl_init` leaves: code plays as it
/// did where it was written). It takes effect with the next block.
#[no_mangle]
pub extern "C" fn gl_fixed_filters(on: u32) {
    fixed_filters(on != 0);
}

/// Says when new code is taken in while other code plays: at the next bar
/// line of Glicol's own clock (1, Glicol's way: a new `seq` then starts in
/// step with those already playing), or with the next block (0).
#[no_mangle]
pub extern "C" fn gl_wait_for_bar(wait: u32) {
    with(|h| h.main.livecoding = wait != 0)
}

/// Frames in one block from `gl_process`.
#[no_mangle]
pub extern "C" fn gl_block() -> u32 {
    BLOCK as u32
}

/// Changes the tempo, from the next block on.
#[no_mangle]
pub extern "C" fn gl_set_bpm(bpm: f32) {
    with(|h| {
        h.bpm = bpm;
        h.main.set_bpm(bpm);
        h.scratch.set_bpm(bpm);
    })
}

/// Takes new code. Returns 0 when it is good, and the next `gl_process`
/// plays it. Otherwise returns the length of the message at `gl_error`, and
/// what was playing carries on unchanged.
///
/// # Safety
/// `ptr` must point to `len` bytes of UTF-8.
#[no_mangle]
pub unsafe extern "C" fn gl_update(ptr: *const u8, len: usize) -> u32 {
    let bytes = std::slice::from_raw_parts(ptr, len);
    with(|h| {
        h.err.clear();
        let code = match std::str::from_utf8(bytes) {
            Ok(c) => c,
            Err(_) => {
                h.err.extend_from_slice(b"0\t0\tthe code is not UTF-8 text");
                return h.err.len() as u32;
            }
        };
        if let Err(e) = ver::try_code(&mut h.scratch, code) {
            h.err.extend_from_slice(describe(e, code).as_bytes());
            return h.err.len() as u32;
        }
        if ver::TAKES_ITSELF {
            ver::give(&mut h.main, code);
        } else {
            h.held = Some(code.to_string());
        }
        h.next_ast = ver::chains(code);
        h.changed = true;
        0
    })
}

/// Where the last refused change's message is. Its length is what
/// `gl_update` returned.
#[no_mangle]
pub extern "C" fn gl_error() -> *const u8 {
    with(|h| h.err.as_ptr())
}

/// Renders one block and returns where it is: `gl_block()` frames of
/// interleaved stereo, 32-bit floats. The memory is the engine's and is
/// written again by the next call.
///
/// Each heard chain's own sound for the same block is at `gl_taps`; the
/// chains add up to this block.
#[no_mangle]
pub extern "C" fn gl_process() -> *const f32 {
    with(|h| {
        // Glicol takes new code in with this block, or, when it waits for
        // the bar, with the block that reaches the next bar line of its
        // clock. This is its own test, kept in step here because Glicol does
        // not say when it has taken a change.
        let bar = ((240.0 / h.bpm * h.sr as f32) as usize).max(1);
        let takes = h.changed && (!h.main.livecoding || (h.clock + BLOCK) % bar <= BLOCK);
        h.clock += BLOCK;
        if takes {
            if let Some(code) = h.held.take() {
                ver::give(&mut h.main, &code);
            }
        }
        for (k, node) in h.live_nodes.iter().enumerate() {
            let from = &h.live[k * BLOCK..(k + 1) * BLOCK];
            if let Some(data) = h.main.context.graph.node_weight_mut(*node) {
                for buf in data.buffers.iter_mut() {
                    buf.copy_from_slice(from);
                }
            }
        }
        // a note starts once: its bus is silent again for the block after
        h.live[..LIVE * BLOCK].fill(0.0);
        let (l, r) = h.input.split_at(BLOCK);
        let bufs = ver::block(&mut h.main, l, r);
        let (l, r) = (&bufs[0], &bufs[1]);
        for i in 0..BLOCK {
            h.out[2 * i] = l[i];
            h.out[2 * i + 1] = r[i];
        }
        if takes {
            // The chains may differ.
            h.changed = false;
            h.chains = h
                .main
                .index_info
                .keys()
                .filter(|k| !k.contains('~'))
                .cloned()
                .collect();
            h.chains.sort();
            h.names = h.chains.join("\n").into_bytes();
            h.taps.resize(h.chains.len() * BLOCK * 2, 0.0);
            if let Some(ast) = h.next_ast.take() {
                (h.seqs, h.voices) = find_seqs(&ast, &h.main, &h.chains);
            }
            h.generation = h.generation.wrapping_add(1);
        }
        // A seq marks each note it plays with one sample that is not 0:
        // 2^((note-60)/12), where its voice starts the note.
        h.notes.clear();
        for (s, seq) in h.seqs.iter().enumerate() {
            let Some(data) = h.main.context.graph.node_weight(seq.node) else { continue };
            let Some(buf) = data.buffers.first() else { continue };
            for (i, &v) in buf.iter().enumerate().take(BLOCK) {
                if v > 0.0 && v.is_finite() {
                    let note = seq.pitch.note(v);
                    for &c in &seq.owners {
                        h.notes.extend_from_slice(&[c as f32, i as f32, note, s as f32]);
                    }
                }
            }
        }
        for (c, name) in h.chains.iter().enumerate() {
            let tap = &mut h.taps[c * BLOCK * 2..(c + 1) * BLOCK * 2];
            let Some(end) = h.main.index_info.get(name).and_then(|chain| chain.last()) else {
                tap.fill(0.0);
                continue;
            };
            // A chain that ends in one channel is heard on both, as Glicol's
            // own output has it.
            let bufs = &h.main.context.graph[*end].buffers;
            let (l, r) = (&bufs[0], bufs.get(1).unwrap_or(&bufs[0]));
            for i in 0..BLOCK {
                tap[2 * i] = l[i];
                tap[2 * i + 1] = r[i];
            }
        }
        h.out.as_ptr()
    })
}

/// Where the next block's input is: `gl_block()` frames of the left
/// channel, then as many of the right. `~input` in the code plays it. It
/// keeps what was written until it is written again.
#[no_mangle]
pub extern "C" fn gl_input() -> *mut f32 {
    with(|h| h.input.as_mut_ptr())
}

/// Where the notes played by hand in the next block are written: `LIVE`
/// buses of `gl_block()` frames for where each starts, a frame of
/// 2^((note-60)/12) as a seq marks a note, then `LIVE` buses for how loud
/// each bus's notes are. The code plays them as `~midi_note1` to
/// `~midi_note4` and `~midi_level1` to `~midi_level4`. The starts are
/// cleared once a block has played them; the levels stay as written.
#[no_mangle]
pub extern "C" fn gl_live() -> *mut f32 {
    with(|h| h.live.as_mut_ptr())
}

/// How many buses of each kind `gl_live` has.
#[no_mangle]
pub extern "C" fn gl_live_count() -> u32 {
    LIVE as u32
}

/// Sets a node's number while it plays, as Glicol's own messages do:
/// `chain,node,param,value`, where node counts the chain's nodes from 0
/// and param the node's numbers from 0. Returns 0 when it is done, and
/// otherwise the length of the message at `gl_error`. The code is not
/// changed: the number lasts until the code sets that node again.
///
/// # Safety
/// `ptr` must point to `len` bytes.
#[no_mangle]
pub unsafe extern "C" fn gl_send(ptr: *const u8, len: usize) -> u32 {
    let bytes = std::slice::from_raw_parts(ptr, len);
    with(|h| {
        h.err.clear();
        let msg = String::from_utf8_lossy(bytes);
        let parts: Vec<&str> = msg.split(',').map(|p| p.trim()).collect();
        let fail = |h: &mut Host, why: String| {
            h.err.extend_from_slice(why.as_bytes());
            h.err.len() as u32
        };
        let [chain, node, param, value] = parts.as_slice() else {
            return fail(h, "a message is chain,node,param,value".into());
        };
        let Some(nodes) = h.main.index_info.get(*chain) else {
            return fail(h, format!("there is no chain called {chain}"));
        };
        let Ok(node) = node.parse::<usize>() else {
            return fail(h, format!("{node} is not a node's place in the chain (0 is the first)"));
        };
        if node >= nodes.len() {
            return fail(h, format!("{chain} has {} node(s); there is no node {node}", nodes.len()));
        }
        let Ok(param) = param.parse::<u8>() else {
            return fail(h, format!("{param} is not a number's place in the node (0 is the first)"));
        };
        let Ok(v) = value.parse::<f32>() else {
            return fail(h, format!("{value} is not a number"));
        };
        if !v.is_finite() {
            return fail(h, format!("{value} is not a number that can be played"));
        }
        h.main.send_msg(&format!("{chain},{node},{param},{v}"));
        0
    })
}

/// A number that changes each time a block takes in new code: the host
/// reads the chains' names again when it does.
#[no_mangle]
pub extern "C" fn gl_generation() -> u32 {
    with(|h| h.generation)
}

/// How many chains are heard.
#[no_mangle]
pub extern "C" fn gl_chain_count() -> u32 {
    with(|h| h.chains.len() as u32)
}

/// The heard chains' names, in order, with a newline between.
#[no_mangle]
pub extern "C" fn gl_chain_names() -> *const u8 {
    with(|h| h.names.as_ptr())
}

/// The length of `gl_chain_names` in bytes.
#[no_mangle]
pub extern "C" fn gl_chain_names_len() -> u32 {
    with(|h| h.names.len() as u32)
}

/// Each chain's own sound for the last block, one after another in the
/// order of `gl_chain_names`: `gl_block()` frames of interleaved stereo
/// each.
#[no_mangle]
pub extern "C" fn gl_taps() -> *const f32 {
    with(|h| h.taps.as_ptr())
}

/// How many notes the last block started (each one heard chain's: a seq
/// heard in two chains gives two). They are at `gl_notes`.
#[no_mangle]
pub extern "C" fn gl_note_count() -> u32 {
    with(|h| (h.notes.len() / 4) as u32)
}

/// The last block's notes, four numbers each: the heard chain (its place
/// in `gl_chain_names`), the frame in the block it starts on, the MIDI note
/// (it may have a fraction) and the seq that played it (its line in
/// `gl_voices`).
#[no_mangle]
pub extern "C" fn gl_notes() -> *const f32 {
    with(|h| h.notes.as_ptr())
}

/// What plays each seq's notes, one a line, in the order `gl_notes`
/// counts them: the node after the seq (`sawsynth`, `bd`…), and for `sp`
/// the sample too (`sp:808bd`). A synth's line also has, after a tab, how
/// long its notes sound in seconds (its attack and decay). Read again when
/// `gl_generation` changes.
#[no_mangle]
pub extern "C" fn gl_voices() -> *const u8 {
    with(|h| h.voices.as_ptr())
}

/// The length of `gl_voices` in bytes.
#[no_mangle]
pub extern "C" fn gl_voices_len() -> u32 {
    with(|h| h.voices.len() as u32)
}

/// Adds a sample that `sp` can play by name (`sp \name`). `data` holds
/// `floats` 32-bit floats: with two channels, the whole left channel and
/// then the whole right one, as Glicol's sampler reads them. The sample
/// stays for as long as the engine does.
///
/// # Safety
/// `name` must point to `name_len` bytes of UTF-8, and `data` to `floats`
/// floats.
#[no_mangle]
pub unsafe extern "C" fn gl_add_sample(
    name: *const u8,
    name_len: usize,
    data: *const f32,
    floats: usize,
    channels: u32,
    sample_rate: u32,
) -> u32 {
    let Ok(name) = std::str::from_utf8(std::slice::from_raw_parts(name, name_len)) else {
        return 1;
    };
    // Glicol keeps a 'static reference to a sample, so it is copied once
    // and never freed.
    let kept: &'static [f32] = Box::leak(
        std::slice::from_raw_parts(data, floats)
            .to_vec()
            .into_boxed_slice(),
    );
    let name = format!("\\{}", name.trim_start_matches('\\'));
    with(|h| {
        for e in [&mut h.main, &mut h.scratch] {
            e.add_sample(&name, kept, channels as usize, sample_rate as usize);
        }
    });
    0
}

// These are of the Glicol kept here, with its changes; tests/any.rs is of
// what every Glicol this is built on must do.
#[cfg(all(test, feature = "v0134"))]
mod tests {
    use super::*;

    fn update(code: &str) -> Result<(), String> {
        let n = unsafe { gl_update(code.as_ptr(), code.len()) } as usize;
        if n == 0 {
            return Ok(());
        }
        let msg = unsafe { std::slice::from_raw_parts(gl_error(), n) };
        Err(String::from_utf8(msg.to_vec()).unwrap())
    }

    fn render(blocks: usize) -> Vec<f32> {
        let mut out = Vec::new();
        for _ in 0..blocks {
            let p = gl_process();
            out.extend_from_slice(unsafe { std::slice::from_raw_parts(p, BLOCK * 2) });
        }
        out
    }

    fn peak(v: &[f32]) -> f32 {
        v.iter().fold(0.0, |m, x| m.max(x.abs()))
    }

    #[test]
    fn plays_a_sine() {
        gl_init(48000, 120.0, 42);
        update("o: sin 440 >> mul 0.5").unwrap();
        let v = render(40);
        assert!((peak(&v) - 0.5).abs() < 0.01, "peak {}", peak(&v));
        // 440 Hz at 48 kHz: the left channel crosses zero upward 440 times a
        // second.
        let left: Vec<f32> = v.iter().step_by(2).copied().collect();
        let ups = left
            .windows(2)
            .filter(|w| w[0] < 0.0 && w[1] >= 0.0)
            .count();
        let want = 440.0 * left.len() as f32 / 48000.0;
        assert!(
            (ups as f32 - want).abs() <= 1.0,
            "{ups} crossings, want {want}"
        );
    }

    /// The level of each channel.
    fn channels(v: &[f32]) -> (f32, f32) {
        let r = |c: usize| (v.iter().skip(c).step_by(2).map(|x| x * x).sum::<f32>() / (v.len() / 2) as f32).sqrt();
        (r(0), r(1))
    }

    // glicol.org runs 0.13.4, where mul and add by a one-channel chain (an
    // envelope) scale both sides; 0.13.5 leaves the right side silent.
    #[test]
    fn an_envelope_plays_on_both_sides() {
        for code in [
            "o: noiz 42 >> mul ~e\n~e: imp 2.0 >> envperc 0.001 0.1",
            "o: sin 440 >> add ~e >> mul 0.5\n~e: imp 2.0 >> envperc 0.001 0.1",
        ] {
            gl_init(48000, 120.0, 42);
            update(code).unwrap();
            let (l, r) = channels(&render(48000 / BLOCK));
            assert!(l > 0.01 && (l - r).abs() < 1e-4, "{code}: left {l}, right {r}");
        }
    }

    // pan with a number plays in 0.13.4, as on glicol.org (0.13.5 panics).
    #[test]
    fn pan_with_a_number_plays() {
        gl_init(48000, 120.0, 42);
        update("o: sin 440 >> mul 0.5 >> pan 0.3").unwrap();
        let (l, r) = channels(&render(40));
        assert!(l > 0.05 && r > l, "left {l}, right {r}");
    }

    #[test]
    fn a_seq_plays_every_step() {
        // One bar at 120 BPM is 2 s; four steps fall half a second apart.
        gl_init(48000, 120.0, 42);
        update("o: seq 60 72 60 67").unwrap();
        let v = render(48000 * 2 / BLOCK);
        let hits: Vec<usize> = v
            .iter()
            .step_by(2)
            .enumerate()
            .filter(|(_, x)| **x != 0.0)
            .map(|(i, _)| i)
            .collect();
        assert_eq!(hits.len(), 4, "triggers at {hits:?}");
        for (k, at) in hits.iter().enumerate() {
            let want = k * 24000;
            assert!(at.abs_diff(want) <= 1, "step {k} at {at}, want {want}");
        }
    }

    #[test]
    fn bad_code_is_refused_and_the_music_carries_on() {
        gl_init(48000, 120.0, 42);
        update("o: sin 220 >> mul 0.25").unwrap();
        render(4);
        let msg = update("o: sin 220 >> nosuchnode 3").unwrap_err();
        let mut parts = msg.splitn(3, '\t');
        assert_eq!(parts.next(), Some("1"), "{msg}");
        assert!(parts.next().unwrap().parse::<usize>().unwrap() > 1, "{msg}");
        assert!(!parts.next().unwrap().is_empty());
        let v = render(8);
        assert!((peak(&v) - 0.25).abs() < 0.01, "peak {}", peak(&v));
    }

    #[test]
    fn a_missing_sample_is_named() {
        gl_init(48000, 120.0, 42);
        let msg = update("o: seq 60 >> sp \\nothere").unwrap_err();
        assert!(msg.contains("nothere"), "{msg}");
    }

    #[test]
    fn an_added_sample_plays() {
        gl_init(48000, 120.0, 42);
        let click = [0.5f32; 64];
        let name = "click";
        assert_eq!(
            unsafe {
                gl_add_sample(
                    name.as_ptr(),
                    name.len(),
                    click.as_ptr(),
                    click.len(),
                    1,
                    48000,
                )
            },
            0
        );
        update("o: seq 60 >> sp \\click").unwrap();
        let v = render(4);
        assert!(peak(&v) > 0.1, "peak {}", peak(&v));
    }

    #[test]
    fn the_same_seed_gives_the_same_sound() {
        let code = "o: noiz 42 >> mul 0.1";
        gl_init(48000, 120.0, 7);
        update(code).unwrap();
        let a = render(8);
        gl_init(48000, 120.0, 7);
        update(code).unwrap();
        let b = render(8);
        assert_eq!(a, b);
    }

    #[test]
    fn the_chains_add_up_to_the_mix() {
        gl_init(48000, 120.0, 42);
        let code = "lead: sin 440 >> mul 0.2 >> pan ~lfo\n\
                    bass: saw 55 >> lpf 300.0 1.0 >> mul 0.3\n\
                    ~lfo: sin 2 >> mul 0.5 >> add 0.5\n\
                    drums: seq 60 60 >> bd 0.2 >> mul ~lfo";
        update(code).unwrap();
        for block in 0..20 {
            let mix = unsafe { std::slice::from_raw_parts(gl_process(), BLOCK * 2) }.to_vec();
            assert_eq!(gl_chain_count(), 3);
            let names = unsafe {
                std::slice::from_raw_parts(gl_chain_names(), gl_chain_names_len() as usize)
            };
            assert_eq!(names, b"bass\ndrums\nlead");
            let taps = unsafe { std::slice::from_raw_parts(gl_taps(), 3 * BLOCK * 2) };
            for i in 0..BLOCK * 2 {
                let sum: f32 = (0..3).map(|c| taps[c * BLOCK * 2 + i]).sum();
                assert!(
                    (sum - mix[i]).abs() < 1e-5,
                    "block {block} sample {i}: {sum} vs {}",
                    mix[i]
                );
            }
            assert!(peak(&taps[..BLOCK * 2]) > 0.0 && peak(&taps[2 * BLOCK * 2..]) > 0.0);
        }
        let before = gl_generation();
        update("only: sin 220 >> mul 0.1").unwrap();
        gl_process();
        assert_ne!(gl_generation(), before);
        assert_eq!(gl_chain_count(), 1);
    }

    #[test]
    fn a_change_can_wait_for_the_bar() {
        gl_init(48000, 120.0, 42);
        gl_wait_for_bar(1);
        update("a: sin 220 >> mul 0.1").unwrap();
        gl_process(); // the first code is taken at once
        assert_eq!(gl_chain_count(), 1);
        let first = gl_generation();
        update("a: sin 220 >> mul 0.1\nb: sin 330 >> mul 0.1").unwrap();
        // One bar is 96000 frames: 750 blocks. The second chain is heard
        // from the block that reaches the bar line, and not before.
        let mut landed = None;
        for block in 1..800 {
            gl_process();
            let two = gl_chain_count() == 2;
            if two && landed.is_none() {
                landed = Some(block);
                assert_ne!(gl_generation(), first);
                let taps = unsafe { std::slice::from_raw_parts(gl_taps(), 2 * BLOCK * 2) };
                assert!(peak(&taps[BLOCK * 2..]) > 0.0, "the new chain is silent");
            }
        }
        assert_eq!(landed, Some(749));
    }

    #[test]
    fn clearing_keeps_the_samples() {
        gl_init(48000, 120.0, 42);
        let click = [0.5f32; 64];
        let name = "click";
        unsafe { gl_add_sample(name.as_ptr(), name.len(), click.as_ptr(), 64, 1, 48000) };
        update("o: seq 60 >> sp \\click").unwrap();
        render(2);
        let before = gl_generation();
        gl_clear();
        assert_ne!(gl_generation(), before);
        assert_eq!(peak(&render(2)), 0.0);
        update("o: seq 60 >> sp \\click").unwrap();
        assert!(peak(&render(2)) > 0.1);
    }

    fn notes() -> Vec<[f32; 4]> {
        let n = gl_note_count() as usize;
        let v = unsafe { std::slice::from_raw_parts(gl_notes(), n * 4) };
        v.chunks(4).map(|c| [c[0], c[1], c[2], c[3]]).collect()
    }

    fn voices() -> String {
        let v = unsafe { std::slice::from_raw_parts(gl_voices(), gl_voices_len() as usize) };
        String::from_utf8(v.to_vec()).unwrap()
    }

    #[test]
    fn a_wildcard_mix_brings_its_chains_notes() {
        // mix ~t.. is every ~t chain: their notes are out's (glicol.org's
        // demos mix this way); ~x is not mixed, so its notes are no one's
        gl_init(48000, 120.0, 42);
        update("~t1: seq 60 _ 67 _ >> sawsynth 0.01 0.1\n~t2: seq _ 48 >> bd 0.2\n~x: seq 72 >> sawsynth 0.01 0.1\nout: mix ~t.. >> mul 0.5").unwrap();
        let mut got = Vec::new();
        for _ in 0..(96000 / BLOCK) {
            gl_process();
            got.extend(notes().iter().map(|n| (n[0] as u32, n[2].round())));
        }
        let mut pitches: Vec<f32> = got.iter().map(|n| n.1).collect();
        pitches.sort_by(f32::total_cmp);
        assert_eq!(pitches, vec![48.0, 60.0, 67.0], "{got:?}");
        assert!(got.iter().all(|n| n.0 == 0), "{got:?}");
    }

    #[test]
    fn notes_scaled_by_mul_are_notes_at_the_pitch_played() {
        // glicol.org's "ambient house": seq ~a >> mul ~mod >> mul 1.5 >> sp
        gl_init(48000, 120.0, 42);
        update("t: seq 60 _ 72 _ >> mul 1.5 >> sawsynth 0.01 0.1\nlfo: seq 60 >> mul 2.0 >> lpf 1000.0 1.0").unwrap();
        let mut got = Vec::new();
        for _ in 0..(96000 / BLOCK) {
            gl_process();
            got.extend(notes().iter().map(|n| (n[0] as u32, (n[2] * 100.0).round() / 100.0)));
        }
        // 1.5 is 7.02 semitones up; lfo's seq steers a filter, not notes
        assert_eq!(got, vec![(1, 67.02), (1, 79.02)], "{got:?}");
    }

    #[test]
    fn a_seqs_envelope_plays_the_oscillator_it_switches_on() {
        // gates, envelopes and oscillators, as code made of raw DSP has them
        gl_init(48000, 120.0, 42);
        update(concat!(
            "~g: speed 2.0 >> seq 60 _ 60 _\n",
            "~e: ~g >> envperc 0.001 0.2\n",
            "~bass: sin 43.65 >> mul ~e >> mul 0.4\n",      // F1, 29
            "~hat: noiz 7 >> mul ~e >> hpf 8000.0 1.0\n",    // a hit, at the seq's 60
            "~s: speed 2.0 >> seq 40 _ 45 _\n",
            "~p: ~s >> mul 261.63\n",
            "~se: ~s >> envperc 0.01 0.1\n",
            "~lead: squ ~p >> mul ~se\n",                     // hits at the seq's notes, 40 and 45 (no held pitch)
            "~te: ~g >> envperc 0.01 0.1 >> add ~tx\n~tx: sig 0.0 >> envperc 0.01 0.1 >> mul -1.0\n",
            "~chord: sin 329.63 >> mul ~te\n",                 // E4, 64: through the twin's add
            "~sw: ~e >> mul 50 >> add 60\n",
            "~kick: sin ~sw >> mul ~e\n",                      // a pitch that sweeps: a hit at 60
            "~lfo: sin 0.2 >> mul ~drone\n~drone: sin 2.0\n", // no seq: no notes
            "out: mix ~bass ~chord ~hat ~lead ~kick ~lfo >> mul 0.5"
        ))
        .unwrap();
        let mut got = Vec::new();
        for _ in 0..(48000 / BLOCK) {
            gl_process();
            got.extend(notes().iter().map(|n| (n[2] * 100.0).round() / 100.0));
        }
        got.sort_by(f32::total_cmp);
        got.dedup();
        assert_eq!(got, vec![29.0, 40.0, 45.0, 60.0, 64.0], "{got:?}");
        // one a line, by chain: ~bass, ~chord, ~hat, ~kick, ~lead
        assert_eq!(voices(), "sin\t0.201\nsin\t0.11\nnoise\t0.201\nsin\t0.201\nsqu\t0.11");
    }

    #[test]
    fn the_notes_come_out_with_their_chains() {
        gl_init(44100, 120.0, 42);
        update("~mel: seq 60 _ 67 _ >> sawsynth 0.01 0.1\nlead: mix ~mel >> mul 0.5\nbd: seq 60 _ _ 60 >> bd 0.2\n~lfo: seq 50 >> mul 0.1\nb: sin 100 >> mul ~lfo").unwrap();
        // one bar at 120 bpm: 2 s
        let mut got = Vec::new();
        for b in 0..(88200 / BLOCK) {
            gl_process();
            for n in notes() {
                got.push((n[0] as u32, b * BLOCK + n[1] as usize, (n[2] * 100.0).round() / 100.0, n[3] as usize));
            }
        }
        // heard chains in order: b, bd, lead; voices sorted by chain: bd, ~mel
        assert_eq!(voices(), "bd\nsawsynth\t0.11");
        let lead: Vec<_> = got.iter().filter(|n| n.0 == 2).map(|n| (n.1, n.2)).collect();
        assert_eq!(lead, vec![(0, 60.0), (44100, 67.0)]);
        let bd: Vec<_> = got.iter().filter(|n| n.0 == 1).map(|n| n.1).collect();
        assert_eq!(bd, vec![0, 66150]);
        assert!(got.iter().all(|n| n.0 != 0), "the lfo's seq is not notes");
    }

    #[test]
    fn input_plays_through_tilde_input() {
        gl_init(44100, 120.0, 42);
        update("o: ~input >> mul 0.5").unwrap();
        let input = unsafe { std::slice::from_raw_parts_mut(gl_input(), BLOCK * 2) };
        input[..BLOCK].fill(0.5); // left
        input[BLOCK..].fill(-0.25); // right
        gl_process();
        let out = unsafe { std::slice::from_raw_parts(gl_process(), BLOCK * 2) };
        assert!((out[0] - 0.25).abs() < 1e-6 && (out[1] + 0.125).abs() < 1e-6, "{} {}", out[0], out[1]);
    }

    #[test]
    fn a_note_played_by_hand_sounds_a_synth() {
        gl_init(44100, 120.0, 42);
        update("o: ~midi_note2 >> sawsynth 0.001 0.2 >> mul ~midi_level2\nseqd: seq 60 _ >> sawsynth 0.001 0.01 >> mul 0.0").unwrap();
        gl_process();
        assert!(peak(&render(8)) < 1e-6, "it sounds before a note is played");
        let live = unsafe { std::slice::from_raw_parts_mut(gl_live(), LIVE * 2 * BLOCK) };
        live[(LIVE + 1) * BLOCK..(LIVE + 2) * BLOCK].fill(0.5); // bus 2 at half
        live[BLOCK + 3] = 1.0; // note 60, on frame 3 of the next block
        let half = peak(&render(8));
        assert!(half > 0.05, "the note is not heard: {half}");
        assert!(live[BLOCK + 3] == 0.0, "the note's start is still written");
        // it is played once: with nothing more written, it dies away
        assert!(peak(&render(200)[190 * BLOCK * 2..]) < 1e-3, "the note plays again");
        // as loud again at twice the level, and an octave up at twice the mark
        live[(LIVE + 1) * BLOCK..(LIVE + 2) * BLOCK].fill(1.0);
        live[BLOCK] = 1.0;
        let full = peak(&render(8));
        assert!((full / half - 2.0).abs() < 0.3, "{half} then {full}");
        let _ = render(200);
        live[BLOCK] = 2.0; // an octave up
        let up = render(8);
        let crossings = |v: &[f32]| v.chunks(2).map(|f| f[0]).collect::<Vec<_>>().windows(2).filter(|w| (w[0] < 0.0) != (w[1] < 0.0)).count();
        live[BLOCK] = 1.0;
        let _ = render(200);
        live[BLOCK] = 1.0;
        let same = render(8);
        let (hi, lo) = (crossings(&up) as f32, crossings(&same) as f32);
        assert!((hi / lo - 2.0).abs() < 0.4, "{lo} crossings, then {hi} an octave up");
        // code that changes keeps the buses, and code that names one it has
        // not is refused as any chain that is not there
        update("o: ~midi_note1 >> squsynth 0.001 0.2 >> mul ~midi_level1").unwrap();
        gl_process();
        live[LIVE * BLOCK..(LIVE + 1) * BLOCK].fill(1.0);
        live[0] = 1.0;
        assert!(peak(&render(8)) > 0.05, "after a change of code the note is not heard");
        assert!(update("o: ~midi_note9 >> sawsynth 0.001 0.2").is_err());
        gl_clear();
        update("o: ~midi_note4 >> sawsynth 0.001 0.2 >> mul ~midi_level4").unwrap();
    }

    fn send(msg: &str) -> Result<(), String> {
        let n = unsafe { gl_send(msg.as_ptr(), msg.len()) };
        if n == 0 {
            return Ok(());
        }
        let e = unsafe { std::slice::from_raw_parts(gl_error(), n as usize) };
        Err(String::from_utf8_lossy(e).into_owned())
    }

    #[test]
    fn a_message_sets_a_number_while_it_plays() {
        gl_init(44100, 120.0, 42);
        update("o: sin 440 >> mul ~amp\n~amp: sig 0.1").unwrap();
        let before = peak(&render(40));
        send("~amp,0,0,0.5").unwrap();
        let after = peak(&render(40));
        assert!((before - 0.1).abs() < 0.01 && (after - 0.5).abs() < 0.01, "{before} {after}");
        assert!(send("~nope,0,0,1").unwrap_err().contains("no chain called ~nope"));
        assert!(send("~amp,3,0,1").unwrap_err().contains("no node 3"));
        assert!(send("~amp,0,0,loud").unwrap_err().contains("not a number"));
        assert!(send("~amp,0,0").is_err());
    }

    // Nodes Glicol 0.13.4 reads and cannot make are made here, or refused in
    // words: none stops the engine (vendor/PATCHES.md).
    #[test]
    fn expr_is_arithmetic_on_the_input() {
        gl_init(48000, 120.0, 42);
        update("o: sin 440 >> expr `in * 0.25`").unwrap();
        let v = render(40);
        assert!((peak(&v) - 0.25).abs() < 0.01, "peak {}", peak(&v));
        gl_init(48000, 120.0, 42);
        update("o: eval `y := sin(2 * pi() * 440 * phase / sr); y * 0.5`").unwrap();
        let v = render(40);
        assert!((peak(&v) - 0.5).abs() < 0.01, "peak {}", peak(&v));
    }

    #[test]
    fn a_script_that_cannot_run_is_refused() {
        gl_init(48000, 120.0, 42);
        update("a: sin 220 >> mul 0.1\n// expr here\nb: sin 440\n  >> expr `q * 0.1`").unwrap_err();
        let e = update("a: sin 220 >> mul 0.1\n// expr here\nb: sin 440\n  >> expr `q * 0.1`").unwrap_err();
        assert!(e.starts_with("4\t0\texpr: "), "{e}");
        assert!(e.contains("q * 0.1") && e.contains("in, phase, sr"), "{e}");
        for bad in ["o: sin 440 >> eval `in *`", "o: sin 440 >> eval `q * 2`", "o: sin 440 >> expr `in * 2;`", "o: expr `1; 2`"] {
            let e = update(bad).unwrap_err();
            assert!(e.starts_with("1\t0\teval: ") || e.starts_with("1\t0\texpr: "), "{bad}: {e}");
        }
        // and what plays carries on, with a script changed for one that cannot run
        update("o: sin 440 >> expr `in * 0.25`").unwrap();
        render(8);
        update("o: sin 440 >> expr `nope`").unwrap_err();
        assert!((peak(&render(40)) - 0.25).abs() < 0.01);
    }

    #[test]
    fn psynth_plays_its_pattern_in_time() {
        // two notes a bar: at 240 bpm a bar is one second
        gl_init(48000, 240.0, 42);
        update("o: psynth `0.0 60, 0.5 72`").unwrap();
        let v = render(48000 / BLOCK);
        let left: Vec<f32> = v.iter().step_by(2).copied().collect();
        let loud = |from: usize| peak(&left[from..from + 2400]);
        assert!(loud(0) > 0.05 && loud(24000) > 0.05, "notes at {} and {}", loud(0), loud(24000));
        assert!(loud(12000) < 0.001 && loud(36000) < 0.001, "sound between the notes");
        for bad in ["o: psynth `0.0 60, x`", "o: psynth `0.0`", "o: psynth `0.0 60 1`", "o: psynth ``"] {
            let e = update(bad).unwrap_err();
            assert!(e.starts_with("1\t0\tpsynth: "), "{bad}: {e}");
        }
    }

    #[test]
    fn reverb_rings_on_both_sides() {
        gl_init(48000, 120.0, 42);
        // one click, then what the reverb makes of it
        update("o: imp 0.5 >> reverb 0.5 0.9 1.0 1.0 0.0").unwrap();
        let v = render(48000 / BLOCK);
        let tail = &v[2 * 12000..];
        let (l, r) = channels(tail);
        assert!(l > 1e-4 && r > 1e-4, "tail {l} {r}");
        assert!((l - r).abs() > 1e-6, "the two sides are the same: no width");
        assert!(peak(&v) < 1.0, "peak {}", peak(&v));
        // numbers out of range are kept in it: it does not grow
        gl_init(48000, 120.0, 42);
        update("o: imp 0.5 >> reverb 0.5 9.0 1.0 1.0 0.0").unwrap();
        let v = render(4 * 48000 / BLOCK);
        assert!(peak(&v).is_finite() && peak(&v) < 2.0, "peak {}", peak(&v));
    }

    #[test]
    fn what_glicol_never_made_is_refused_in_words() {
        gl_init(48000, 120.0, 42);
        let e = update("o: sin 440 >> mul 0.1 >> sendpass ~b\n~b: sin 2").unwrap_err();
        assert!(e.starts_with("1\t0\tsendpass: no release of Glicol"), "{e}");
        // and the engine still plays
        update("o: sin 440 >> mul 0.5").unwrap();
        assert!((peak(&render(40)) - 0.5).abs() < 0.01);
    }

    // hpf as every release has it lets the bass through, and louder; the
    // fix of December 2026 is here behind a switch, off unless asked for.
    #[test]
    fn hpf_is_as_released_unless_the_fix_is_asked_for() {
        let level = |v: &[f32]| channels(&v[v.len() / 2..]).0;
        gl_init(48000, 120.0, 42);
        update("o: sin 50 >> mul 0.1 >> hpf 2000.0 1.0").unwrap();
        let old = level(&render(200));
        assert!(old > 0.07, "as released, 50 Hz through hpf 2000 is {old}: louder than it went in");
        gl_fixed_filters(1);
        let fixed = level(&render(200));
        assert!(fixed < 0.001, "fixed, 50 Hz through hpf 2000 is {fixed}");
        // what is above the cutoff passes
        gl_init(48000, 120.0, 42);
        gl_fixed_filters(1);
        update("o: sin 8000 >> mul 0.1 >> hpf 2000.0 1.0").unwrap();
        let high = level(&render(200));
        assert!((high - 0.0707).abs() < 0.01, "fixed, 8 kHz through hpf 2000 is {high}");
        // lpf: fixed, the passband is as loud as it went in
        update("o: sin 100 >> mul 0.1 >> lpf 2000.0 1.0").unwrap();
        render(8);
        let low = level(&render(200));
        assert!((low - 0.0707).abs() < 0.005, "fixed, 100 Hz through lpf 2000 is {low}");
        // and a new engine is as released again
        gl_init(48000, 120.0, 42);
        update("o: sin 100 >> mul 0.1 >> lpf 2000.0 1.0").unwrap();
        let low = level(&render(200));
        assert!(low < 0.06, "as released, 100 Hz through lpf 2000 is {low}: quieter than it went in");
    }

    // the synths count 44100 samples to a second as released, so at 48 kHz
    // they are 147 cents sharp; with the fix they are in tune.
    #[test]
    #[cfg(feature = "v0134")]
    fn synths_are_in_tune_only_when_the_fix_is_asked_for() {
        // rising edges through zero, over a second of one held note
        let hz = |v: &[f32]| {
            let l: Vec<f32> = v.iter().step_by(2).copied().collect();
            let up = l.windows(2).filter(|w| w[0] <= 0.0 && w[1] > 0.0).count();
            up as f32 * 48000.0 / l.len() as f32
        };
        for synth in ["sawsynth", "squsynth", "trisynth"] {
            gl_init(48000, 120.0, 42);
            update(&format!("o: speed 0.1 >> seq 69 >> {synth} 0.01 15.0")).unwrap();
            render(40);
            let old = hz(&render(375));
            assert!((old - 478.9).abs() < 2.0, "as released, {synth} plays 69 at {old} Hz");
            gl_init(48000, 120.0, 42);
            gl_fixed_filters(1);
            update(&format!("o: speed 0.1 >> seq 69 >> {synth} 0.01 15.0")).unwrap();
            render(40);
            let fixed = hz(&render(375));
            assert!((fixed - 440.0).abs() < 2.0, "fixed, {synth} plays 69 at {fixed} Hz");
        }
        gl_fixed_filters(0);
    }

    #[test]
    fn a_meta_script_that_cannot_run_is_refused() {
        gl_init(48000, 120.0, 42);
        let good = "o: meta `\n  output.pad(128, 0.0);\n  for i in 0..128 { output[i] = 0.25; };\n  output\n`";
        update(good).unwrap();
        assert!((peak(&render(20)) - 0.25).abs() < 0.001);
        for (bad, why) in [
            ("o: meta `1 +`", "its script cannot run"),
            ("o: meta `output[999] = 1.0; output`", "its script cannot run"),
            ("o: meta `nosuch(1.0); output`", "its script cannot run"),
            ("o: meta `loop { }; output`", "its script cannot run"),
        ] {
            let e = update(bad).unwrap_err();
            assert!(e.starts_with("1\t0\tmeta: ") && e.contains(why), "{bad}: {e}");
        }
        // what played carries on
        assert!((peak(&render(20)) - 0.25).abs() < 0.001);
        // a script that fails only as it plays is silence, not a failure
        gl_init(48000, 120.0, 42);
        update("o: meta `\n  output.pad(128, 0.0);\n  if phase > 0.5 { output[999] = 1.0; }\n  phase += 1.0;\n  output[0] = 0.25;\n  output\n`").unwrap();
        let v = render(20);
        assert!((peak(&v[..256]) - 0.25).abs() < 0.001 && peak(&v[256..]) == 0.0, "peaks {} {}", peak(&v[..256]), peak(&v[256..]));
    }

    #[test]
    fn a_pattern_with_no_bars_is_refused() {
        gl_init(48000, 120.0, 42);
        for (bad, node) in [
            ("o: saw 110 >> lpf \"300@0 2000@0.5\" 1.0", "lpf"),
            ("o: sin ~f\n~f: sig \"220@0 330@0.5\"", "sig"),
        ] {
            let e = update(bad).unwrap_err();
            assert!(e.contains(&format!("\t0\t{node}: a pattern says how many bars")), "{bad}: {e}");
        }
        for bad in ["o: saw 110 >> lpf \"300@0\"(0) 1.0", "o: sig \"1@0\"(0.0)"] {
            let e = update(bad).unwrap_err();
            assert!(e.contains("a pattern lasts some part of a bar"), "{bad}: {e}");
        }
        update("o: saw 110 >> lpf \"300@0 2000@0.5\"(1) 1.0 >> mul 0.1").unwrap();
        assert!(peak(&render(40)) > 0.01);
    }

    // A filter's sound, once it has died away, is nothing at all: not the
    // very small numbers a processor is slow with (vendor/PATCHES.md).
    #[test]
    fn a_sound_that_has_died_away_is_nothing() {
        gl_init(48000, 30.0, 42); // a bar of eight seconds: one note, then quiet
        update("o: seq 60 _ _ _ _ _ _ _ >> sawsynth 0.01 0.1 >> lpf 800.0 1.0 >> onepole 0.5 >> apfmsgain 10.0 0.5").unwrap();
        let v = render(4 * 48000 / BLOCK);
        assert!(peak(&v[..9600]) > 0.01, "the note is not heard");
        let tail = &v[v.len() - 9600..];
        assert!(tail.iter().all(|x| *x == 0.0), "the tail is not nothing: {:e}", peak(tail));
    }

    #[test]
    fn what_divided_by_nothing_plays() {
        gl_init(48000, 120.0, 42);
        // a delay under a sample is one sample: an all-pass, as loud as it went in
        update("o: sin 440 >> mul 0.5 >> apfmsgain 0.001 0.5").unwrap();
        assert!((peak(&render(40)) - 0.5).abs() < 0.02);
        // a bar of no samples: silence
        update("o: speed 9999999.0 >> seq 60 >> sawsynth 0.01 0.1").unwrap();
        render(40);
    }
}
