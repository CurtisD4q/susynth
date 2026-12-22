mod rlpf;
pub use rlpf::*;
mod onepole;
pub use onepole::*;
mod apfmsgain;
pub use apfmsgain::*;
mod rhpf;
pub use rhpf::*;

// susynth-glicol: see vendor/PATCHES.md, "hpf and rlpf".
use core::sync::atomic::{AtomicBool, Ordering};

static FIXED_FILTERS: AtomicBool = AtomicBool::new(false);

/// Whether `hpf` and `lpf` filter as their arithmetic means them to
/// (Glicol's fix of December 2026, commit 816e901), or as every release up
/// to 0.13.5 does: with the newest input sample left out, so `hpf` lets the
/// bass through, and louder. Off unless set, so that code plays as it did
/// where it was written. It also has sawsynth, squsynth and trisynth in
/// tune at any rate (vendor/PATCHES.md, "The synths' tuning").
pub fn set_fixed_filters(on: bool) {
    FIXED_FILTERS.store(on, Ordering::Relaxed);
}

pub(crate) fn fixed_filters() -> bool {
    FIXED_FILTERS.load(Ordering::Relaxed)
}

// susynth-glicol: see vendor/PATCHES.md, "Sounds that die away".
/// `x`, or nothing where it is too small to be heard or measured. A filter
/// that keeps its last output goes on halving a sound that has ended, down
/// into numbers a processor is some hundred times slower with; left there,
/// a chain that has gone quiet costs far more than one that plays.
#[inline(always)]
pub(crate) fn quiet(x: f32) -> f32 {
    if x.abs() < 1e-20 {
        0.0
    } else {
        x
    }
}
