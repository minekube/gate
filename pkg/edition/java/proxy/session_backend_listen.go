package proxy

import "sync"

// backendListenDone owns the lifetime of a backend session handler's listen-phase
// cancellation watcher.
//
// Activated and Deactivated run on different goroutines during a server switch:
// SetActiveSessionHandler releases the connection's handler lock before calling
// Activated, while the player's read loop can already replace the handler and call
// Deactivated. Both methods therefore synchronise through this guard instead of
// reading or writing a shared channel field.
//
// The guard also remembers that the handler was deactivated: when Deactivated wins
// the race, the late Activated must not arm a fresh watcher, because that watcher
// would later fire on an expired request context and disconnect a session that has
// already moved on. A backend session handler instance serves one activation.
type backendListenDone struct {
	mu      sync.Mutex
	ch      chan struct{}
	stopped bool
}

// start arms a new watcher channel and returns it. It returns nil when the handler
// was already deactivated.
func (d *backendListenDone) start() chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stopped {
		return nil
	}
	d.ch = make(chan struct{})
	return d.ch
}

// stop ends the current watcher, if any. Calling stop more than once is safe.
func (d *backendListenDone) stop() {
	d.mu.Lock()
	d.stopped = true
	ch := d.ch
	d.ch = nil
	d.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}
