//go:build unix

package infrastructure

import "syscall"

// executable reports whether this user may execute path, as [ -x ] does (root: any execute bit).
func executable(path string) bool { return syscall.Access(path, 0x1) == nil }
