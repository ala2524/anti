package proxy

import (
	"testing"
	"time"
)

func TestCircuitBreakerTransitionsAndCooldownGuard(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	cb := newCircuitBreakerRegistry()
	cb.nowFn = func() time.Time { return now }

	if !cb.Allow("c1", "ws1") {
		t.Fatal("expected initial circuit to be closed/allowed")
	}

	// Two failures stay closed.
	cb.RecordFailure("c1", "ws1")
	cb.RecordFailure("c1", "ws1")
	if !cb.Allow("c1", "ws1") {
		t.Fatal("expected circuit to stay closed below threshold")
	}

	// Third failure opens circuit.
	cb.RecordFailure("c1", "ws1")
	if cb.Allow("c1", "ws1") {
		t.Fatal("expected circuit to be open after 3 consecutive failures")
	}

	// After open duration, HalfOpen admits exactly 1 probe, blocking concurrent probes.
	now = now.Add(cbOpenDuration + time.Second)
	if !cb.Allow("c1", "ws1") {
		t.Fatal("expected half-open to admit single probe")
	}
	if cb.Allow("c1", "ws1") {
		t.Fatal("expected half-open to block second concurrent probe")
	}

	// Success closes circuit again.
	cb.RecordSuccess("c1", "ws1")
	if !cb.Allow("c1", "ws1") {
		t.Fatal("expected circuit to close after half-open probe success")
	}

	// Stale request started before cooldown cannot clear a newer cooldown.
	reqStart := now
	cb.RecordCooldownSet("c1", "ws1", now.Add(5*time.Second).Unix())
	if cb.CanClearCooldown("c1", "ws1", reqStart) {
		t.Fatal("expected older request not to be allowed to clear newer cooldown")
	}
}
