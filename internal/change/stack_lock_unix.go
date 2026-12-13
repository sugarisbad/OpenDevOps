//go:build !windows

package change

import (
	"os"
	"syscall"
)

func lockStack(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}
