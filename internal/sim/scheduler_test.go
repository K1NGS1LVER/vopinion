package sim

import (
	"testing"
)

func TestSchedulerIsDeterministic(t *testing.T) {
	specs := []AgentSpec{
		{ID: "a3", Extraversion: 0.9},
		{ID: "a1", Extraversion: 0.2},
		{ID: "a2", Extraversion: 0.5},
	}

	run := func() []string {
		s := NewScheduler(specs, 7, 3)
		var order []string
		for tick := int64(1); tick <= 20; tick++ {
			for _, spec := range s.Due(tick) {
				order = append(order, spec.ID)
				s.Reschedule(spec, tick, false)
			}
		}
		return order
	}

	first := run()
	second := run()
	if len(first) != len(second) {
		t.Fatalf("lengths differ: %d vs %d", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("divergence at %d: %s vs %s", i, first[i], second[i])
		}
	}
	if len(first) == 0 {
		t.Fatal("scheduler never fired")
	}
}

func TestSchedulerActsSoonerAfterActing(t *testing.T) {
	spec := AgentSpec{ID: "a1", Extraversion: 0.5}

	acted := NewScheduler([]AgentSpec{spec}, 1, 10)
	acted.Due(1)
	acted.Reschedule(spec, 1, true)
	actedDue := acted.h[0].due

	idle := NewScheduler([]AgentSpec{spec}, 1, 10)
	idle.Due(1)
	idle.Reschedule(spec, 1, false)
	idleDue := idle.h[0].due

	if actedDue >= idleDue {
		t.Fatalf("acting should shorten the interval: acted due=%d idle due=%d", actedDue, idleDue)
	}
}

func TestSchedulerDueIsSortedAndPopped(t *testing.T) {
	s := NewScheduler([]AgentSpec{
		{ID: "b"}, {ID: "a"}, {ID: "c"},
	}, 3, 1)

	due := s.Due(3)
	if len(due) != 3 {
		t.Fatalf("due = %d, want 3", len(due))
	}
	for i := 1; i < len(due); i++ {
		if due[i-1].ID >= due[i].ID {
			t.Fatalf("due not sorted: %v", due)
		}
	}
	if got := s.Due(1); len(got) != 0 {
		t.Fatalf("second Due returned %d entries, heap should be empty", len(got))
	}
}

func TestRailsCooldown(t *testing.T) {
	r := NewRails(3)

	if ok, _ := r.Allow("p1", 10); !ok {
		t.Fatal("first touch should be allowed")
	}
	r.Record("p1", 10)

	if ok, reason := r.Allow("p1", 11); ok {
		t.Fatal("second touch inside cooldown should be blocked")
	} else if reason != "target cooldown" {
		t.Fatalf("reason = %q", reason)
	}
	if ok, _ := r.Allow("p2", 11); !ok {
		t.Fatal("different target should be allowed")
	}
	if ok, _ := r.Allow("p1", 13); !ok {
		t.Fatal("touch after cooldown should be allowed")
	}
	if ok, _ := r.Allow("", 11); !ok {
		t.Fatal("empty target should always be allowed")
	}
}

func TestRailsDisabled(t *testing.T) {
	r := NewRails(0)
	r.Record("p1", 1)
	if ok, _ := r.Allow("p1", 1); !ok {
		t.Fatal("cooldown 0 disables the rail")
	}
}
