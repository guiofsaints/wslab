package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
)

func TestParseDueAtPrecisionAndOffsets(t *testing.T) {
	for in, want := range map[string]string{
		"2026-12-06T12:00:00Z":             "2026-12-06T12:00:00Z",
		"2026-12-06T09:00:00.123456-03:00": "2026-12-06T12:00:00.123456Z",
		"2026-12-06T12:00:00.1+00:00":      "2026-12-06T12:00:00.1Z",
	} {
		got, err := ParseDueAt(in)
		if err != nil || got.Format(time.RFC3339Nano) != want {
			t.Errorf("%s: %s %v", in, got.Format(time.RFC3339Nano), err)
		}
	}
	for _, in := range []string{"2026-12-06T12:00:00.1234567Z", "2026-12-06T12:00:00", "2026-12-06", "2026-13-06T12:00:00Z",
		"2026-12-06t12:00:00z", "2026-12-06T12:00:00+0300", ""} {
		if _, err := ParseDueAt(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestRequestHashIsCanonical(t *testing.T) {
	a, _ := ParseDueAt("2026-12-06T09:00:00.5-03:00")
	b, _ := ParseDueAt("2026-12-06T12:00:00.500000Z")
	h := RequestHash("local-dev", "t", "s", "c", a, "Olá")
	if h != RequestHash("local-dev", "t", "s", "c", b, "Olá") {
		t.Fatal("equivalent offsets must hash equally")
	}
	for name, other := range map[string]string{
		"subject":     RequestHash("local-dev", "t", "s2", "c", a, "Olá"),
		"instruction": RequestHash("local-dev", "t", "s", "c", a, "Olá "),
		"boundary":    RequestHash("local-dev", "t", "sc", "", a, "Olá"),
		"environment": RequestHash("local-it-a", "t", "s", "c", a, "Olá"),
	} {
		if other == h {
			t.Errorf("%s change kept the hash", name)
		}
	}
	if !strings.HasPrefix(h, "sha256:") || len(h) != 71 || ContentHash("x") == ContentHash("x ") {
		t.Fatalf("hash shape: %s", h)
	}
}

func TestInstructionBoundsAndWindows(t *testing.T) {
	if !ValidInstruction(strings.Repeat("é", 4000)) || ValidInstruction(strings.Repeat("é", 4001)) || ValidInstruction("") ||
		ValidInstruction("bad \xff") || !ValidInstruction(" padded ") {
		t.Fatal("instruction bounds")
	}
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	if DecisionWindowOpen(now, now) || !DecisionWindowOpen(now.Add(-time.Microsecond), now) {
		t.Fatal("equality must be expired")
	}
	if !DueAtAcceptable(now.Add(24*time.Hour), now) || DueAtAcceptable(now.Add(24*time.Hour+time.Microsecond), now) || !DueAtAcceptable(now.Add(-time.Hour), now) {
		t.Fatal("24h window")
	}
}

func TestStateMachineIsMonotonic(t *testing.T) {
	for _, s := range []string{StateSucceeded, StateRejected, StateExpired, StateFailed} {
		if !Terminal(s) || CanTransition(s, StateFailed) || CanTransition(s, StateSucceeded) {
			t.Errorf("%s must be terminal", s)
		}
	}
	if CanTransition(StateAwaitingApproval, StateRunning) || CanTransition(StateRequested, StateScheduled) || !CanTransition(StateScheduled, StateSucceeded) {
		t.Fatal("transitions")
	}
}

func TestEffectAuthorityNeverWidens(t *testing.T) {
	both := []string{authz.ActionFollowupsRequest, authz.ActionContactsRead}
	assigned := Delegation{Actions: both, RecordScope: authz.ScopeAssigned}
	promoted := authz.Membership{Actions: both, RecordScope: authz.ScopeAll}
	if EffectAllowed(promoted, assigned, "viewer", "someone-else") {
		t.Fatal("promotion widened the ceiling")
	}
	if !EffectAllowed(promoted, assigned, "viewer", "viewer") {
		t.Fatal("assigned contact within ceiling")
	}
	if EffectAllowed(authz.Membership{Actions: []string{authz.ActionContactsRead}, RecordScope: authz.ScopeAll}, Delegation{Actions: both, RecordScope: authz.ScopeAll}, "s", "x") {
		t.Fatal("revoked action allowed")
	}
	if ApprovalStillValid(authz.Membership{Actions: both, RecordScope: authz.ScopeAll}, "a", "x") {
		t.Fatal("approver without followups:approve")
	}
}
