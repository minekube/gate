//go:build !linux

package program

import (
	"errors"
	"os"
)

// LimitMemory can only limit a process on Linux.
func LimitMemory(*os.Process, uint64) error { return errors.ErrUnsupported }

// EndsFirst does nothing, as only Linux ends processes by their score.
func EndsFirst(*os.Process) error { return nil }
