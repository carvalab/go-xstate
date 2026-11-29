// Package systemone holds the shape shared by the v2 match examples.
//
// v1 asked the model to pick one move from the whole legal list and to report a
// confidence. That is one large choice, and the only explanation it leaves is a
// number. v2 follows the System One idea: the model answers small atomic
// judgments, Go composes the move from those answers plus the facts it can
// compute exactly, and every ply records both, so a bad move can be traced to a
// judgment or to a rule.
//
// The name matters: TypeSafe calls this kind of model a System One model, not a
// decision model. See https://typesafe.ai/blog/dont-call-it-a-decision-model
package systemone

import (
	"encoding/json"
	"os"
)

// Judgment is one answer to one question, with the reason the model gave.
type Judgment struct {
	Question   string  `json:"question"`
	Answer     string  `json:"answer"`
	Reason     string  `json:"reason"`
	Confidence float64 `json:"confidence"`
}

// Ask is what the model receives: the position and the questions. It never
// receives a move to pick.
type Ask struct {
	Game      string   `json:"game"`
	Board     string   `json:"board"`
	Side      string   `json:"side"`
	Questions []string `json:"questions"`
}

// Ply is one turn as it is recorded: what was asked, what came back, what code
// computed, and what the rule did with it.
//
// The article's point lives in the split between Judgments and Facts. A fact is
// arithmetic or a lookup, so code answers it and the model is never asked. Only a
// judgment reaches the model. A recorded ply shows both, which is how a bad move is
// traced to a wrong judgment or to a wrong rule.
type Ply struct {
	Number    int            `json:"number"`
	Side      string         `json:"side"`
	Model     string         `json:"model"`
	Board     string         `json:"board,omitempty"`
	Facts     map[string]any `json:"facts,omitempty"`
	Judgments []Judgment     `json:"judgments"`
	Move      string         `json:"move"`
	Rule      string         `json:"rule"`
	Reason    string         `json:"reason,omitempty"`
	CostUSD   float64        `json:"cost_usd,omitempty"`
	LatencyMS int64          `json:"latency_ms,omitempty"`
}

// Trace is a recorded game. Tests replay the judgments in it and re-derive each
// move, so the Go rule is what gets checked, not the model.
type Trace struct {
	Game  string `json:"game"`
	Model string `json:"model"`
	Plies []Ply  `json:"plies"`
}

// Answer returns the answer to a question, or "" when the model did not answer.
func Answer(judgments []Judgment, question string) string {
	for _, j := range judgments {
		if j.Question == question {
			return j.Answer
		}
	}
	return ""
}

// Yes reports whether the model answered affirmatively.
func Yes(judgments []Judgment, question string) bool {
	switch Answer(judgments, question) {
	case "yes", "true", "y":
		return true
	}
	return false
}

// No reports whether the model answered negatively. A missing answer is not a no.
func No(judgments []Judgment, question string) bool {
	switch Answer(judgments, question) {
	case "no", "false", "n":
		return true
	}
	return false
}

// Answered reports whether every question has an answer, so a rule never decides
// on a missing judgment by accident.
func Answered(judgments []Judgment, questions []string) error {
	for _, q := range questions {
		if Answer(judgments, q) == "" {
			return &MissingError{Question: q}
		}
	}
	return nil
}

// MissingError says which judgment the model skipped.
type MissingError struct{ Question string }

func (e *MissingError) Error() string {
	return "systemone: the model did not answer " + e.Question
}

// SaveTrace writes a trace as JSON.
func SaveTrace(path string, t Trace) error {
	raw, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// LoadTrace reads a trace from JSON.
func LoadTrace(path string) (Trace, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Trace{}, err
	}
	var t Trace
	if err := json.Unmarshal(raw, &t); err != nil {
		return Trace{}, err
	}
	return t, nil
}
