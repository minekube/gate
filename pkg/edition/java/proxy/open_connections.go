package proxy

import (
	"io"
	"sync"
	"time"
)

// shutdownConnectionsTimeout is how long Shutdown waits for client connections to
// end. Once closed they end at once, so only a transport whose Close hangs or a
// slow DisconnectEvent handler gets here. It is below the 10 seconds that container
// runtimes commonly give a process to stop. It does not cover disconnecting the
// players before: that waits for a transport whose Close blocks.
const shutdownConnectionsTimeout = 5 * time.Second

// openConnections knows the client connections that the proxy handles, so that
// Shutdown can end them and wait until the handlers of their last events ran.
// The zero value is ready to use.
type openConnections struct {
	mu       sync.Mutex
	conns    map[*openConnection]struct{}
	stopped  bool          // takes no new connections
	closing  bool          // closes what is left
	finished chan struct{} // closed when no connection is left, set by closeAndWait
}

type openConnection struct {
	all    *openConnections
	closer io.Closer
}

// add registers a connection that closer ends. The caller must call done when it no
// longer handles the connection. It returns nil if the proxy takes no new ones.
func (o *openConnections) add(closer io.Closer) *openConnection {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.stopped {
		return nil
	}
	if o.conns == nil {
		o.conns = make(map[*openConnection]struct{})
	}
	c := &openConnection{all: o, closer: closer}
	o.conns[c] = struct{}{}
	return c
}

// setCloser replaces what ends the connection, once a layer above it knows better.
func (c *openConnection) setCloser(closer io.Closer) {
	c.all.mu.Lock()
	c.closer = closer
	closing := c.all.closing
	c.all.mu.Unlock()
	if closing { // came too late for closeAndWait
		_ = closer.Close()
	}
}

func (c *openConnection) done() {
	o := c.all
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.conns, c)
	if o.finished != nil && len(o.conns) == 0 {
		close(o.finished)
		o.finished = nil
	}
}

// start takes new connections (again).
func (o *openConnections) start() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.stopped, o.closing = false, false
}

// stop takes no new connections from now on, and leaves the open ones alone.
func (o *openConnections) stop() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.stopped = true
}

// closeAndWait closes all connections and waits until none is handled anymore. It
// gives up after timeout and returns how many are left. Call stop before.
func (o *openConnections) closeAndWait(timeout time.Duration) (left int) {
	o.mu.Lock()
	o.closing = true
	if len(o.conns) == 0 {
		o.mu.Unlock()
		return 0
	}
	finished := make(chan struct{})
	o.finished = finished
	for c := range o.conns {
		go func(closer io.Closer) { _ = closer.Close() }(c.closer) // may block
	}
	o.mu.Unlock()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-finished:
		return 0
	case <-timer.C:
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.finished = nil
	return len(o.conns)
}
