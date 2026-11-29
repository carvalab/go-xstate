package badukmatch

import (
	"errors"

	"github.com/nguyenvanduocit/go-xstate/examples/internal/systemone"
)

// V2 is the System One shape of this example. v1 gives the model the board and
// the legal moves and takes one move back. v2 asks four small questions, and
// ComposeV2 picks the move from the answers plus the facts the rules already
// hold: liberties, groups in atari, and who is stronger where.
//
// See https://typesafe.ai/blog/dont-call-it-a-decision-model
// The model is asked only what code cannot answer. Whether a group has one liberty,
// how many liberties the weakest group has, and who holds more stones are facts, so
// Go computes them and they never reach the model.
const (
	// QOpponentStrong asks whether the opponent is stronger in this area.
	QOpponentStrong = "opponent_strong"
	// QBigPoint asks whether an open point is the biggest move.
	QBigPoint = "big_point"
	// QPlan carries the intention for this turn.
	QPlan = "plan"
)

// V2Facts is what code answers exactly for one position.
type V2Facts struct {
	GroupsInAtari    int `json:"groups_in_atari"`
	WeakestLiberties int `json:"weakest_liberties"`
	MyStones         int `json:"my_stones"`
	OpponentStones   int `json:"opponent_stones"`
}

// The plan values QPlan may take.
const (
	PlanExpand  = "expand"
	PlanAttack  = "attack"
	PlanDefend  = "defend"
	PlanEndgame = "endgame"
)

// V2Questions is what the model is asked on every turn, and nothing else.
var V2Questions = []string{QOpponentStrong, QBigPoint, QPlan}

// V2Decision is the move the rule chose, and which rule chose it.
type V2Decision struct {
	Move  string
	Rule  string
	Score int
}

// ComposeV2 picks a legal move from the judgments and the position, and returns the
// facts it computed too.
//
// The rule never asks the model a question code can answer: a group in atari is
// arithmetic, so the saving move is chosen from the facts, not from a judgment.
func ComposeV2(p position, judgments []systemone.Judgment) (V2Decision, V2Facts, error) {
	if err := systemone.Answered(judgments, V2Questions); err != nil {
		return V2Decision{}, V2Facts{}, err
	}
	moves := p.legalMoves()
	if len(moves) == 0 {
		return V2Decision{}, V2Facts{}, errors.New("badukmatch: no legal moves")
	}
	mine := p.toPlay()
	facts := computeFacts(p, mine)
	strong := systemone.Yes(judgments, QOpponentStrong)
	big := systemone.Yes(judgments, QBigPoint)
	plan := systemone.Answer(judgments, QPlan)

	best := V2Decision{Score: -1 << 30}
	for _, move := range moves {
		if move == "pass" {
			continue
		}
		next, err := p.play(move)
		if err != nil {
			continue
		}
		atRisk, weakest := atRisk(next, mine)
		score := -atRisk*1000 + weakest*20 + spaceGain(p, next, mine)*5
		rule := "liberties"
		switch {
		case facts.GroupsInAtari > 0 && atRisk == 0:
			// A fact decided this: a group was in atari and this move saves it.
			score += 2000
			rule = "save-atari"
		case facts.GroupsInAtari > 0:
			score -= 2000
		case atRisk == 0 && weakest >= 3:
			rule = "shape"
		}
		if strong {
			score -= adjacentStones(p, move, other(mine)) * 40
			if rule == "shape" {
				rule = "avoid-strong"
			}
		}
		if big {
			score += centerBonus(p.size, move)
		}
		if plan == PlanExpand {
			score += spaceGain(p, next, mine) * 5
		}
		if plan == PlanAttack {
			score += adjacentStones(p, move, other(mine)) * 15
		}
		if score > best.Score || (score == best.Score && (best.Move == "" || move < best.Move)) {
			best = V2Decision{Move: move, Rule: rule, Score: score}
		}
	}
	if best.Move == "" {
		return V2Decision{Move: "pass", Rule: "pass"}, facts, nil
	}
	return best, facts, nil
}

