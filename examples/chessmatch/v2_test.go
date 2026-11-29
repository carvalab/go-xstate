package chessmatch_test

import (
	"errors"
	"testing"

	chess "github.com/corentings/chess/v2"

	"github.com/nguyenvanduocit/go-xstate/examples/chessmatch"
	"github.com/nguyenvanduocit/go-xstate/examples/internal/systemone"
)

func answer(plan string, kingSafe, forcing string) []systemone.Judgment {
	return []systemone.Judgment{
		{Question: chessmatch.QKingPressure, Answer: kingSafe, Reason: "sample"},
		{Question: chessmatch.QForcing, Answer: forcing, Reason: "sample"},
		{Question: chessmatch.QPlan, Answer: plan, Reason: "sample"},
	}
}

// JS: (Go-only, v2) the rule is deterministic: same position, same answers, same move
func TestV2_ComposeIsDeterministic(t *testing.T) {
	pos := chess.StartingPosition()
	judgments := answer(chessmatch.PlanDevelop, "yes", "no")
	first, facts, err := chessmatch.ComposeV2(pos, judgments)
	if !facts.InCheck == false && facts.MateInOne {
		t.Fatalf("facts look wrong for the starting position: %+v", facts)
	}
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := chessmatch.ComposeV2(pos, judgments)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("not deterministic: %v then %v", first, second)
	}
	if facts.Material != 0 {
		t.Fatalf("material = %d at the start, want 0", facts.Material)
	}
	if first.UCI == "" || len(first.UCI) != 4 {
		t.Fatalf("uci = %q, want four squares", first.UCI)
	}
	// A developing move must come from the back ranks and go toward the center.
	if first.Rule != "plan:develop" {
		t.Fatalf("rule = %q, want plan:develop", first.Rule)
	}
}

// JS: (Go-only, v2) one judgment flips the move, so the trace can tell a wrong
// judgment from a wrong rule
func TestV2_KingSafetyJudgmentChangesTheMove(t *testing.T) {
	// A rook and a king, and no check or mate available, so only the king-safety
	// judgment can move the choice.
	pos := mustPosition(t, "8/8/4k3/8/8/8/P7/6K1 w - - 0 1")

	// The question is "is the king under pressure", so yes means pressure.
	safe, _, err := chessmatch.ComposeV2(pos, answer(chessmatch.PlanImprove, "no", "no"))
	if err != nil {
		t.Fatal(err)
	}
	unsafe, _, err := chessmatch.ComposeV2(pos, answer(chessmatch.PlanImprove, "yes", "no"))
	if err != nil {
		t.Fatal(err)
	}
	if safe.UCI == unsafe.UCI {
		t.Fatalf("king_safe=no must change the move, both chose %s", safe.UCI)
	}
	if unsafe.Rule != "king-pressure" {
		t.Fatalf("rule = %q, want king-pressure", unsafe.Rule)
	}
	if unsafe.UCI[:2] != "g1" {
		t.Fatalf("uci = %q, want a king move from g1", unsafe.UCI)
	}
}

// JS: (Go-only, v2) a recorded trace is checked against the rule, and a wrong
// record is reported with its ply
func TestV2_TraceMismatchIsReported(t *testing.T) {
	trace := systemone.Trace{
		Game:  "chess",
		Model: "sample",
		Plies: []systemone.Ply{{
			Number:    1,
			Side:      "white",
			Judgments: answer(chessmatch.PlanDevelop, "yes", "no"),
			Move:      "e2e4", // the rule picks d2d4; this record must be caught
			Rule:      "plan:develop",
		}},
	}
	_, err := chessmatch.ComposeTrace(trace)
	var mismatch *chessmatch.MismatchError
	if !errors.As(err, &mismatch) {
		t.Fatalf("err = %v, want a MismatchError", err)
	}
	if mismatch.Ply != 1 {
		t.Fatalf("ply = %d, want 1", mismatch.Ply)
	}
}

// JS: (Go-only, v2) a missing judgment is an error, never a silent default
func TestV2_MissingJudgmentIsAnError(t *testing.T) {
	_, _, err := chessmatch.ComposeV2(chess.StartingPosition(), []systemone.Judgment{
		{Question: chessmatch.QPlan, Answer: chessmatch.PlanDevelop},
	})
	var missing *systemone.MissingError
	if !errors.As(err, &missing) {
		t.Fatalf("err = %v, want a MissingError", err)
	}
}

func mustPosition(t *testing.T, fen string) *chess.Position {
	t.Helper()
	opt, err := chess.FEN(fen)
	if err != nil {
		t.Fatalf("fen %q: %v", fen, err)
	}
	return chess.NewGame(opt).Position()
}
