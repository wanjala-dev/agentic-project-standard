//! Static scanner for the architecture tests. Reads files as text; links no application code.
//!
//! Module crates are every crate under `crates/` except [`NOT_MODULES`]. Inside a module crate,
//! layers are top-level modules: `domain`, `application`, `infrastructure`, `api`.

use std::fs;
use std::path::{Path, PathBuf};

/// Crates under `crates/` that are not bounded-context modules.
pub const NOT_MODULES: &[&str] = &["app", "architecture", "shared_kernel", "shared_platform"];

/// Third-party crates that do IO; the domain layer must not use them.
pub const IO_CRATES: &[&str] = &[
    "sqlx",
    "diesel",
    "sea_orm",
    "reqwest",
    "hyper",
    "axum",
    "actix_web",
    "tonic",
    "redis",
    "lapin",
    "rdkafka",
    "aws_sdk_s3",
    "aws_config",
    "tokio_postgres",
];

/// Storage and network-client crates. Driving adapters (`api`, `workers`) must not use them: reading
/// rows and calling other systems belongs behind a port, in `infrastructure`.
pub const STORAGE_AND_CLIENT_CRATES: &[&str] = &[
    "sqlx",
    "diesel",
    "sea_orm",
    "tokio_postgres",
    "redis",
    "reqwest",
    "aws_sdk_s3",
    "aws_config",
];

/// Remove comments and the contents of string/char literals, keeping line numbers intact.
#[must_use]
pub fn strip(src: &str) -> String {
    let chars: Vec<char> = src.chars().collect();
    let mut out = String::with_capacity(src.len());
    let mut i = 0;
    let keep_newlines = |s: &[char]| {
        s.iter()
            .map(|c| if *c == '\n' { '\n' } else { ' ' })
            .collect::<String>()
    };
    while i < chars.len() {
        let c = chars[i];
        let next = chars.get(i + 1).copied().unwrap_or('\0');
        if c == '/' && next == '/' {
            while i < chars.len() && chars[i] != '\n' {
                i += 1;
            }
        } else if c == '/' && next == '*' {
            let (mut depth, start) = (1, i);
            i += 2;
            while i < chars.len() && depth > 0 {
                if chars[i] == '/' && chars.get(i + 1) == Some(&'*') {
                    depth += 1;
                    i += 2;
                } else if chars[i] == '*' && chars.get(i + 1) == Some(&'/') {
                    depth -= 1;
                    i += 2;
                } else {
                    i += 1;
                }
            }
            out.push_str(&keep_newlines(&chars[start..i.min(chars.len())]));
        } else if c == 'r'
            && (next == '"' || next == '#')
            && !chars
                .get(i.wrapping_sub(1))
                .is_some_and(|p| p.is_alphanumeric() || *p == '_')
        {
            let start = i;
            i += 1;
            let mut hashes = 0;
            while chars.get(i) == Some(&'#') {
                hashes += 1;
                i += 1;
            }
            if chars.get(i) == Some(&'"') {
                i += 1;
                loop {
                    if i >= chars.len() {
                        break;
                    }
                    if chars[i] == '"' && (0..hashes).all(|k| chars.get(i + 1 + k) == Some(&'#')) {
                        i += 1 + hashes;
                        break;
                    }
                    i += 1;
                }
                out.push_str(&keep_newlines(&chars[start..i.min(chars.len())]));
            } else {
                out.extend(&chars[start..i]);
            }
        } else if c == '"' {
            let start = i;
            i += 1;
            while i < chars.len() && chars[i] != '"' {
                if chars[i] == '\\' {
                    i += 1;
                }
                i += 1;
            }
            i += 1;
            out.push_str(&keep_newlines(&chars[start..i.min(chars.len())]));
        } else {
            out.push(c);
            i += 1;
        }
    }
    out
}

