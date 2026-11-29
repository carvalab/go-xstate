package xstate6

import (
	"fmt"
	"math/rand"
)

// PropertyOptions configures Property.
type PropertyOptions struct {
	// Events are the event types to choose from.
	Events []string
	// Steps is the length of each random sequence. Zero means 8.
	Steps int
	// Runs is how many sequences to try. Zero means 200.
	Runs int
	// Seed makes a run reproducible. Zero means 1.
	Seed int64
	// Invariant is checked after every step. A returned error is a failure.
	Invariant func(*Snapshot) error
}

// PropertyResult is the outcome of Property.
type PropertyResult struct {
	Passed bool
	// Events is the failing sequence after shrinking.
	Events []Event
	// Failure is the invariant error on that sequence.
	Failure error
	// Runs is how many sequences were tried.
	Runs int
}

// Property runs random event sequences and shrinks the first failing one by
// deleting events while the failure holds, the way @xstate/test does with
// fast-check. A failure reports a minimal sequence instead of a long random one.
func (m *Machine) Property(opts PropertyOptions) PropertyResult {
	steps := opts.Steps
	if steps <= 0 {
		steps = 8
	}
	runs := opts.Runs
	if runs <= 0 {
		runs = 200
	}
	seed := opts.Seed
	if seed == 0 {
		seed = 1
	}
	check := opts.Invariant
	if check == nil {
		check = func(*Snapshot) error { return nil }
	}
	rng := rand.New(rand.NewSource(seed))

	for run := 0; run < runs; run++ {
		events := make([]Event, 0, steps)
		for i := 0; i < steps; i++ {
			events = append(events, Event{"type": opts.Events[rng.Intn(len(opts.Events))]})
		}
		if err := m.fails(events, check); err != nil {
			return PropertyResult{Passed: false, Events: m.shrink(events, check), Failure: err, Runs: run + 1}
		}
	}
	return PropertyResult{Passed: true, Runs: runs}
}

// fails replays the sequence and returns the first invariant error.
func (m *Machine) fails(events []Event, check func(*Snapshot) error) error {
	actor := CreateActor(m).Start()
	defer actor.Stop()
	if err := check(actor.GetSnapshot()); err != nil {
		return err
	}
	for _, e := range events {
		actor.Send(e)
		if err := check(actor.GetSnapshot()); err != nil {
			return err
		}
	}
	return nil
}

// shrink removes events while the failure still reproduces.
func (m *Machine) shrink(events []Event, check func(*Snapshot) error) []Event {
	current := events
	for changed := true; changed; {
		changed = false
		for i := 0; i < len(current); i++ {
			candidate := make([]Event, 0, len(current)-1)
			candidate = append(candidate, current[:i]...)
			candidate = append(candidate, current[i+1:]...)
			if m.fails(candidate, check) != nil {
				current = candidate
				changed = true
				break
			}
		}
	}
	return current
}

// DescribeEvents renders a sequence for a failure message.
func DescribeEvents(events []Event) string {
	out := ""
	for i, e := range events {
		if i > 0 {
			out += " "
		}
		out += e.EventType()
	}
	if out == "" {
		return "(no events)"
	}
	return out
}

// String describes a property result.
func (r PropertyResult) String() string {
	if r.Passed {
		return fmt.Sprintf("passed %d runs", r.Runs)
	}
	return fmt.Sprintf("failed after %d runs: %v on %s", r.Runs, r.Failure, DescribeEvents(r.Events))
}
