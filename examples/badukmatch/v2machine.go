package badukmatch

import (
	"context"
	"time"

	"github.com/nguyenvanduocit/go-xstate/examples/internal/systemone"
	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

// TurnMachine runs one System One turn on a baduk position as an XState 6
// machine: the model judges (invoke), Go composes the point (a choice state), and
// the turn ends in `played`.
//
// Same states as the chess turn, because the shape is the same:
//
//	idle       --PLAY-->  judging
//	judging    invoked logic, with an `after` timeout and onDone/onError
//	composing  a choice state, which leaves at once through its choice function
//	played     final, with the point, the rule, and the facts code computed

// TurnOptions is what the turn needs from the host.
type TurnOptions struct {
	Judgments func(ctx context.Context, turn Position) ([]systemone.Judgment, error)
	Timeout   time.Duration
	Clock     xs6.Clock
}

// Position is the board a turn plays from.
type Position struct {
	Size  int    `json:"size"`
	Cells string `json:"cells"`
	Black bool   `json:"black"`
}

// TurnState is the machine context after a turn.
type TurnState struct {
	Position  Position             `json:"turn"`
	Judgments []systemone.Judgment `json:"judgments"`
	Facts     Facts                `json:"facts"`
	Move      string               `json:"move"`
	Rule      string               `json:"rule"`
	Error     string               `json:"error,omitempty"`
}

// position turns a recorded turn into the board the rules work on.
func (t Position) position() position {
	p := newPosition(t.Size)
	p.cells = t.Cells
	p.black = t.Black
	return p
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
		turn, _ := input.(Position)
		return opts.Judgments(ctx, turn)
	})
	return xs6.CreateMachine(xs6.Config{
		ID:      "v2turn",
		Initial: "idle",
		Clock:   opts.Clock,
		Context: TurnState{},
		Sources: xs6.Sources{Actors: map[string]xs6.Logic{"judge": judge}},
		States: []xs6.StateConfig{
			{Key: "idle", On: xs6.Transitions{{Event: "PLAY", Target: "judging"}}},
			{
				Key:   "judging",
				After: []xs6.AfterConfig{xs6.After(timeout, "timedOut")},
				Invoke: []xs6.InvokeConfig{{
					ID:        "judge",
					Src:       "judge",
					InputFunc: func(s *xs6.Snapshot) any { return s.Context.(TurnState).Position },
					OnDone: xs6.Transitions{{
						Target: "composing",
						Actions: []xs6.Action{xs6.Custom(func(s *xs6.Snapshot, e xs6.Event) {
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
					decision, facts, err := Compose(state.Position.position(), state.Judgments)
					if err != nil {
						state.Error = err.Error()
						s.Context = state
						return "failed"
					}
					state.Move, state.Rule, state.Facts = decision.Move, decision.Rule, facts
					s.Context = state
					return "played"
				},
			},
			{Key: "played", Type: "final"},
			{Key: "timedOut"},
			{Key: "failed"},
		},
	})
}

var errNoJudge = errorString("badukmatch: no judge configured")

type errorString string

func (e errorString) Error() string { return string(e) }
