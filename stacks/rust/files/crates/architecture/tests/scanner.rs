//! The tests that guard the guards: every other test asserts an absence, so the scanner must
//! be proven to find what it claims to find, and to ignore comments and strings.

use architecture::{references, strip};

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
