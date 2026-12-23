//! Composition root: reads configuration once, wires adapters to ports and runs the process.
//!
//! Runtime contract (docs/runbooks/runtime.md):
//!
//! ```text
//! app            serve HTTP on HOST:PORT (defaults 127.0.0.1:8080; the image sets HOST=0.0.0.0)
//! app migrate    apply schema migrations, then exit (its own step or Job, never at startup)
//! ```
//!
//! `/healthz` answers while the process is alive; `/readyz` once it can take traffic. On SIGTERM it
//! stops accepting work, finishes in-flight requests and exits 0. Logs are JSON lines on stdout; each
//! request gets an ID (`X-Request-ID`) and one line that names and costs it.
//!
//! This is a deliberately tiny std-only HTTP responder so the starter has one small dependency
//! (`signal-hook`, for SIGTERM). Swap in your web framework (axum, actix-web, ...) when you need one;
//! keep the same contract.

use std::collections::hash_map::RandomState;
use std::fmt::Write as _;
use std::hash::BuildHasher;
use std::io::{self, BufRead, BufReader, Read, Write};
use std::net::{TcpListener, TcpStream};
use std::process::ExitCode;
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::thread;
use std::time::{Duration, Instant};

const READ_TIMEOUT: Duration = Duration::from_secs(5);
const POLL: Duration = Duration::from_millis(50);
const MAX_REQUEST_HEAD: u64 = 16 * 1024; // request line + headers; the rest is never read
const REQUEST_ID_HEADER: &str = "X-Request-ID";

static REQUESTS: AtomicU64 = AtomicU64::new(0);

fn main() -> ExitCode {
    let _ = shared_kernel::VERSION;
    let command = std::env::args().nth(1).unwrap_or_else(|| "serve".to_owned());
    let result = match command.as_str() {
        "serve" => serve_from_env(),
        "migrate" => {
            log("info", "migrate: no migrations yet"); // wire your migration tool here
            Ok(())
        }
        other => {
            log(
                "error",
                &format!("unknown command {other:?} (use: serve, migrate)"),
            );
            return ExitCode::from(2);
        }
    };
    match result {
        Ok(()) => ExitCode::SUCCESS,
        Err(err) => {
            log("error", &format!("exiting: {err}"));
            ExitCode::FAILURE
        }
    }
}

fn serve_from_env() -> io::Result<()> {
    let host = std::env::var("HOST").unwrap_or_else(|_| "127.0.0.1".to_owned());
    let port: u16 = std::env::var("PORT")
        .unwrap_or_else(|_| "8080".to_owned())
        .parse()
        .map_err(|e| io::Error::new(io::ErrorKind::InvalidInput, format!("PORT: {e}")))?;
    let stop = Arc::new(AtomicBool::new(false));
    for signal in [signal_hook::consts::SIGTERM, signal_hook::consts::SIGINT] {
        signal_hook::flag::register(signal, Arc::clone(&stop))?;
    }
    let listener = TcpListener::bind((host.as_str(), port))?;
    log("info", &format!("listening on {host}:{port}"));
    serve(&listener, &stop)?;
    log("info", "shut down cleanly");
    Ok(())
}

/// Accepts connections until `stop` is set, then waits for in-flight requests to finish.
fn serve(listener: &TcpListener, stop: &AtomicBool) -> io::Result<()> {
    listener.set_nonblocking(true)?;
    let mut in_flight = Vec::new();
    while !stop.load(Ordering::Relaxed) {
        match listener.accept() {
            Ok((stream, _)) => in_flight.push(thread::spawn(move || handle(stream))),
            Err(e) if e.kind() == io::ErrorKind::WouldBlock => thread::sleep(POLL),
            Err(e) => return Err(e),
        }
        in_flight.retain(|h| !h.is_finished());
    }
    log("info", "shutting down");
    for h in in_flight {
        if h.join().is_err() {
            log("error", "a request handler panicked");
        }
    }
    Ok(())
}

