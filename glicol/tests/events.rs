//! The notes and chains each set in testdata/events gives, kept beside it
//! (NAME.events), so a change to the shim or to Glicol that changes what
//! the host is told shows as a difference. UPDATE_EVENTS=1 writes them
//! afresh. A set NAME.then.glicol is given halfway through NAME.glicol.

use std::path::Path;

#[test]
fn events_are_as_kept() {
    let dir = Path::new(env!("CARGO_MANIFEST_DIR")).join("testdata/events");
    let mut sets: Vec<_> = std::fs::read_dir(&dir)
        .unwrap()
        .filter_map(|e| e.ok().map(|e| e.path()))
        .filter(|p| p.to_string_lossy().ends_with(".glicol") && !p.to_string_lossy().ends_with(".then.glicol"))
        .collect();
    sets.sort();
    assert!(!sets.is_empty(), "no sets in {}", dir.display());
    let update = std::env::var("UPDATE_EVENTS").is_ok();
    let mut wrong = Vec::new();
    for set in sets {
        let code = std::fs::read_to_string(&set).unwrap();
        let then_path = set.with_extension("then.glicol");
        let then = std::fs::read_to_string(&then_path).ok();
        let got = glicol_host::tools::events(&code, 6.0, then.as_deref());
        let kept = set.with_extension("events");
        if update {
            std::fs::write(&kept, &got).unwrap();
            continue;
        }
        let want = std::fs::read_to_string(&kept).unwrap_or_default();
        if got != want {
            let first = got.lines().zip(want.lines()).position(|(a, b)| a != b).unwrap_or(got.lines().count().min(want.lines().count()));
            wrong.push(format!(
                "{}: line {}: got {:?}, kept {:?}",
                set.display(),
                first + 1,
                got.lines().nth(first),
                want.lines().nth(first)
            ));
        }
    }
    assert!(wrong.is_empty(), "events differ (UPDATE_EVENTS=1 keeps the new ones):\n{}", wrong.join("\n"));
}

#[test]
fn bench_runs() {
    let b = glicol_host::tools::bench("// bpm 120\nkick: seq 60 _ 60 _ >> sp \\808bd\nlead: saw 220 >> lpf 800.0 1.0 >> mul 0.1", 2.0, 0.01).unwrap();
    assert!(b.steps.len() >= 190 && b.load() > 0.0, "{b:?}");
    assert!(glicol_host::tools::bench("a: nosuch 1", 2.0, 0.01).unwrap_err().contains("line 1"));
}
