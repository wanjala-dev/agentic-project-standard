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

/// Every `a::b::c`-style path in the (stripped) source, including those inside `use` trees.
#[must_use]
pub fn references(src: &str) -> Vec<Reference> {
    let clean = strip(src);
    let mut found = Vec::new();
    for (idx, line) in clean.lines().enumerate() {
        let bytes: Vec<char> = line.chars().collect();
        let mut i = 0;
        while i < bytes.len() {
            if bytes[i].is_alphabetic() || bytes[i] == '_' {
                let start = i;
                while i < bytes.len() && (bytes[i].is_alphanumeric() || bytes[i] == '_' || bytes[i] == ':') {
                    i += 1;
                }
                let token: String = bytes[start..i].iter().collect();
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
    found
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
