//go:build !windows && (!unix || solaris)

package keystore

import "os"

// shortcut: sem flock na biblioteca padrão aqui (Solaris, Plan 9, wasm), a
// trava entre processos não existe; trocar se alguém usar estes sistemas.
func tryLock(*os.File) (bool, error) { return true, nil }

func unlockFile(*os.File) {}
