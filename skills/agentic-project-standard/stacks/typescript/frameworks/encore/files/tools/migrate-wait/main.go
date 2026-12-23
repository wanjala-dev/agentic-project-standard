// migrate-wait: the migrations image's entrypoint. It waits until the database in -database (or
// $DATABASE_URL) accepts TCP connections, then replaces itself with golang-migrate, passing every argument.
//
// golang-migrate connects within milliseconds of starting and doesn't retry. A database that is still
// starting, or a NetworkPolicy that hasn't caught up with a brand-new pod yet, would fail the Job on
// its first packet. This waits up to MIGRATE_WAIT_SECONDS (default 60), with backoff, and fails loudly.
package main

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func databaseURL(args []string) string {
	for i, a := range args {
		if v, ok := strings.CutPrefix(a, "-database="); ok {
			return v
		}
		if a == "-database" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return os.Getenv("DATABASE_URL")
}

func address(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return "", fmt.Errorf("no database host in the -database URL")
	}
	port := u.Port()
	if port == "" {
		port = "5432"
	}
	return net.JoinHostPort(u.Hostname(), port), nil
}

func main() {
	args := os.Args[1:]
	addr, err := address(databaseURL(args))
	if err != nil {
		fmt.Fprintln(os.Stderr, "migrate-wait:", err)
		os.Exit(2)
	}
	limit := 60 * time.Second
	if s, err := strconv.Atoi(os.Getenv("MIGRATE_WAIT_SECONDS")); err == nil && s >= 0 {
		limit = time.Duration(s) * time.Second
	}
	deadline, delay := time.Now().Add(limit), 250*time.Millisecond
	for {
		conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
		if err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			fmt.Fprintf(os.Stderr, "migrate-wait: %s not reachable after %s: %v\n", addr, limit, err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "migrate-wait: waiting for %s (%v)\n", addr, err)
		time.Sleep(delay)
		delay = min(delay*2, 5*time.Second)
	}
	// The URL holds the password: never print it. Replace this process with migrate.
	if err := syscall.Exec("/migrate", append([]string{"/migrate"}, args...), os.Environ()); err != nil {
		fmt.Fprintln(os.Stderr, "migrate-wait: exec /migrate:", err)
		os.Exit(1)
	}
}
