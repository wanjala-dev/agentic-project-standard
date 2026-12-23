//go:build !unix

package infrastructure

import "os"

// executable approximates [ -x ] where there is no access(2): any execute bit.
func executable(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().Perm()&0o111 != 0
}
