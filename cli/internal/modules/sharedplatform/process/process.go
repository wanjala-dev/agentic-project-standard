// Package process runs bash scripts with the caller's terminal and reports their exit code unchanged,
// so people, agents and CI see exactly what the script said. Both modules use it through their own
// ScriptRunner port; main wires it in.
package process

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/wanjala-dev/agentic-project-standard/cli/internal/sharedkernel"
)

// Runner runs scripts as `bash <script> <args...>`. Invoking bash explicitly, instead of relying on the
// shebang and the executable bit, keeps working when a checkout or an archive lost file modes.
type Runner struct {
	Bash   string // interpreter; "" means "bash" from PATH
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Run runs the script with the runner's stdio and returns its exit code. A script killed by a signal
// reports 128+signal (the shell convention). The error is non-nil only if the script could not run.
func (r *Runner) Run(ctx context.Context, inv sharedkernel.Invocation) (int, error) {
	return r.run(ctx, inv, r.Stdin, r.Stdout, r.Stderr)
}

// Output runs the script without input, captures its stdout, and sends its stderr to the runner's.
func (r *Runner) Output(ctx context.Context, inv sharedkernel.Invocation) (string, int, error) {
	var out bytes.Buffer
	code, err := r.run(ctx, inv, nil, &out, r.Stderr)
	return out.String(), code, err
}

func (r *Runner) run(ctx context.Context, inv sharedkernel.Invocation, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	name := r.Bash
	if name == "" {
		name = "bash"
	}
	bash, err := exec.LookPath(name)
	if err != nil {
		return 0, fmt.Errorf("bash is required to run %s: %w", inv.Script, err)
	}
	if _, err := os.Stat(inv.Script); err != nil {
		return 0, fmt.Errorf("script not found: %w", err)
	}
	cmd := exec.CommandContext(ctx, bash, append([]string{inv.Script}, inv.Args...)...) // #nosec G204 -- running the kit's and the project's own scripts is this tool's purpose
	cmd.Dir = inv.Dir
	cmd.Env = append(os.Environ(), inv.Env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr

	// The terminal sends Ctrl-C to the whole process group, so the script receives it directly; the CLI
	// only stays alive to report the script's exit code. A SIGTERM sent to the CLI alone (a CI runner
	// cancelling a job) is forwarded to the script.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)

	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("starting %s: %w", inv.Script, err)
	}
	done := make(chan struct{})
	forwarded := make(chan struct{})
	go func() { // owned by this call: stops when the script has exited
		defer close(forwarded)
		for {
			select {
			case sig := <-sigs:
				if sig == syscall.SIGTERM {
					_ = cmd.Process.Signal(sig) // best effort: the process may already have exited
				}
			case <-done:
				return
			}
		}
	}()
	err = cmd.Wait()
	close(done)
	<-forwarded

	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitCode(exitErr.ProcessState), nil
	}
	return 0, fmt.Errorf("waiting for %s: %w", inv.Script, err)
}
