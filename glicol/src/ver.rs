//! What differs between the Glicol releases this crate can be built on.
//!
//! This source is built by three crates, each on one Glicol (and each with
//! the feature of its name), and the rest of it is the same for each: the
//! same C interface, so the host runs any of them the same way.
//!
//! - `v0134` (this folder's crate): Glicol 0.13.4 as kept in `vendor/`, with the changes
//!   `vendor/PATCHES.md` lists. The release glicol.org runs.
//! - `v0135` (`v0135/`): Glicol 0.13.5 as crates.io has it, unchanged.
//! - `next` (`next/`): Glicol's own repository at the commit its `Cargo.toml` names
//!   (0.14.0-dev), unchanged.

use std::collections::HashMap;

#[cfg(any(
    all(feature = "v0134", feature = "v0135"),
    all(feature = "v0134", feature = "next"),
    all(feature = "v0135", feature = "next"),
    not(any(feature = "v0134", feature = "v0135", feature = "next"))
))]
compile_error!("this is built on one Glicol: by the crate in this folder, in v0135/ or in next/");

pub use {glicol, glicol_parser, glicol_synth};
pub use glicol::{Engine, EngineError};

/// The Glicol this was built on, as the host names it.
#[cfg(feature = "v0134")]
pub const VERSION: &str = "0.13.4";
#[cfg(feature = "v0135")]
pub const VERSION: &str = "0.13.5";
#[cfg(feature = "next")]
pub const VERSION: &str = "0.14.0-dev";

/// A node of the code, as far as finding its notes needs it.
pub struct Node {
    pub name: String,
    /// each thing the node is given that is a number, by its place
    pub nums: Vec<Option<f32>>,
    /// the first thing it is given, when that is a chain's name (`~a`)
    pub first_ref: Option<String>,
    /// the first thing it is given, when that is a sample (`\808bd`)
    pub sample: Option<String>,
    /// every chain it names
    pub refs: Vec<String>,
}

impl Node {
    pub fn num(&self, i: usize) -> Option<f32> {
        self.nums.get(i).copied().flatten()
    }
}

/// The code's chains, each one's nodes in order.
pub type Chains = HashMap<String, Vec<Node>>;

#[cfg(any(feature = "v0134", feature = "v0135"))]
mod imp {
    use super::*;
    use glicol_synth::GlicolPara;

    pub fn chains(code: &str) -> Option<Chains> {
        fn walk(p: &GlicolPara, out: &mut Vec<String>) {
            match p {
                GlicolPara::Reference(r) => out.push(r.clone()),
                GlicolPara::Sequence(v) => v.iter().for_each(|(_, p)| walk(p, out)),
                GlicolPara::Pattern(v, _) | GlicolPara::Event(v) => v.iter().for_each(|(p, _)| walk(p, out)),
                GlicolPara::Points(v) => v.iter().for_each(|(a, b)| {
                    walk(a, out);
                    walk(b, out)
                }),
                GlicolPara::Time(v) => v.iter().for_each(|p| walk(p, out)),
                _ => {}
            }
        }
        let ast = glicol_parser::get_ast(code).ok()?;
        Some(
            ast.into_iter()
                .map(|(key, (names, paras))| {
                    let nodes = names
                        .into_iter()
                        .zip(paras)
                        .map(|(name, paras)| {
                            let mut refs = Vec::new();
                            paras.iter().for_each(|p| walk(p, &mut refs));
                            Node {
                                name: name.to_string(),
                                nums: paras
                                    .iter()
                                    .map(|p| match p {
                                        GlicolPara::Number(n) => Some(*n),
                                        _ => None,
                                    })
                                    .collect(),
                                first_ref: match paras.first() {
                                    Some(GlicolPara::Reference(r)) => Some(r.to_string()),
                                    _ => None,
                                },
                                sample: match paras.first() {
                                    Some(GlicolPara::SampleSymbol(s)) => Some(s.to_string()),
                                    _ => None,
                                },
                                refs,
                            }
                        })
                        .collect();
                    (key.to_string(), nodes)
                })
                .collect(),
        )
    }

