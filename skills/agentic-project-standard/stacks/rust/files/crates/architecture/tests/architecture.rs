//! Architecture rules (docs/architecture/architecture.md), enforced statically.
//!
//! The compiler already enforces two rules: crate visibility (a module's public API is what its
//! `lib.rs` exports) and the absence of dependency cycles between crates. These tests cover the
//! rest: layering inside module crates, private internals, and the shared kernel staying innermost.

use std::fs;

use architecture::{
    IO_CRATES, STORAGE_AND_CLIENT_CRATES, file_references, layer_of, module_crates, rust_files,
    workspace_root,
};

fn report(rule: &str, violations: &[String]) {
    assert!(
        violations.is_empty(),
        "{} violation(s) of: {rule}\n  {}",
        violations.len(),
        violations.join("\n  ")
    );
}

fn read(path: &std::path::Path) -> String {
    fs::read_to_string(path).unwrap_or_default()
}

#[test]
fn modules_have_an_application_layer_and_only_known_layers() {
    let root = workspace_root();
    let mut v = Vec::new();
    for m in module_crates(&root) {
        let src = root.join("crates").join(&m).join("src");
        let layers: Vec<String> = rust_files(&src)
            .iter()
            .filter_map(|f| layer_of(&src, f))
            .collect();
        if !layers.iter().any(|l| l == "application") {
            v.push(format!("{m}: missing src/application"));
        }
        for l in layers {
            if !["lib", "domain", "application", "infrastructure", "api", "workers"].contains(&l.as_str()) {
                v.push(format!("{m}: unknown layer src/{l}"));
            }
        }
    }
    report("module layout", &v);
}

#[test]
fn internals_are_private() {
    // Only the application layer's public API may be `pub`. Other layers are `mod` or `pub(crate) mod`.
    let root = workspace_root();
    let mut v = Vec::new();
    for m in module_crates(&root) {
        let lib = root.join("crates").join(&m).join("src").join("lib.rs");
        for (n, line) in read(&lib).lines().enumerate() {
            let t = line.trim();
            for layer in ["domain", "infrastructure", "api", "workers"] {
                if t.starts_with(&format!("pub mod {layer}")) {
                    v.push(format!(
                        "crates/{m}/src/lib.rs:{} exposes `{layer}`; make it `pub(crate) mod`",
                        n + 1
                    ));
                }
            }
        }
    }
    report("a module exposes only its application API", &v);
}

#[test]
fn domain_is_pure() {
    let root = workspace_root();
    let mut v = Vec::new();
    for m in module_crates(&root) {
        let src = root.join("crates").join(&m).join("src");
        for f in rust_files(&src.join("domain"))
            .into_iter()
            .chain([src.join("domain.rs")])
        {
            for r in file_references(&src, &f) {
                let first = r.path.split("::").next().unwrap_or_default();
                let bad_layer = [
                    "crate::application",
                    "crate::infrastructure",
                    "crate::api",
                    "crate::workers",
                ]
                .iter()
                .any(|p| r.path.starts_with(p));
                if bad_layer || IO_CRATES.contains(&first) {
                    v.push(format!("{}:{} uses {}", f.display(), r.line, r.path));
                }
            }
        }
    }
    report("domain uses only std, shared_kernel and its own domain", &v);
}

#[test]
fn application_does_not_use_adapters() {
    let root = workspace_root();
    let mut v = Vec::new();
    for m in module_crates(&root) {
        let src = root.join("crates").join(&m).join("src");
        for f in rust_files(&src.join("application")) {
            if f.components().any(|c| c.as_os_str() == "providers") {
                continue;
            }
            for r in file_references(&src, &f) {
                if r.path.starts_with("crate::infrastructure") || r.path.starts_with("crate::api") {
                    v.push(format!("{}:{} uses {}", f.display(), r.line, r.path));
                }
            }
        }
    }
    report(
        "application depends on ports; wire adapters in application/providers",
        &v,
    );
}

#[test]
fn driving_adapters_are_thin() {
    // `api` and `workers` call into the module: parse the input, call the application, map the result.
    // They reach neither the domain nor infrastructure, and use no storage or network client.
    let root = workspace_root();
    let mut v = Vec::new();
    for m in module_crates(&root) {
        let src = root.join("crates").join(&m).join("src");
        for layer in ["api", "workers"] {
            for f in rust_files(&src.join(layer))
                .into_iter()
                .chain([src.join(format!("{layer}.rs"))])
            {
                for r in file_references(&src, &f) {
                    let first = r.path.split("::").next().unwrap_or_default();
                    let inner =
                        r.path.starts_with("crate::infrastructure") || r.path.starts_with("crate::domain");
                    if inner || STORAGE_AND_CLIENT_CRATES.contains(&first) {
                        v.push(format!("{}:{} uses {}", f.display(), r.line, r.path));
                    }
                }
            }
        }
    }
    report(
        "driving adapters (api, workers) use only crate::application: no domain, infrastructure, storage or client crate",
        &v,
    );
}

#[test]
fn shared_kernel_depends_on_no_module() {
    let root = workspace_root();
    let manifest = read(&root.join("crates").join("shared_kernel").join("Cargo.toml"));
    let v: Vec<String> = module_crates(&root)
        .into_iter()
        .filter(|m| {
            manifest
                .lines()
                .any(|l| l.trim_start().starts_with(&format!("{m} ")))
        })
        .map(|m| format!("crates/shared_kernel/Cargo.toml depends on module `{m}`"))
        .collect();
    report("shared_kernel is innermost", &v);
}