/// A path reference found in source: `crate::infrastructure::db`, `sqlx::query`, …
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Reference {
    /// 1-based line number.
    pub line: usize,
    /// The full path, e.g. `crate::infrastructure::db`.
    pub path: String,
}

/// Every path the (stripped) source names: each leaf of every `use` tree, written out in full, and
/// every `a::b::c`-style path elsewhere.
///
/// `use crate::{infrastructure::db, domain}` is `crate::infrastructure::db` and `crate::domain`: read
/// token by token it would be `infrastructure::db`, which no rule about `crate::infrastructure` matches.
#[must_use]
pub fn references(src: &str) -> Vec<Reference> {
    let (rest, mut found) = use_trees(&strip(src));
    for (idx, line) in rest.lines().enumerate() {
        let chars: Vec<char> = line.chars().collect();
        let mut i = 0;
        while i < chars.len() {
            if chars[i].is_alphabetic() || chars[i] == '_' {
                let start = i;
                while i < chars.len() && (chars[i].is_alphanumeric() || chars[i] == '_' || chars[i] == ':') {
                    i += 1;
                }
                let token: String = chars[start..i].iter().collect();
                let token = token.trim_end_matches(':').to_string();
                if token.contains("::") {
                    found.push(Reference {
                        line: idx + 1,
                        path: token,
                    });
                }
            } else {
                i += 1;
            }
        }
    }
    found.sort_by_key(|r| r.line);
    found
}

/// Takes the `use` declarations out of stripped source: returns the source with each one blanked
/// (line numbers kept) and one reference per leaf of its tree, on the line where it starts.
fn use_trees(clean: &str) -> (String, Vec<Reference>) {
    let chars: Vec<char> = clean.chars().collect();
    let word = |c: Option<&char>| c.is_some_and(|c| c.is_alphanumeric() || *c == '_');
    let mut rest = String::with_capacity(clean.len());
    let mut found = Vec::new();
    let (mut i, mut line) = (0, 1);
    while i < chars.len() {
        let is_use = chars[i..].starts_with(&['u', 's', 'e'])
            && !word(i.checked_sub(1).and_then(|p| chars.get(p)))
            && chars.get(i + 3).is_some_and(|c| c.is_whitespace());
        if is_use {
            let end = chars[i..]
                .iter()
                .position(|c| *c == ';')
                .map_or(chars.len(), |n| i + n);
            let tree: String = chars[i + 3..end].iter().collect();
            let mut paths = Vec::new();
            expand(&tree, "", &mut paths);
            found.extend(paths.into_iter().map(|path| Reference { line, path }));
            for c in &chars[i..end] {
                rest.push(if *c == '\n' { '\n' } else { ' ' });
                line += usize::from(*c == '\n');
            }
            i = end;
        } else {
            line += usize::from(chars[i] == '\n');
            rest.push(chars[i]);
            i += 1;
        }
    }
    (rest, found)
}

/// Writes out a `use` tree under `prefix`: `a::{b, c::{d, self}, e as f}` is `a::b`, `a::c::d`, `a::c`, `a::e`.
fn expand(tree: &str, prefix: &str, out: &mut Vec<String>) {
    let join = |head: &str| match (prefix.is_empty(), head.is_empty()) {
        (true, _) => head.to_string(),
        (false, true) => prefix.to_string(),
        (false, false) => format!("{prefix}::{head}"),
    };
    let tree = tree.trim();
    if let (Some(open), Some(close)) = (tree.find('{'), tree.rfind('}')) {
        let base = join(tree[..open].trim().trim_end_matches("::").trim());
        let (mut depth, mut start) = (0_usize, open + 1);
        for (at, c) in tree[..close].char_indices().filter(|(at, _)| *at > open) {
            match c {
                '{' => depth += 1,
                '}' => depth = depth.saturating_sub(1),
                ',' if depth == 0 => {
                    expand(&tree[start..at], &base, out);
                    start = at + 1;
                }
                _ => {}
            }
        }
        expand(&tree[start..close], &base, out);
    } else {
        // `path as alias`: the alias names nothing new.
        match tree.split_whitespace().next() {
            None => {}
            Some("self") => out.push(prefix.to_string()),
            Some(leaf) => out.push(join(leaf)),
        }
    }
}

