//go:build unix

package managed

import (
	"os"
	"os/exec"
	"syscall"
)

// ownProcessGroup keeps Ctrl+C in the terminal from reaching the child, which
// Gate stops itself once it is ready to.
func ownProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func askToStop(process *os.Process) error { return process.Signal(syscall.SIGTERM) }
