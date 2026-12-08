//go:build unix

package files

import "syscall"

// openFlags: abrir FIFO sem escritor não trava (O_NONBLOCK) e abrir um
// terminal não o torna terminal de controle (O_NOCTTY).
const openFlags = syscall.O_RDONLY | syscall.O_NONBLOCK | syscall.O_NOCTTY | syscall.O_CLOEXEC