fn handle(stream: TcpStream) {
    if let Err(e) = respond(stream) {
        log("error", &format!("request failed: {e}"));
    }
}

/// The parts of a request this server reads: the request line and one header.
struct Request {
    method: String,
    path: String,
    incoming_id: Option<String>,
}

fn read_request(stream: &TcpStream) -> io::Result<Request> {
    let mut reader = BufReader::new(stream).take(MAX_REQUEST_HEAD);
    let mut line = String::new();
    reader.read_line(&mut line)?;
    let mut parts = line.split_whitespace();
    let method = parts.next().unwrap_or_default().to_owned();
    let target = parts.next().unwrap_or_default();
    let path = target.split('?').next().unwrap_or_default().to_owned();
    let mut incoming_id = None;
    loop {
        line.clear();
        if reader.read_line(&mut line)? == 0 || line.trim().is_empty() {
            break;
        }
        if let Some((name, value)) = line.split_once(':')
            && name.trim().eq_ignore_ascii_case(REQUEST_ID_HEADER)
        {
            incoming_id = Some(value.trim().to_owned());
        }
    }
    Ok(Request {
        method,
        path,
        incoming_id,
    })
}

fn respond(mut stream: TcpStream) -> io::Result<()> {
    let began = Instant::now();
    stream.set_nonblocking(false)?;
    stream.set_read_timeout(Some(READ_TIMEOUT))?;
    let request = read_request(&stream)?;
    let id = request
        .incoming_id
        .filter(|id| valid_request_id(id))
        .unwrap_or_else(new_request_id);
    let (status, body) = route(&request.method, &request.path);
    let result = write!(
        stream,
        "HTTP/1.1 {status}\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: {}\r\n{REQUEST_ID_HEADER}: {id}\r\nConnection: close\r\n\r\n{body}",
        body.len()
    )
    .and_then(|()| stream.flush());
    // One line per request: the route, never the raw path, which can carry IDs or personal data.
    // Health probes log at debug: the platform sends one every few seconds.
    let found = status.starts_with("200");
    log_fields(
        if found { "debug" } else { "info" },
        "request",
        &[
            ("request_id", json_string(&id)),
            ("method", json_string(&request.method)),
            (
                "route",
                json_string(if found { &request.path } else { "unmatched" }),
            ),
            ("status", status[..3].to_owned()),
            (
                "duration_ms",
                format!("{:.3}", began.elapsed().as_secs_f64() * 1000.0),
            ),
        ],
    );
    result
}

/// Readiness: add dependency checks (database, queue) to `/readyz`.
fn route(method: &str, path: &str) -> (&'static str, &'static str) {
    match (method, path) {
        ("GET", "/healthz" | "/readyz") => ("200 OK", "ok\n"),
        _ => ("404 Not Found", "not found\n"),
    }
}

/// An incoming ID is kept only when it is short and plain, so a caller can't inject text into the logs.
fn valid_request_id(id: &str) -> bool {
    (1..=128).contains(&id.len())
        && id
            .bytes()
            .all(|b| b.is_ascii_alphanumeric() || b".-_:".contains(&b))
}

/// A unique ID (not a secret): `RandomState` is seeded from the OS, and the counter differs per request.
fn new_request_id() -> String {
    let n = REQUESTS.fetch_add(1, Ordering::Relaxed);
    let state = RandomState::new();
    format!("{:016x}{:016x}", state.hash_one(n), state.hash_one((n, 1_u8)))
}

fn json_string(s: &str) -> String {
    let mut out = String::with_capacity(s.len() + 2);
    out.push('"');
    for c in s.chars() {
        match c {
            '"' => out.push_str("\\\""),
            '\\' => out.push_str("\\\\"),
            '\n' => out.push_str("\\n"),
            c if c.is_control() => {
                let _ = write!(out, "\\u{:04x}", u32::from(c));
            }
            c => out.push(c),
        }
    }
    out.push('"');
    out
}

