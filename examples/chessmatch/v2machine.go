package chessmatch

import (
	"context"
	"time"

	chess "github.com/corentings/chess/v2"
	"github.com/nguyenvanduocit/go-xstate/examples/internal/systemone"
	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

// TurnMachine runs one System One turn as an XState 6 machine: the model judges
// (invoke), Go composes the move (a choice state), and the turn ends in `played`.
// It exists to show the v6 port doing the work, not to replace Compose, which is
// the rule the machine calls.
//
// The states map onto v6 features one to one:
//
//	idle       --PLAY-->  judging
//	judging    invoked logic, with an `after` timeout and onDone/onError
//	composing  a choice state, which leaves at once through its choice function
//	played     final, with the move and the rule as output

// TurnOptions is what the turn needs from the host.
type TurnOptions struct {
	// Judgments asks the model the four questions. Nil makes the turn fail.
	Judgments func(ctx context.Context, turn Turn) ([]systemone.Judgment, error)
	// Timeout bounds the judgment. Zero means 20 seconds.
	Timeout time.Duration
	// Clock drives the timeout. Nil means the wall clock.
	Clock xs6.Clock
}

// TurnState is the machine context after a turn.
type TurnState struct {
	Turn      Turn                 `json:"turn"`
	Judgments []systemone.Judgment `json:"judgments"`
	// Facts is what code computed for this position. The model was never asked.
	Facts Facts  `json:"facts"`
	Move  string `json:"move"`
	Rule  string `json:"rule"`
	Error string `json:"error,omitempty"`
}

// TurnMachine builds the turn machine.
func TurnMachine(opts TurnOptions) *xs6.Machine {
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 20 * time.Second
	}
	judge := xs6.LogicFunc(func(ctx context.Context, input any) (any, error) {
		if opts.Judgments == nil {
			return nil, errNoJudge
		}
		// The turn travels as the invoke input, which the state supplies from its
		// own context.
		turn, _ := input.(Turn)
		return opts.Judgments(ctx, turn)
	})
	machine := xs6.CreateMachine(xs6.Config{
		ID:      "v2turn",
		Initial: "idle",
		Clock:   opts.Clock,
		Context: TurnState{},
		Sources: xs6.Sources{Actors: map[string]xs6.Logic{"judge": judge}},
		States: []xs6.StateConfig{
			{
				Key: "idle",
				On:  xs6.Transitions{{Event: "PLAY", Target: "judging"}},
			},
			{
				Key:   "judging",
				After: []xs6.AfterConfig{xs6.After(timeout, "timedOut")},
				Invoke: []xs6.InvokeConfig{{
					ID:        "judge",
					Src:       "judge",
					InputFunc: func(s *xs6.Snapshot) any { return s.Context.(TurnState).Turn },
					OnDone: xs6.Transitions{{
						Target: "composing",
						Actions: []xs6.Action{xs6.Custom(func(s *xs6.Snapshot, e xs6.Event) {
							// The judgment output lands on the done event, and the turn
							// keeps it for the composition step.
							state := s.Context.(TurnState)
							if answers, ok := e["output"].([]systemone.Judgment); ok {
								state.Judgments = answers
							}
							s.Context = state
						})},
					}},
					OnError: xs6.Transitions{{Target: "failed"}},
				}},
			},
			{
				Key:  "composing",
				Type: "choice",
				Choice: func(s *xs6.Snapshot) string {
					state := s.Context.(TurnState)
					decision, facts, err := composeFor(state)
					if err != nil {
						state.Error = err.Error()
						s.Context = state
						return "failed"
					}
					state.Move, state.Rule, state.Facts = decision.UCI, decision.Rule, facts
					s.Context = state
					return "played"
				},
			},
			{Key: "played", Type: "final"},
			{Key: "timedOut"},
			{Key: "failed"},
		},
	})
	return machine
}

// composeFor calls the rule on the recorded turn and judgments, and returns the
// facts it used beside the move.
func composeFor(state TurnState) (Composed, Facts, error) {
	if state.Turn.FEN == "" {
		return Composed{}, Facts{}, errNoTurn
	}
	position, err := chess.FEN(state.Turn.FEN)
	if err != nil {
		return Composed{}, Facts{}, err
	}
	game := chess.NewGame(position)
	return Compose(game.Position(), state.Judgments)
}

var (
	errNoJudge = errorString("chessmatch: no judge configured")
	errNoTurn  = errorString("chessmatch: the turn has no FEN")
)

type errorString string

func (e errorString) Error() string { return string(e) }
