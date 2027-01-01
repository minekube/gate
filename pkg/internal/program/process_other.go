//go:build !unix

package program

import (
	"os"
	"os/exec"
)

// OwnProcessGroup does nothing, as there are no process groups.
func OwnProcessGroup(*exec.Cmd) {}

// AskToStop ends the process at once, as there is no signal to ask with.
func AskToStop(process *os.Process) error { return process.Kill() }

// InheritFileLimit does nothing, as there is no such limit.
func InheritFileLimit() {}
