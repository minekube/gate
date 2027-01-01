package program

import (
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// LimitMemory makes the process fail to allocate beyond so many bytes of data.
func LimitMemory(process *os.Process, bytes uint64) error {
	limit := unix.Rlimit{Cur: bytes, Max: bytes}
	return unix.Prlimit(process.Pid, unix.RLIMIT_DATA, &limit, nil)
}

// EndsFirst lets Linux end the process before Gate if the machine has no memory
// left: it can be started again, and Gate has all players.
func EndsFirst(process *os.Process) error {
	return os.WriteFile("/proc/"+strconv.Itoa(process.Pid)+"/oom_score_adj", []byte("1000"), 0)
}
