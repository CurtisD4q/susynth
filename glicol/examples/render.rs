//! Renders a set natively, Glicol's own sound with nothing after it, to a
//! 32-bit float WAV: to set one Glicol release beside another, sample for
//! sample, outside WebAssembly.
//!
//!     cargo run --release --example render -- set.glicol seconds samples/ out.wav
//!
//! Every 16-bit PCM .wav in samples/ is added under its name (808bd.wav is
//! \808bd), as glicol.org adds its own. A "// bpm N" line sets the tempo;
//! the last one counts. The set's JavaScript (##...#) must already be run.

use glicol_host::*;
use std::io::Write;

fn main() {
    let a: Vec<String> = std::env::args().skip(1).collect();
    if a.len() != 4 {
        eprintln!("usage: render set.glicol seconds samples/ out.wav");
        std::process::exit(2);
    }
    let code = std::fs::read_to_string(&a[0]).expect("read set");
    let seconds: f32 = a[1].parse().expect("seconds");
    let bpm = code
        .lines()
        .filter_map(|l| l.trim().strip_prefix("//"))
        .filter_map(|l| l.trim().strip_prefix("bpm"))
        .filter_map(|l| l.trim_start_matches(':').trim().parse::<f32>().ok())
        .next_back()
        .unwrap_or(120.0);
    gl_init(48000, bpm, 42);
    let mut names: Vec<_> = std::fs::read_dir(&a[2]).expect("samples dir").flatten().map(|e| e.path()).collect();
    names.sort();
    for p in names.iter().filter(|p| p.extension().is_some_and(|e| e == "wav")) {
        let (data, ch, sr) = read_wav(&std::fs::read(p).expect("read sample"));
        let name = p.file_stem().unwrap().to_string_lossy().to_string();
        unsafe { gl_add_sample(name.as_ptr(), name.len(), data.as_ptr(), data.len(), ch, sr) };
    }
    let n = unsafe { gl_update(code.as_ptr(), code.len()) } as usize;
    if n != 0 {
        let msg = unsafe { std::slice::from_raw_parts(gl_error(), n) };
        eprintln!("{}: {}", a[0], String::from_utf8_lossy(msg));
        std::process::exit(1);
    }
    let blocks = (seconds * 48000.0 / BLOCK as f32).ceil() as usize;
    let mut out: Vec<f32> = Vec::with_capacity(blocks * BLOCK * 2);
    for _ in 0..blocks {
        let p = gl_process();
        out.extend_from_slice(unsafe { std::slice::from_raw_parts(p, BLOCK * 2) });
    }
    let mut f = std::fs::File::create(&a[3]).expect("create out");
    let bytes = (out.len() * 4) as u32;
    let mut h = Vec::new();
    h.extend_from_slice(b"RIFF");
    h.extend_from_slice(&(36 + bytes).to_le_bytes());
    h.extend_from_slice(b"WAVEfmt ");
    h.extend_from_slice(&16u32.to_le_bytes());
    h.extend_from_slice(&3u16.to_le_bytes()); // IEEE float
    h.extend_from_slice(&2u16.to_le_bytes());
    h.extend_from_slice(&48000u32.to_le_bytes());
    h.extend_from_slice(&(48000u32 * 8).to_le_bytes());
    h.extend_from_slice(&8u16.to_le_bytes());
    h.extend_from_slice(&32u16.to_le_bytes());
    h.extend_from_slice(b"data");
    h.extend_from_slice(&bytes.to_le_bytes());
    f.write_all(&h).unwrap();
    for x in out {
        f.write_all(&x.to_le_bytes()).unwrap();
    }
}

/// A 16-bit PCM WAV as Glicol takes it: floats, a stereo one left channel
/// then right.
fn read_wav(b: &[u8]) -> (Vec<f32>, u32, u32) {
    let (mut ch, mut sr, mut i) = (1u32, 44100u32, 12usize);
    while i + 8 <= b.len() {
        let id = &b[i..i + 4];
        let len = u32::from_le_bytes(b[i + 4..i + 8].try_into().unwrap()) as usize;
        let body = &b[i + 8..(i + 8 + len).min(b.len())];
        if id == b"fmt " {
            ch = u16::from_le_bytes([body[2], body[3]]) as u32;
            sr = u32::from_le_bytes(body[4..8].try_into().unwrap());
        } else if id == b"data" {
            let s: Vec<f32> = body.chunks_exact(2).map(|c| i16::from_le_bytes([c[0], c[1]]) as f32 / 32768.0).collect();
            if ch == 2 {
                let l: Vec<f32> = s.iter().step_by(2).copied().collect();
                let r: Vec<f32> = s.iter().skip(1).step_by(2).copied().collect();
                return ([l, r].concat(), 2, sr);
            }
            return (s, 1, sr);
        }
        i += 8 + len + (len & 1);
    }
    panic!("no data chunk")
}
