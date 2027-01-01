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

func AskToStop(process *os.Process) error { return process.Signal(syscall.SIGTERM) }
