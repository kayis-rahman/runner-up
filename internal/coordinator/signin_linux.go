package coordinator

import "syscall"

// hideProcess makes this process undumpable, so only root reads its
// environment, memory and open files. A program it starts is dumpable again.
func hideProcess() error {
	if _, _, errno := syscall.Syscall(syscall.SYS_PRCTL, syscall.PR_SET_DUMPABLE, 0, 0); errno != 0 {
		return errno
	}
	return nil
}