/// A path made absolute for a file whose module path is `module` (`["application", "use_cases"]`):
/// `self::x` and `super::x` become `crate::…::x`. Any other path is returned as written.
///
/// Inside an inline `mod name { … }` block, `super` is one level deeper than the file; such a path is
/// resolved as if it stood at the top of the file.
#[must_use]
pub fn absolute(path: &str, module: &[String]) -> String {
    let mut segments = path.split("::").peekable();
    let mut base: Vec<&str> = module.iter().map(String::as_str).collect();
    match segments.peek() {
        Some(&"self") => {
            segments.next();
        }
        Some(&"super") => {
            while segments.peek() == Some(&"super") {
                segments.next();
                base.pop();
            }
        }
        _ => return path.to_string(),
    }
    std::iter::once("crate")
        .chain(base)
        .chain(segments)
        .collect::<Vec<_>>()
        .join("::")
}

/// The module path of a file inside a crate's `src/`: `src/domain/model/note.rs` is
/// `["domain", "model", "note"]`; `src/domain/mod.rs` and `src/domain.rs` are `["domain"]`; `src/lib.rs`
/// is `[]`.
#[must_use]
pub fn module_of(src_dir: &Path, file: &Path) -> Vec<String> {
    let mut parts: Vec<String> = file
        .strip_prefix(src_dir)
        .unwrap_or(file)
        .with_extension("")
        .components()
        .filter_map(|c| c.as_os_str().to_str().map(str::to_string))
        .collect();
    if parts.last().is_some_and(|l| l == "mod") || parts == ["lib"] || parts == ["main"] {
        parts.pop();
    }
    parts
}

/// Every reference in a file, with `self::` and `super::` paths made absolute. A missing file has none.
#[must_use]
pub fn file_references(src_dir: &Path, file: &Path) -> Vec<Reference> {
    let module = module_of(src_dir, file);
    references(&fs::read_to_string(file).unwrap_or_default())
        .into_iter()
        .map(|r| Reference {
            line: r.line,
            path: absolute(&r.path, &module),
        })
        .collect()
}

/// Workspace root (two levels above this crate's manifest).
#[must_use]
pub fn workspace_root() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("..").join("..")
}

/// Names of module crates under `crates/`.
#[must_use]
pub fn module_crates(root: &Path) -> Vec<String> {
    let Ok(rd) = fs::read_dir(root.join("crates")) else {
        return Vec::new();
    };
    let mut names: Vec<String> = rd
        .filter_map(Result::ok)
        .filter(|e| e.path().is_dir())
        .filter_map(|e| e.file_name().into_string().ok())
        .filter(|n| !NOT_MODULES.contains(&n.as_str()) && !n.starts_with('.'))
        .collect();
    names.sort();
    names
}

/// All `.rs` files under a directory.
#[must_use]
pub fn rust_files(dir: &Path) -> Vec<PathBuf> {
    let mut out = Vec::new();
    if let Ok(rd) = fs::read_dir(dir) {
        for entry in rd.filter_map(Result::ok) {
            let path = entry.path();
            if path.is_dir() {
                out.extend(rust_files(&path));
            } else if path.extension().is_some_and(|e| e == "rs") {
                out.push(path);
            }
        }
    }
    out.sort();
    out
}

/// The layer a file belongs to inside a crate's `src/`: `src/domain/x.rs` or `src/domain.rs` → `domain`.
#[must_use]
pub fn layer_of(src_dir: &Path, file: &Path) -> Option<String> {
    let rel = file.strip_prefix(src_dir).ok()?;
    let first = rel.components().next()?.as_os_str().to_str()?;
    Some(first.trim_end_matches(".rs").to_string())
}
