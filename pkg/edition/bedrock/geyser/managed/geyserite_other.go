//go:build !unix

package managed

import (
	"os"
	"os/exec"
)

func ownProcessGroup(*exec.Cmd) {}

// askToStop ends the process at once, as there is no signal to ask with.
func askToStop(process *os.Process) error { return process.Kill() }
