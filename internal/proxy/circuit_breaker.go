package proxy

import (
	"sync"
	"time"
)

type cbState int

const (
	cbClosed cbState = iota
	cbOpen
	cbHalfOpen

	cbFailureThreshold = 3
	cbOpenDuration     = 30 * time.Second
)

type cbEntry struct {
	state           cbState
	failures        int
	openUntil       time.Time
	halfOpenInFly   bool
	lastCooldownSet int64
}

// circuitBreakerRegistry tracks per-(connectionID, workspaceID) 3-state circuit breakers
// for consecutive 5xx/timeout failures and tracks cooldown timestamps to prevent stale clears.
type circuitBreakerRegistry struct {
	mu      sync.Mutex
	entries map[string]*cbEntry
	nowFn   func() time.Time
}

func newCircuitBreakerRegistry() *circuitBreakerRegistry {
	return &circuitBreakerRegistry{
		entries: map[string]*cbEntry{},
		nowFn:   time.Now,
	}
}

func cbKey(connID, wsID string) string {
	return connID + "|" + wsID
}

func (r *circuitBreakerRegistry) now() time.Time {
	if r != nil && r.nowFn != nil {
		return r.nowFn()
	}
	return time.Now()
}

// Allow reports whether a request may proceed for (connID, wsID), transitioning Open -> HalfOpen
// once cbOpenDuration elapses and admitting only one probe while HalfOpen.
func (r *circuitBreakerRegistry) Allow(connID, wsID string) bool {
	if r == nil {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.entries[cbKey(connID, wsID)]
	if e == nil {
		return true
	}
	now := r.now()
	switch e.state {
	case cbOpen:
		if now.Before(e.openUntil) {
			return false
		}
		e.state = cbHalfOpen
		e.halfOpenInFly = true
		return true
	case cbHalfOpen:
		if e.halfOpenInFly {
			return false
		}
		e.halfOpenInFly = true
		return true
	default:
		return true
	}
}

func (r *circuitBreakerRegistry) RecordSuccess(connID, wsID string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.entries[cbKey(connID, wsID)]; e != nil {
		e.state = cbClosed
		e.failures = 0
		e.halfOpenInFly = false
	}
}

func (r *circuitBreakerRegistry) RecordFailure(connID, wsID string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	k := cbKey(connID, wsID)
	e := r.entries[k]
	if e == nil {
		e = &cbEntry{}
		r.entries[k] = e
	}
	now := r.now()
	if e.state == cbHalfOpen {
		e.state = cbOpen
		e.openUntil = now.Add(cbOpenDuration)
		e.halfOpenInFly = false
		return
	}
	e.failures++
	if e.failures >= cbFailureThreshold {
		e.state = cbOpen
		e.openUntil = now.Add(cbOpenDuration)
		e.halfOpenInFly = false
	}
}

func (r *circuitBreakerRegistry) RecordCooldownSet(connID, wsID string, ts int64) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	k := cbKey(connID, wsID)
	e := r.entries[k]
	if e == nil {
		e = &cbEntry{}
		r.entries[k] = e
	}
	if ts > e.lastCooldownSet {
		e.lastCooldownSet = ts
	}
}

// CanClearCooldown verifies that no newer cooldown was tripped after reqStartedAt.
func (r *circuitBreakerRegistry) CanClearCooldown(connID, wsID string, reqStartedAt time.Time) bool {
	if r == nil {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.entries[cbKey(connID, wsID)]
	if e == nil || e.lastCooldownSet == 0 {
		return true
	}
	return reqStartedAt.Unix() > e.lastCooldownSet
}
