use std::fmt::Write as _;
use std::path::PathBuf;

fn main() {
    println!("cargo:rerun-if-changed=ui");
    println!("cargo:rerun-if-changed=assets/fonts");
    println!("cargo:rerun-if-changed=assets/icons.txt");

    generate_icons();
    // The project folder: slint-project.json gives the main file and the edition.
    slint_build::compile(".").expect("ui/panel.slint compiles");
}

fn generate_icons() {
    let manifest_dir = PathBuf::from(std::env::var_os("CARGO_MANIFEST_DIR").unwrap());
    let source = manifest_dir.join("assets/icons.txt");
    let text = std::fs::read_to_string(&source)
        .unwrap_or_else(|e| panic!("reading {}: {e}", source.display()));

    let mut out = String::from("pub(crate) const ICONS: &[(&str, char)] = &[\n");
    let mut previous: Option<&str> = None;
    for (index, raw) in text.lines().enumerate() {
        let line = raw.trim();
        if line.is_empty() || line.starts_with('#') {
            continue;
        }
        let line_no = index + 1;
        let (name, code) = line
            .split_once(' ')
            .unwrap_or_else(|| panic!("assets/icons.txt:{line_no}: expected `<name> <hex>`"));
        if let Some(prev) = previous {
            assert!(
                prev < name,
                "assets/icons.txt:{line_no}: icons must be strictly sorted and unique ({prev:?} >= {name:?})"
            );
        }
        previous = Some(name);
        let value = u32::from_str_radix(code.trim(), 16)
            .unwrap_or_else(|e| panic!("assets/icons.txt:{line_no}: bad hex {code:?}: {e}"));
        assert!(
            (0xF0000..=0xFFFFD).contains(&value),
            "assets/icons.txt:{line_no}: codepoint U+{value:X} outside MDI PUA range"
        );
        let _ = writeln!(out, "    ({name:?}, '\\u{{{value:05X}}}'),");
    }
    out.push_str("];\n");

    let out_dir = PathBuf::from(std::env::var_os("OUT_DIR").unwrap());
    std::fs::write(out_dir.join("icons.rs"), out).expect("writing generated icons.rs");
}
