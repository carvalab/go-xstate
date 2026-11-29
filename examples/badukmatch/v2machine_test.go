package badukmatch_test

import (
	"context"
	"testing"
	"time"

	"github.com/nguyenvanduocit/go-xstate/examples/badukmatch"
	"github.com/nguyenvanduocit/go-xstate/examples/internal/systemone"
	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

func judgments() []systemone.Judgment {
	return []systemone.Judgment{
		{Question: badukmatch.QOpponentStrong, Answer: "no"},
		{Question: badukmatch.QBigPoint, Answer: "yes"},
		{Question: badukmatch.QPlan, Answer: badukmatch.PlanExpand},
	}
}

// The v2 baduk turn runs as a v6 machine: invoke the judge, a choice state composes
// the point, the turn is final. Same shape as the chess turn.
func TestTurnMachine_RunsOneTurn(t *testing.T) {
	machine := badukmatch.TurnMachine(badukmatch.TurnOptions{
		Judgments: func(context.Context, badukmatch.Position) ([]systemone.Judgment, error) {
			return judgments(), nil
		},
	})
	machine = machine.WithContext(badukmatch.TurnState{
		Position: badukmatch.Position{Size: 9, Cells: ".................................................................................", Black: true},
	})
	actor := xs6.CreateActor(machine).Start()
	defer actor.Stop()
	actor.Send(xs6.Event{"type": "PLAY"})
	if err := actor.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	snapshot := actor.GetSnapshot()
	if snapshot.Value != "played" {
		t.Fatalf("value = %v, want played", snapshot.Value)
	}
	state := snapshot.Context.(badukmatch.TurnState)
	if state.Move != "E5" {
		t.Fatalf("move = %q, want E5: an open board plays the centre", state.Move)
	}
}

// The after timeout fires on the simulated clock, so the test does not sleep.
func TestTurnMachine_TimesOut(t *testing.T) {
	clock := xs6.NewSimulatedClock()
	block := make(chan struct{})
	defer close(block)
	machine := badukmatch.TurnMachine(badukmatch.TurnOptions{
		Timeout: time.Second,
		Clock:   clock,
		Judgments: func(ctx context.Context, _ badukmatch.Position) ([]systemone.Judgment, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	})
	machine = machine.WithContext(badukmatch.TurnState{
		Position: badukmatch.Position{Size: 9, Cells: ".................................................................................", Black: true},
	})
	actor := xs6.CreateActor(machine).Start()
	defer actor.Stop()
	actor.Send(xs6.Event{"type": "PLAY"})
	clock.Advance(2 * time.Second)
	if err := actor.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := actor.GetSnapshot().Value; got != "timedOut" {
		t.Fatalf("value = %v, want timedOut", got)
	}
}
