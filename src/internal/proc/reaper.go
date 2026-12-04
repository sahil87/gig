//go:build unix

package proc

import (
	"sync"
	"time"
)

// Reaper counts the child processes a group of lookups has running, so the
// owner of the lookups can stop them and know when every one has been
// reaped. The zero value is ready to use.
type Reaper struct {
	mu      sync.Mutex
	running int
	stopped bool
	idle    chan struct{} // closed when running drops to zero after Stop
}

// Begin registers a child about to start. It returns false after Stop: the
// caller must not start it.
func (r *Reaper) Begin() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return false
	}
	r.running++
	return true
}

// End records that a child Begin registered has been waited for.
func (r *Reaper) End() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running--
	if r.stopped && r.running == 0 && r.idle != nil {
		close(r.idle)
		r.idle = nil
	}
}

// Stop refuses new children and waits up to limit for the running ones to be
// reaped. It reports whether none is left.
func (r *Reaper) Stop(limit time.Duration) bool {
	r.mu.Lock()
	r.stopped = true
	if r.running == 0 {
		r.mu.Unlock()
		return true
	}
	if r.idle == nil {
		r.idle = make(chan struct{})
	}
	idle := r.idle
	r.mu.Unlock()
	select {
	case <-idle:
		return true
	case <-time.After(limit):
		return false
	}
}
