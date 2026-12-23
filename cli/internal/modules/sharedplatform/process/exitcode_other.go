//go:build !unix

package process

import "os"

func exitCode(ps *os.ProcessState) int { return ps.ExitCode() }
