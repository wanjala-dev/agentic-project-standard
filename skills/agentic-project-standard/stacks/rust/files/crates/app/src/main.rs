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
//! stops accepting work, finishes in-flight requests and exits 0. Logs are JSON lines on stdout.
//!
//! This is a deliberately tiny std-only HTTP responder so the starter has one small dependency
//! (`signal-hook`, for SIGTERM). Swap in your web framework (axum, actix-web, ...) when you need one;
//! keep the same contract.

use std::io::{self, BufRead, BufReader, Write};
use std::net::{TcpListener, TcpStream};
use std::process::ExitCode;
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};
use std::thread;
use std::time::Duration;

const READ_TIMEOUT: Duration = Duration::from_secs(5);
const POLL: Duration = Duration::from_millis(50);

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

fn respond(mut stream: TcpStream) -> io::Result<()> {
    stream.set_nonblocking(false)?;
    stream.set_read_timeout(Some(READ_TIMEOUT))?;
    let mut request_line = String::new();
    BufReader::new(&stream).read_line(&mut request_line)?;
    let (status, body) = route(&request_line);
    write!(
        stream,
        "HTTP/1.1 {status}\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{body}",
        body.len()
    )?;
    stream.flush()
}

/// Readiness: add dependency checks (database, queue) to `/readyz`.
fn route(request_line: &str) -> (&'static str, &'static str) {
    let mut parts = request_line.split_whitespace();
    match (parts.next(), parts.next()) {
        (Some("GET"), Some("/healthz" | "/readyz")) => ("200 OK", "ok\n"),
        _ => ("404 Not Found", "not found\n"),
    }
}

fn log(level: &str, msg: &str) {
    let escaped = msg.replace('\\', "\\\\").replace('"', "\\\"");
    // Logging must never take the process down; a closed stdout is not worth crashing for.
    let _ = writeln!(io::stdout().lock(), r#"{{"level":"{level}","msg":"{escaped}"}}"#);
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::Read;

    #[test]
    fn routes_health_endpoints() {
        assert_eq!(route("GET /healthz HTTP/1.1\r\n").0, "200 OK");
        assert_eq!(route("GET /readyz HTTP/1.1\r\n").0, "200 OK");
        assert_eq!(route("GET /nope HTTP/1.1\r\n").0, "404 Not Found");
        assert_eq!(route("POST /healthz HTTP/1.1\r\n").0, "404 Not Found");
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
