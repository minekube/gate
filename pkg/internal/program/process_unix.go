//go:build unix

package program

import (
	"os"
	"os/exec"
	"syscall"
)

// OwnProcessGroup keeps Ctrl+C in the terminal from reaching the child, which
// Gate stops itself once it is ready to.
func OwnProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// AskToStop lets the process end in its own way.
func AskToStop(process *os.Process) error { return process.Signal(syscall.SIGTERM) }

// InheritFileLimit lets children open as many files as Gate. Go raises the limit
// for itself, but starts children with the original one, which often is 1024 and
// on macOS 256. That is not enough for a program with two connections per player.
func InheritFileLimit() {
	var limit syscall.Rlimit
	if syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit) == nil {
		// Setting it, also to the same, tells Go to leave it alone for children.
		_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit)
	}
}
