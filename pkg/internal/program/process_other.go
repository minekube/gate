//go:build !unix

package program

import (
	"os"
	"os/exec"
)

func OwnProcessGroup(*exec.Cmd) {}

// AskToStop ends the process at once, as there is no signal to ask with.
func AskToStop(process *os.Process) error { return process.Kill() }
