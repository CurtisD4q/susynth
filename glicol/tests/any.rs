//! What the engine must do on every Glicol it is built on, through the C
//! interface the host uses.

use glicol_host::*;

fn update(code: &str) -> Result<(), String> {
    let n = unsafe { gl_update(code.as_ptr(), code.len()) } as usize;
    if n == 0 {
        return Ok(());
    }
    Err(String::from_utf8_lossy(unsafe { std::slice::from_raw_parts(gl_error(), n) }).into_owned())
}

/// Plays blocks and gives the loudest sample of each side.
fn peaks(blocks: usize) -> (f32, f32) {
    let (mut l, mut r) = (0f32, 0f32);
    for _ in 0..blocks {
        let out = unsafe { std::slice::from_raw_parts(gl_process(), BLOCK * 2) };
        for f in out.chunks(2) {
            l = l.max(f[0].abs());
            r = r.max(f[1].abs());
        }
    }
    (l, r)
}

fn text(ptr: *const u8, len: u32) -> String {
    String::from_utf8_lossy(unsafe { std::slice::from_raw_parts(ptr, len as usize) }).into_owned()
}

#[test]
fn it_is_the_glicol_it_says() {
    let v = text(gl_version(), gl_version_len());
    assert!(["0.13.4", "0.13.5", "0.14.0-dev"].contains(&v.as_str()), "{v}");
    assert_eq!(gl_block() as usize, BLOCK);
}

#[test]
fn code_plays_and_chains_are_heard_apart() {
    gl_init(48000, 120.0, 42);
    update("a: sin 440 >> mul 0.5\nb: sin 2000 >> mul 0.25\n~quiet: sin 3").unwrap();
    let (l, r) = peaks(20);
    assert!(l > 0.4 && r > 0.4, "{l} {r}");
    assert_eq!(text(gl_chain_names(), gl_chain_names_len()), "a\nb");
    let taps = unsafe { std::slice::from_raw_parts(gl_taps(), 2 * BLOCK * 2) };
    let peak = |s: &[f32]| s.iter().fold(0f32, |m, x| m.max(x.abs()));
    assert!((peak(&taps[..BLOCK * 2]) - 0.5).abs() < 0.01, "a alone");
    assert!((peak(&taps[BLOCK * 2..]) - 0.25).abs() < 0.02, "b alone");
}

#[test]
fn what_cannot_be_read_is_refused_and_the_rest_plays_on() {
    gl_init(48000, 120.0, 42);
    update("a: sin 440 >> mul 0.5").unwrap();
    peaks(4);
    let e = update("a: sin 440 >> mul").unwrap_err();
    assert!(e.starts_with("1\t"), "{e}");
    let e = update("a: sin 440 >> mul ~nothing").unwrap_err();
    assert!(e.contains("no chain called"), "{e}");
    let (l, _) = peaks(4);
    assert!(l > 0.4, "what was playing stopped: {l}");
}

// Glicol's repository, at the commit next/ names, plays only the first step
// of a seq's bar (its parser puts every step at the start), so it is not
// one of the engines susynth-glicol carries yet.
#[test]
#[cfg_attr(feature = "next", ignore = "this Glicol plays only a seq's first step")]
fn a_seq_plays_every_step_and_its_notes_are_told() {
    gl_init(48000, 120.0, 42);
    update("o: seq 60 62 64 65 >> sawsynth 0.01 0.1").unwrap();
    let mut notes = Vec::new();
    for _ in 0..(48000 * 2 / BLOCK) {
        gl_process();
        let n = gl_note_count() as usize;
        let raw = unsafe { std::slice::from_raw_parts(gl_notes(), n * 4) };
        notes.extend(raw.chunks(4).map(|c| c[2].round() as i32));
    }
    assert_eq!(notes, [60, 62, 64, 65], "one bar's notes");
    assert_eq!(text(gl_voices(), gl_voices_len()), "sawsynth\t0.11");
}

#[test]
fn a_sample_plays() {
    gl_init(48000, 120.0, 42);
    let data: Vec<f32> = (0..4800).map(|i| (i as f32 * 0.05).sin() * 0.8).collect();
    let name = "tone";
    assert_eq!(unsafe { gl_add_sample(name.as_ptr(), name.len(), data.as_ptr(), data.len(), 1, 48000) }, 0);
    let e = update("o: seq 60 >> sp \\nothere").unwrap_err();
    assert!(e.contains("no sample called"), "{e}");
    update("o: seq 60 >> sp \\tone").unwrap();
    let (l, r) = peaks(40);
    assert!(l > 0.5 && r > 0.5, "{l} {r}");
}

#[test]
fn a_change_waits_for_the_bar_when_told_to() {
    gl_init(48000, 120.0, 42);
    gl_wait_for_bar(1);
    update("a: sin 440 >> mul 0.5").unwrap();
    peaks(8);
    let before = gl_generation();
    update("a: sin 440 >> mul 0.1").unwrap();
    let (l, _) = peaks(8);
    assert!(l > 0.4, "the change landed before the bar: {l}");
    assert_eq!(gl_generation(), before);
    peaks(48000 * 2 / BLOCK); // past the bar line
    assert_ne!(gl_generation(), before);
    let (l, _) = peaks(8);
    assert!(l < 0.15, "the change did not land at the bar: {l}");
    gl_wait_for_bar(0);
    update("a: sin 440 >> mul 0.3").unwrap();
    let (l, _) = peaks(8);
    assert!((l - 0.3).abs() < 0.05, "the change did not land at once: {l}");
}

#[test]
fn a_number_is_set_as_it_plays() {
    gl_init(48000, 120.0, 42);
    update("a: sin 440 >> mul 0.5").unwrap();
    peaks(4);
    let msg = "a,1,0,0.1";
    assert_eq!(unsafe { gl_send(msg.as_ptr(), msg.len()) }, 0);
    peaks(4);
    let (l, _) = peaks(8);
    assert!((l - 0.1).abs() < 0.02, "{l}");
}

// A sound scaled by an envelope: 0.13.4 plays it on both sides, and from
// 0.13.5 on it is on the left alone. So each engine is the Glicol it says.
#[test]
fn an_envelope_is_as_this_glicol_has_it() {
    gl_init(48000, 120.0, 42);
    update("o: sin 440 >> mul ~e\n~e: imp 4 >> envperc 0.01 0.2").unwrap();
    let (l, r) = peaks(100);
    assert!(l > 0.5, "{l}");
    if cfg!(feature = "v0134") {
        assert!(r > 0.5, "0.13.4 plays the right side: {r}");
    } else {
        assert!(r == 0.0, "0.13.5 and later leave the right side silent: {r}");
    }
}