// computeFacts answers what code can answer exactly. None of it reaches the model.
func computeFacts(p position, mine byte) V2Facts {
	facts := V2Facts{}
	facts.GroupsInAtari, facts.WeakestLiberties = atRisk(p, mine)
	for index := 0; index < len(p.cells); index++ {
		switch p.cells[index] {
		case mine:
			facts.MyStones++
		case other(mine):
			facts.OpponentStones++
		}
	}
	return facts
}

// atRisk counts the groups of one color with a single liberty, and returns the
// fewest liberties any of them has.
func atRisk(p position, mine byte) (groups int, fewest int) {
	fewest = -1
	seen := make([]bool, len(p.cells))
	for index := 0; index < len(p.cells); index++ {
		if p.cells[index] != mine || seen[index] {
			continue
		}
		stones := groupOf(p, index)
		for _, stone := range stones {
			seen[stone] = true
		}
		libs := liberties(p.cells, stones, p.size)
		if libs == 1 {
			groups++
		}
		if fewest < 0 || libs < fewest {
			fewest = libs
		}
	}
	if fewest < 0 {
		return 0, 0
	}
	return groups, fewest
}

// groupOf returns the stones connected to index, as group does without the
// liberty flag.
func groupOf(p position, index int) []int {
	stones, _ := group([]byte(p.cells), index, p.size)
	return stones
}

// liberties counts the empty points touching a group.
func liberties(cells string, stones []int, size int) int {
	seen := map[int]bool{}
	for _, stone := range stones {
		for _, next := range neighbors(stone, size) {
			if cells[next] == '.' {
				seen[next] = true
			}
		}
	}
	return len(seen)
}

// spaceGain is how many liberties the move adds to its own stones.
func spaceGain(before, after position, mine byte) int {
	return totalLiberties(after, mine) - totalLiberties(before, mine)
}

func totalLiberties(p position, mine byte) int {
	seen := make([]bool, len(p.cells))
	total := 0
	unique := map[int]bool{}
	for index := 0; index < len(p.cells); index++ {
		if p.cells[index] != mine || seen[index] {
			continue
		}
		stones := groupOf(p, index)
		for _, stone := range stones {
			seen[stone] = true
		}
		for _, stone := range stones {
			for _, next := range neighbors(stone, p.size) {
				if p.cells[next] == '.' && !unique[next] {
					unique[next] = true
					total++
				}
			}
		}
	}
	return total
}

// adjacentStones counts the stones of one color touching the move's point.
func adjacentStones(p position, move string, color byte) int {
	index, err := point(move, p.size)
	if err != nil {
		return 0
	}
	count := 0
	for _, next := range neighbors(index, p.size) {
		if p.cells[next] == color {
			count++
		}
	}
	return count
}

// centerBonus rewards points closer to the center, so an open board plays
// toward the middle.
func centerBonus(size int, move string) int {
	index, err := point(move, size)
	if err != nil {
		return 0
	}
	center := size / 2
	distance := abs(index%size-center) + abs(index/size-center)
	return (center - distance) * 8
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// toPlay is the stone color whose turn it is.
func (p position) toPlay() byte {
	if p.black {
		return 'X'
	}
	return 'O'
}

func other(color byte) byte {
	if color == 'X' {
		return 'O'
	}
	return 'X'
}

// ComposeTrace replays recorded judgments and checks each ply against the
// recording's move.
func ComposeTrace(trace systemone.Trace, start position) ([]V2Decision, error) {
	p := start
	out := make([]V2Decision, 0, len(trace.Plies))
	for _, ply := range trace.Plies {
		decision, _, err := ComposeV2(p, ply.Judgments)
		if err != nil {
			return nil, err
		}
		if decision.Move != ply.Move {
			return nil, &MismatchError{Ply: ply.Number, Want: ply.Move, Got: decision.Move, Rule: decision.Rule}
		}
		next, err := p.play(decision.Move)
		if err != nil {
			return nil, err
		}
		p = next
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
	return "badukmatch: ply " + itoa(e.Ply) + " recorded " + e.Want + ", the rule chose " + e.Got + " (" + e.Rule + ")"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	out := ""
	for n > 0 {
		out = string(rune('0'+n%10)) + out
		n /= 10
	}
	return out
}
