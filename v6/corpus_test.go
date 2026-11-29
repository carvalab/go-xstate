package xstate_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

// The conformance corpus: every machine in testdata/v6/corpus with the traces the
// pinned CLI recorded for a set of event sequences. This is the broad check; the
// hand-translated suites cover the cases that need an explanation.
//
// Re-record with scripts/v6-corpus-record.sh after a pin move.
type corpusFile struct {
	XStateVersion string `json:"xstateVersion"`
	Machine       map[string]any
	Sequences     []struct {
		Events []map[string]any
		Trace  []struct {
			Value   any              `json:"value"`
			Context any              `json:"context"`
			Status  string           `json:"status"`
			Effects []map[string]any `json:"effects"`
		}
	}
}

func TestCorpusConformance(t *testing.T) {
	dir := filepath.Join("..", "xstate", "testdata", "v6", "corpus")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read corpus: %v", err)
	}
	machines, sequences := 0, 0
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" || len(entry.Name()) < 12 || entry.Name()[len(entry.Name())-12:] != ".corpus.json" {
			continue
		}
		name := entry.Name()[:len(entry.Name())-len(".corpus.json")]
		t.Run(name, func(t *testing.T) {
			var file corpusFile
			raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, &file); err != nil {
				t.Fatal(err)
			}
			if file.XStateVersion != xs6.XStateVersion {
				t.Fatalf("corpus was recorded at %s, this package ports %s", file.XStateVersion, xs6.XStateVersion)
			}
			machine, err := xs6.MachineFromJSON(file.Machine)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			machines++
			for i, seq := range file.Sequences {
				actor := xs6.CreateActor(machine).Start()
				got := []step{snapshotStep(actor.GetSnapshot())}
				for _, event := range seq.Events {
					before := actor.GetSnapshot()
					actor.Send(xs6.Event(event))
					got = append(got, stepAfter(before, actor.GetSnapshot()))
				}
				actor.Stop()
				sequences++

				want := make([]step, 0, len(seq.Trace))
				for _, recorded := range seq.Trace {
					effects := make([]map[string]any, 0, len(recorded.Effects))
					for _, effect := range recorded.Effects {
						if v, ok := normalize(effect).(map[string]any); ok {
							effects = append(effects, v)
						}
					}
					want = append(want, step{
						Value:   normalize(recorded.Value),
						Context: normalize(recorded.Context),
						Status:  recorded.Status,
						Effects: effects,
					})
				}
				if journal(got) != journal(want) {
					t.Fatalf("sequence %d (%v) differs from the CLI\n got:\n%s\nwant:\n%s", i, seq.Events, journal(got), journal(want))
				}
			}
		})
	}
	t.Logf("corpus: %d machines, %d sequences", machines, sequences)
}
