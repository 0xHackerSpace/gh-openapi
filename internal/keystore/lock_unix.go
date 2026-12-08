//go:build unix && !solaris

package keystore

import (
	"errors"
	"os"
	"syscall"
)

// tryLock tenta a trava exclusiva sem esperar; false, nil = ocupada.
func tryLock(f *os.File) (bool, error) {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}

func unlockFile(f *os.File) { syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }
