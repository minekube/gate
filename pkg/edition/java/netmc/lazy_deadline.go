package netmc

import "time"

// lazyDeadline decides when a rolling I/O deadline has to be armed again.
//
// Arming a socket deadline modifies a runtime timer, which costs more than
// decoding a small packet. A deadline that is a little later than asked for and
// is only moved when it could otherwise expire too early gives the same
// protection: the peer always gets at least the configured timeout and at most
// 1/32 more (30s become at most 30.94s).
type lazyDeadline struct{ armed time.Time }

// next returns the deadline to install for an operation that starts now, and
// whether it has to be installed at all.
func (d *lazyDeadline) next(timeout time.Duration) (at time.Time, arm bool) {
	now := time.Now()
	if timeout > 0 && d.armed.Sub(now) >= timeout {
		return d.armed, false
	}
	d.armed = now.Add(timeout)
	if timeout > 0 {
		d.armed = d.armed.Add(timeout / 32)
	}
	return d.armed, true
}
