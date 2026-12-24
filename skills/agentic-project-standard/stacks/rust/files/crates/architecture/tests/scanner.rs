//! The tests that guard the guards: every other test asserts an absence, so the scanner must
//! be proven to find what it claims to find, and to ignore comments and strings.

use std::path::Path;

use architecture::{absolute, module_of, references, strip};

#[test]
fn finds_paths_in_use_trees_and_expressions() {
    let src = "use crate::infrastructure::db;\nuse sqlx::PgPool;\nfn f() { let x = crate::application::service::run(); }\n";
    let paths: Vec<String> = references(src).into_iter().map(|r| r.path).collect();
    assert!(
        paths.contains(&"crate::infrastructure::db".to_string()),
        "{paths:?}"
    );
    assert!(paths.contains(&"sqlx::PgPool".to_string()), "{paths:?}");
    assert!(
        paths.contains(&"crate::application::service::run".to_string()),
        "{paths:?}"
    );
}

#[test]
fn ignores_comments_and_strings() {
    let src = "// use crate::infrastructure::a;\n/* use sqlx::b; /* nested */ */\nlet s = \"crate::api::c\";\nlet r = r#\"crate::api::d\"#;\nuse crate::domain::ok;\n";
    let paths: Vec<String> = references(src).into_iter().map(|r| r.path).collect();
    assert_eq!(paths, vec!["crate::domain::ok".to_string()]);
}

#[test]
fn strip_keeps_line_numbers() {
    let src = "/* a\nb */\nuse crate::x::y;\n";
    assert_eq!(strip(src).lines().count(), src.lines().count());
    assert_eq!(references(src)[0].line, 3);
}

#[test]
fn writes_out_every_leaf_of_a_use_tree() {
    // Token by token, `crate::{infrastructure::db}` reads as `infrastructure::db`, which no rule about
    // `crate::infrastructure` matches.
    let src = "use crate::{\n    application::{ports::Notes, self},\n    infrastructure::db as store,\n    domain,\n};\npub(crate) use sqlx as database;\nfn f() {}\n";
    let paths: Vec<String> = references(src).into_iter().map(|r| r.path).collect();
    assert_eq!(
        paths,
        vec![
            "crate::application::ports::Notes".to_string(),
            "crate::application".to_string(),
            "crate::infrastructure::db".to_string(),
            "crate::domain".to_string(),
            "sqlx".to_string(),
        ]
    );
}

#[test]
fn a_use_tree_keeps_the_line_it_starts_on() {
    let src = "fn a() {}\nuse crate::{\n    domain,\n};\nfn b() { crate::api::run(); }\n";
    let found: Vec<(usize, String)> = references(src).into_iter().map(|r| (r.line, r.path)).collect();
    assert_eq!(
        found,
        vec![
            (2, "crate::domain".to_string()),
            (5, "crate::api::run".to_string())
        ]
    );
}

#[test]
fn makes_self_and_super_paths_absolute() {
    let module = ["application".to_string(), "use_cases".to_string()];
    assert_eq!(
        absolute("super::super::infrastructure::db", &module),
        "crate::infrastructure::db"
    );
    assert_eq!(
        absolute("super::ports::Notes", &module),
        "crate::application::ports::Notes"
    );
    assert_eq!(
        absolute("self::add::Add", &module),
        "crate::application::use_cases::add::Add"
    );
    assert_eq!(absolute("crate::domain::Note", &module), "crate::domain::Note");
    assert_eq!(absolute("sqlx::PgPool", &module), "sqlx::PgPool");
}

#[test]
fn reads_a_files_module_path_from_where_it_is() {
    let src = Path::new("crates/billing/src");
    let of = |file: &str| module_of(src, &src.join(file)).join("::");
    assert_eq!(of("domain/model/invoice.rs"), "domain::model::invoice");
    assert_eq!(of("domain/mod.rs"), "domain");
    assert_eq!(of("api.rs"), "api");
    assert_eq!(of("lib.rs"), "");
}