fn log(level: &str, msg: &str) {
    log_fields(level, msg, &[]);
}

/// One JSON line on stdout; `fields` values are already JSON. Debug lines need `LOG_LEVEL=debug`.
fn log_fields(level: &str, msg: &str, fields: &[(&str, String)]) {
    if level == "debug" && std::env::var("LOG_LEVEL").as_deref() != Ok("debug") {
        return;
    }
    let mut line = format!(r#"{{"level":"{level}","msg":{}"#, json_string(msg));
    for (key, value) in fields {
        let _ = write!(line, r#","{key}":{value}"#);
    }
    line.push('}');
    // Logging must never take the process down; a closed stdout is not worth crashing for.
    let _ = writeln!(io::stdout().lock(), "{line}");
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::Read;

    #[test]
    fn routes_health_endpoints() {
        assert_eq!(route("GET", "/healthz").0, "200 OK");
        assert_eq!(route("GET", "/readyz").0, "200 OK");
        assert_eq!(route("GET", "/nope").0, "404 Not Found");
        assert_eq!(route("POST", "/healthz").0, "404 Not Found");
    }

    fn get(addr: std::net::SocketAddr, head: &str) -> String {
        let mut conn = TcpStream::connect(addr).unwrap();
        conn.write_all(head.as_bytes()).unwrap();
        let mut reply = String::new();
        conn.read_to_string(&mut reply).unwrap();
        reply
    }

    #[test]
    fn each_request_gets_an_id_back() {
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let addr = listener.local_addr().unwrap();
        let stop = Arc::new(AtomicBool::new(false));
        let server = {
            let stop = Arc::clone(&stop);
            thread::spawn(move || serve(&listener, &stop))
        };
        let kept = get(
            addr,
            "GET /healthz?x=1 HTTP/1.1\r\nHost: x\r\nx-request-id: edge-1\r\n\r\n",
        );
        assert!(kept.starts_with("HTTP/1.1 200 OK"), "{kept}");
        assert!(kept.contains("X-Request-ID: edge-1\r\n"), "{kept}");
        let replaced = get(addr, "GET /nope HTTP/1.1\r\nX-Request-ID: a\"b\r\n\r\n");
        let id = replaced
            .lines()
            .find_map(|l| l.strip_prefix("X-Request-ID: "))
            .unwrap();
        assert_eq!(id.len(), 32, "{replaced}");
        stop.store(true, Ordering::Relaxed);
        server.join().unwrap().unwrap();
    }

    #[test]
    fn request_ids_are_checked_and_unique() {
        assert!(valid_request_id("edge-7f3a.1:x_y"));
        for bad in ["", "has space", "new\nline", "quote\"", &"a".repeat(129)] {
            assert!(!valid_request_id(bad), "{bad:?}");
        }
        assert_ne!(new_request_id(), new_request_id());
    }

    #[test]
    fn json_strings_are_escaped() {
        assert_eq!(json_string("a\"b\\c\nd\u{1}"), r#""a\"b\\c\nd\u0001""#);
    }

    #[test]
    fn serves_then_stops_cleanly() {
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let addr = listener.local_addr().unwrap();
        let stop = Arc::new(AtomicBool::new(false));
        let server = {
            let stop = Arc::clone(&stop);
            thread::spawn(move || serve(&listener, &stop))
        };
        let mut conn = TcpStream::connect(addr).unwrap();
        conn.write_all(b"GET /healthz HTTP/1.1\r\nHost: x\r\n\r\n")
            .unwrap();
        let mut reply = String::new();
        conn.read_to_string(&mut reply).unwrap();
        assert!(reply.starts_with("HTTP/1.1 200 OK"), "{reply}");
        stop.store(true, Ordering::Relaxed);
        server.join().unwrap().unwrap();
    }
}
