package chessmatch

import (
	"errors"
	"fmt"
	"math"

	chess "github.com/corentings/chess/v2"
	"github.com/nguyenvanduocit/go-xstate/examples/internal/systemone"
)

// V2 is the System One shape of this example.
//
// v1 gives the model the whole legal move list and takes one move back, with a
// confidence. v2 asks four small questions, and ComposeV2 picks the move from
// the answers plus the facts the board already holds. Each ply records both, so
// a bad move can be traced to a judgment or to the rule.
//
// See https://typesafe.ai/blog/dont-call-it-a-decision-model
const (
	// QKingSafe asks whether the king is safe beyond what a check shows.
	QKingSafe = "king_safe"
	// QThreat asks whether the opponent threatens something worth more than a pawn.
	QThreat = "opponent_threat"
	// QForcing asks whether a forcing line is worth taking.
	QForcing = "forcing_check"
	// QPlan carries the intention for this turn.
	QPlan = "plan"
)

// The plan values QPlan may take.
const (
	PlanAttack  = "attack"
	PlanDevelop = "develop"
	PlanTrade   = "trade"
	PlanDefend  = "defend"
	PlanImprove = "improve"
)

// V2Questions is what the model is asked on every turn.
var V2Questions = []string{QKingSafe, QThreat, QForcing, QPlan}

// V2Decision is the move the rule chose, and which rule chose it.
type V2Decision struct {
	UCI   string
	Rule  string
	Score int
}

// ComposeV2 picks a legal move from the judgments and the position. It is
// deterministic: the same position and the same answers always give the same
// move, and ties break on the move text.
func ComposeV2(pos *chess.Position, judgments []systemone.Judgment) (V2Decision, error) {
	if err := systemone.Answered(judgments, V2Questions); err != nil {
		return V2Decision{}, err
	}
	moves := pos.ValidMoves()
	if len(moves) == 0 {
		return V2Decision{}, errors.New("chessmatch: no legal moves")
	}
	plan := systemone.Answer(judgments, QPlan)
	kingUnsafe := systemone.No(judgments, QKingSafe)
	threat := systemone.Yes(judgments, QThreat)
	forcing := systemone.Yes(judgments, QForcing)

	best := V2Decision{Score: math.MinInt}
	for i := range moves {
		move := moves[i]
		uci := square(move.S1()) + square(move.S2())
		score, rule := 0, "quiet"
		next := pos.Update(&move)
		switch {
		case next.Status() == chess.Checkmate:
			score, rule = 1_000_000, "mate"
		default:
			if move.HasTag(chess.Capture) {
				score += 10 * pieceValue(pos.Board().Piece(move.S2()).Type())
				rule = "capture"
			}
			if move.HasTag(chess.Check) {
				score += 300
				if rule == "quiet" {
					rule = "check"
				}
			}
			score += centerBonus(move.S2())
			switch plan {
			case PlanDevelop:
				if homeSquare(move.S1()) {
					score += 120
					if rule == "quiet" {
						rule = "plan:develop"
					}
				}
			case PlanAttack:
				if move.HasTag(chess.Check) || move.HasTag(chess.Capture) {
					score += 150
					rule = "plan:attack"
				}
			case PlanTrade:
				if move.HasTag(chess.Capture) {
					score += 100
					rule = "plan:trade"
				}
			case PlanDefend:
				if homeSquare(move.S1()) {
					score += 60
				}
			}
			if threat && move.HasTag(chess.Capture) {
				score += 80
			}
			if forcing && move.HasTag(chess.Check) {
				score += 400
				rule = "forcing"
			}
			if kingUnsafe && isKingMove(pos, move.S1()) {
				score += 200
				rule = "king-safety"
			}
		}
		if score > best.Score || (score == best.Score && uci < best.UCI) {
			best = V2Decision{UCI: uci, Rule: rule, Score: score}
		}
	}
	return best, nil
}

// pieceValue is the usual centipawn scale, in pawns.
func pieceValue(t chess.PieceType) int {
	switch t {
	case chess.Pawn:
		return 1
	case chess.Knight, chess.Bishop:
		return 3
	case chess.Rook:
		return 5
	case chess.Queen:
		return 9
	case chess.King:
		return 100
	}
	return 0
}

// centerBonus prefers the four central squares, then the ring around them.
func centerBonus(sq chess.Square) int {
	switch square(sq) {
	case "d4", "e4", "d5", "e5":
		return 30
	case "c4", "f4", "c5", "f5":
		return 20
	case "c3", "f3", "c6", "f6":
		return 10
	}
	return 0
}

// homeSquare reports whether a piece stands on its own back two ranks.
func homeSquare(sq chess.Square) bool {
	rank := int(sq.Rank())
	return rank <= 1 || rank >= 6
}

func isKingMove(pos *chess.Position, from chess.Square) bool {
	return pos.Board().Piece(from).Type() == chess.King
}

func square(sq chess.Square) string { return sq.String() }

// ComposeTrace replays recorded judgments through ComposeV2 and checks that each
// ply yields the move the trace recorded, so a test compares the rule against the
// recording instead of trusting either.
func ComposeTrace(trace systemone.Trace) ([]V2Decision, error) {
	pos := chess.StartingPosition()
	out := make([]V2Decision, 0, len(trace.Plies))
	for _, ply := range trace.Plies {
		decision, err := ComposeV2(pos, ply.Judgments)
		if err != nil {
			return nil, err
		}
		if decision.UCI != ply.Move {
			return nil, &MismatchError{Ply: ply.Number, Want: ply.Move, Got: decision.UCI, Rule: decision.Rule}
		}
		move, err := decodeUCI(pos, ply.Move)
		if err != nil {
			return nil, err
		}
		pos = pos.Update(move)
		out = append(out, decision)
	}
	return out, nil
}

// MismatchError says which ply the rule disagreed with.
type MismatchError struct {
	Ply  int
	Want string
	Got  string
	Rule string
}

func (e *MismatchError) Error() string {
	return fmt.Sprintf("chessmatch: ply %d recorded %s, the rule chose %s (%s)", e.Ply, e.Want, e.Got, e.Rule)
}

// decodeUCI turns "e2e4" into a legal move on this position.
func decodeUCI(pos *chess.Position, uci string) (*chess.Move, error) {
	if len(uci) < 4 {
		return nil, errors.New("chessmatch: not a UCI move: " + uci)
	}
	for _, candidate := range pos.ValidMoves() {
		move := candidate
		if square(move.S1())+square(move.S2()) == uci[:4] {
			return &move, nil
		}
	}
	return nil, errors.New("chessmatch: no legal move for " + uci)
}
