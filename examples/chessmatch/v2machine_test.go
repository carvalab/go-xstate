package chessmatch_test

import (
	"context"
	"testing"
	"time"

	"github.com/nguyenvanduocit/go-xstate/examples/chessmatch"
	"github.com/nguyenvanduocit/go-xstate/examples/internal/systemone"
	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

func judgments() []systemone.Judgment {
	return []systemone.Judgment{
		{Question: chessmatch.QKingPressure, Answer: "yes"},
		{Question: chessmatch.QForcing, Answer: "no"},
		{Question: chessmatch.QPlan, Answer: chessmatch.PlanDevelop},
	}
}

// The v2 turn runs as a v6 machine: invoke the judge, then a choice state composes
// the move, then the turn is final.
func TestTurnMachine_RunsOneTurn(t *testing.T) {
	machine := chessmatch.TurnMachine(chessmatch.TurnOptions{
		Judgments: func(context.Context, chessmatch.Turn) ([]systemone.Judgment, error) {
			return judgments(), nil
		},
	})
	machine = machine.WithContext(chessmatch.TurnState{
		Turn: chessmatch.Turn{FEN: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"},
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
	state := snapshot.Context.(chessmatch.TurnState)
	if state.Move == "" || state.Rule == "" {
		t.Fatalf("turn = %+v, want a move and the rule that chose it", state)
	}
	if len(state.Move) != 4 {
		t.Fatalf("move = %q, want four squares", state.Move)
	}
}

// The after timeout wins when the judge never answers, driven by the simulated
// clock, so the test does not sleep.
func TestTurnMachine_TimesOut(t *testing.T) {
	clock := xs6.NewSimulatedClock()
	block := make(chan struct{})
	defer close(block)
	machine := chessmatch.TurnMachine(chessmatch.TurnOptions{
		Timeout: time.Second,
		Clock:   clock,
		Judgments: func(ctx context.Context, _ chessmatch.Turn) ([]systemone.Judgment, error) {
			select {
			case <-block:
			case <-ctx.Done():
			}
			return judgments(), nil
		},
	})
	machine = machine.WithContext(chessmatch.TurnState{
		Turn: chessmatch.Turn{FEN: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"},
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
