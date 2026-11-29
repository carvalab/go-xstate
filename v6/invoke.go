package xstate

import (
	"context"
	"fmt"
	"time"
)

// Invoked logic is a unit of work bound to one state: it starts when the state is
// entered, and its context is cancelled when the state is left. A delayed
// transition is the same mechanism with a timer instead of work, so `after` and
// `invoke` share one path.

// AfterConfig is a transition that fires once its delay has passed on the clock.
type AfterConfig struct {
	Delay   time.Duration
	Target  string
	Targets []string
	Actions []Action
}

// InvokeConfig starts logic on entry and turns its result into an event.
type InvokeConfig struct {
	ID  string
	Src string
	// Input is passed to the logic. InputFunc wins when both are set, which is how
	// an invoked actor receives a value that depends on the current context.
	Input     any
	InputFunc func(s *Snapshot) any
	OnDone    Transitions
	OnError   Transitions
}

// Logic is work an invoked state runs. It returns a value that lands on the done
// event as "output", or an error that lands on the error event.
type Logic interface {
	Start(ctx context.Context, input any) (any, error)
}

// LogicFunc adapts a function to Logic.
type LogicFunc func(ctx context.Context, input any) (any, error)

// Start calls the function.
func (f LogicFunc) Start(ctx context.Context, input any) (any, error) { return f(ctx, input) }

// afterEvent is the event a delayed transition listens for.
func afterEvent(nodeID string, delay time.Duration) string {
	return fmt.Sprintf("xstate.after.%d.%s", delay.Milliseconds(), nodeID)
}

// doneEvent and errorEvent name an invoked actor's result, as v6 does.
func doneEvent(id string) string  { return "xstate.done.actor." + id }
func errorEvent(id string) string { return "xstate.error.actor." + id }

// startEntries appends the effects a newly entered state starts: its timers and its
// invoked logic. Owner is the state's id, so leaving the state cancels them.
func (m *Machine) startEntries(s *Snapshot, n *StateNode, event Event) {
	for _, after := range n.after {
		name := afterEvent(n.id, after.Delay)
		// The timer is registered here, on the machine's goroutine, so a simulated
		// clock can be advanced the moment the state is entered without racing the
		// effect goroutine that waits on it.
		fires := m.clock.After(after.Delay)
		s.effects = append(s.effects, Effect{
			Type:  "@xstate.after",
			Kind:  "builtin",
			Event: Event{"type": name, "delay": after.Delay.Milliseconds()},
			Owner: n.id,
			Run: func(ctx context.Context) (Event, error) {
				select {
				case <-fires:
					return Event{"type": name}, nil
				case <-ctx.Done():
					return nil, context.Cause(ctx)
				}
			},
		})
	}
	for _, invoke := range n.invokes {
		invoke := invoke
		input := invoke.Input
		if invoke.InputFunc != nil {
			input = invoke.InputFunc(s)
		}
		if child, ok := m.sources.Machines[invoke.Src]; ok {
			s.effects = append(s.effects, m.startChildEffect(n, invoke, ChildSpec{Machine: child, Input: input}))
			continue
		}
		logic, ok := m.sources.Actors[invoke.Src]
		if !ok {
			// Resolved at build time; reaching here means the machine was built
			// without sources, which CreateMachine refuses for an invoked source.
			continue
		}
		s.effects = append(s.effects, Effect{
			Type:   "@xstate.start",
			Kind:   "builtin",
			Params: map[string]any{"id": invoke.ID, "src": invoke.Src},
			Owner:  n.id,
			Run: func(ctx context.Context) (Event, error) {
				output, err := logic.Start(ctx, input)
				if err != nil {
					return Event{"type": errorEvent(invoke.ID), "error": err.Error()}, nil
				}
				return Event{"type": doneEvent(invoke.ID), "output": output}, nil
			},
		})
	}
}
