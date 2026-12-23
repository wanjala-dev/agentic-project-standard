// Package sharedkernel holds value types and event contracts shared by several modules.
// It is the innermost ring: it imports no module (enforced by internal/architecture).
package sharedkernel

import "fmt"

// Invocation is one run of a bash script: the kit's (scaffold.sh, doctor.sh) or a project's
// (scripts/check.sh, scripts/new-module.sh). Args are passed through verbatim.
type Invocation struct {
	Script string   // absolute path; run as `bash <Script> <Args...>`
	Args   []string // arguments, verbatim
	Dir    string   // working directory ("" = the current one)
	Env    []string // KEY=VALUE entries added to the inherited environment
}

// ExitUsage is the exit code for a usage error: bad flags, an unknown command, or no kit or project to
// act on. doctor.sh and check.sh use 2 the same way.
const ExitUsage = 2

// ExitError carries a process exit code up to main. Err is nil when the script already reported the
// problem on its own output, so main must not print anything more.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("exit status %d", e.Code)
}

func (e *ExitError) Unwrap() error { return e.Err }

// Usage wraps err as a usage error (exit code 2).
func Usage(err error) error { return &ExitError{Code: ExitUsage, Err: err} }

// FromScript turns a script's exit code into nil (0) or a silent ExitError.
func FromScript(code int) error {
	if code == 0 {
		return nil
	}
	return &ExitError{Code: code}
}

// Persistent flag names, defined on the root command and read by every module's commands.
const (
	FlagKit = "kit" // kit directory or repository checkout
	FlagDir = "dir" // run as if started in this directory (-C)
)
