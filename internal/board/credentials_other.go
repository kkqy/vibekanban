//go:build !windows

package board

import "os"

func setKeyPermissions(f *os.File) error {
	return f.Chmod(0600)
}
