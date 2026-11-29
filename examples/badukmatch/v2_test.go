package badukmatch

import (
	"errors"
	"testing"

	"github.com/nguyenvanduocit/go-xstate/examples/internal/systemone"
)

func answer(plan string, strong, big string) []systemone.Judgment {
	return []systemone.Judgment{
		{Question: QOpponentStrong, Answer: strong, Reason: "sample"},
		{Question: QBigPoint, Answer: big, Reason: "sample"},
		{Question: QPlan, Answer: plan, Reason: "sample"},
	}
}

// atariPosition puts a white stone on C3 with one liberty, because black holds
// B3, D3, and C2, so C4 is the only move that saves it.
func atariPosition(t *testing.T) position {
	t.Helper()
	p := newPosition(9)
	cells := []byte(p.cells)
	set := func(move string, stone byte) {
		index, err := point(move, 9)
		if err != nil {
			t.Fatalf("point %q: %v", move, err)
		}
		cells[index] = stone
	}
	set("C3", 'O')
	set("B3", 'X')
	set("D3", 'X')
	set("C2", 'X')
	p.cells = string(cells)
	p.black = false // white to play
	return p
}

// JS: (Go-only, v2) a group in atari is saved, and the trace says which rule did it
func TestV2_SavesGroupInAtari(t *testing.T) {
	p := atariPosition(t)
	decision, facts, err := ComposeV2(p, answer(PlanDefend, "no", "no"))
	if err != nil {
		t.Fatal(err)
	}
	if decision.Move != "C4" {
		t.Fatalf("move = %s, want C4 (rule %s)", decision.Move, decision.Rule)
	}
	if decision.Rule != "save-atari" {
		t.Fatalf("rule = %q, want save-atari", decision.Rule)
	}
	// A fact chose this move: code saw the group in atari, the model was not asked.
	if facts.GroupsInAtari != 1 {
		t.Fatalf("facts.GroupsInAtari = %d, want 1", facts.GroupsInAtari)
	}
	if _, err := p.play(decision.Move); err != nil {
		t.Fatalf("the chosen move must be legal: %v", err)
	}
}

// JS: (Go-only, v2) an open board plays toward the center when big_point is yes
func TestV2_EmptyBoardPlaysCenter(t *testing.T) {
	p := newPosition(9)
	decision, facts, err := ComposeV2(p, answer(PlanExpand, "no", "yes"))
	if err != nil {
		t.Fatal(err)
	}
	if decision.Move != "E5" {
		t.Fatalf("move = %s, want E5", decision.Move)
	}
	if facts.MyStones != 0 || facts.OpponentStones != 0 || facts.GroupsInAtari != 0 {
		t.Fatalf("facts = %+v, want an empty board", facts)
	}
}

// JS: (Go-only, v2) a missing judgment is an error, never a silent default
func TestV2_MissingJudgmentIsAnError(t *testing.T) {
	_, _, err := ComposeV2(newPosition(9), []systemone.Judgment{{Question: QPlan, Answer: PlanExpand}})
	var missing *systemone.MissingError
	if !errors.As(err, &missing) {
		t.Fatalf("err = %v, want a MissingError", err)
	}
}

// JS: (Go-only, v2) a recorded ply is checked against the rule
func TestV2_TraceMismatchIsReported(t *testing.T) {
	trace := systemone.Trace{
		Game:  "baduk",
		Model: "sample",
		Plies: []systemone.Ply{{
			Number:    1,
			Side:      "black",
			Judgments: answer(PlanExpand, "no", "yes"),
			Move:      "D4", // the rule picks E5 on an open board
			Rule:      "shape",
		}},
	}
	_, err := ComposeTrace(trace, newPosition(9))
	var mismatch *MismatchError
	if !errors.As(err, &mismatch) {
		t.Fatalf("err = %v, want a MismatchError", err)
	}
	if mismatch.Ply != 1 || mismatch.Got != "E5" {
		t.Fatalf("mismatch = %+v, want ply 1 got E5", mismatch)
	}
}