    /// Tries code on the engine that is not heard: what Glicol refuses.
    pub fn try_code<const N: usize>(scratch: &mut Engine<N>, code: &str) -> Result<(), EngineError> {
        scratch.update_with_code(code);
        scratch.update()
    }

    /// Gives code to the engine that is heard. It takes it in with a block
    /// to come (the next, or the one that reaches the bar: `livecoding`).
    pub fn give<const N: usize>(main: &mut Engine<N>, code: &str) {
        main.update_with_code(code);
    }

    /// This Glicol takes code in by itself, in `next_block`.
    pub const TAKES_ITSELF: bool = true;

    pub fn block<'a, const N: usize>(main: &'a mut Engine<N>, l: &[f32], r: &[f32]) -> &'a [glicol_synth::Buffer<N>] {
        main.next_block(vec![l, r]).0
    }
}

#[cfg(feature = "next")]
mod imp {
    use super::*;
    use glicol_parser::nodes::{Component as C, NumberOrRef};

    fn node(c: &C) -> Node {
        // the node's word, from the name of its kind (SawSynth: sawsynth)
        let dbg = format!("{c:?}");
        let mut name = dbg.split(|ch: char| !ch.is_alphanumeric()).next().unwrap_or("").to_lowercase();
        let (mut nums, mut first_ref, mut sample) = (Vec::new(), None, None);
        let mut one = |p: &NumberOrRef<&str>| match p {
            NumberOrRef::Number(n) => nums.push(Some(*n)),
            NumberOrRef::Ref(r) => first_ref = Some(r.to_string()),
        };
        match c {
            C::Sin(n) => one(&n.param),
            C::Saw(n) => one(&n.param),
            C::Squ(n) => one(&n.param),
            C::Tri(n) => one(&n.param),
            C::Mul(n) => one(&n.param),
            C::Add(n) => one(&n.param),
            C::Get(g) => first_ref = Some(g.reference.to_string()),
            C::Sp(s) => sample = Some(s.sample_sym.to_string()),
            C::EnvPerc(e) => nums = vec![Some(e.attack), Some(e.decay)],
            C::SawSynth(s) => nums = vec![Some(s.attack), Some(s.decay)],
            C::SquSynth(s) => nums = vec![Some(s.attack), Some(s.decay)],
            C::TriSynth(s) => nums = vec![Some(s.attack), Some(s.decay)],
            C::Noise(_) => name = "noiz".into(),
            C::ConstSig(_) => name = "sig".into(),
            _ => {}
        }
        if first_ref.is_some() && nums.is_empty() {
            nums.push(None);
        }
        Node { name, nums, first_ref, sample, refs: c.all_references().into_iter().map(String::from).collect() }
    }

    pub fn chains(code: &str) -> Option<Chains> {
        let ast = glicol_parser::get_ast(code).ok()?;
        Some(ast.nodes.iter().map(|(k, v)| (k.to_string(), v.iter().map(node).collect())).collect())
    }

    /// Tries code on the engine that is not heard: what Glicol refuses.
    pub fn try_code<const N: usize>(scratch: &mut Engine<N>, code: &str) -> Result<(), EngineError> {
        scratch.update_with_code(code)
    }

    /// Gives code to the engine that is heard: it is taken in at once.
    pub fn give<const N: usize>(main: &mut Engine<N>, code: &str) {
        // the engine that is not heard has taken this code already
        let _ = main.update_with_code(code);
    }

    /// This Glicol takes code in when it is given: the host of this crate
    /// holds it back until the block it is to land on.
    pub const TAKES_ITSELF: bool = false;

    pub fn block<'a, const N: usize>(main: &'a mut Engine<N>, l: &[f32], r: &[f32]) -> &'a [glicol_synth::Buffer<N>] {
        main.next_block(vec![l, r])
    }
}

pub use imp::*;
