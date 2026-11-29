// Command xstate6-verify runs one machine definition on the v5 engine in
// xstate/ and on xstate6/, prints every step where they disagree, and exits:
//
//	0  the two engines agree on the whole trace
//	2  they differ (the trace is printed)
//	3  the v5 engine cannot load the definition
//	1  bad input
//
// It is the command form of xstate-codemod's baseline and verify, for Go.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/nguyenvanduocit/go-xstate/internal/v5json"
	xs "github.com/nguyenvanduocit/go-xstate/xstate"
	xs6 "github.com/nguyenvanduocit/go-xstate/xstate6"
)

func main() {
	machinePath := flag.String("machine", "", "machine definition JSON")
	eventsPath := flag.String("events", "", "events JSON array")
	flag.Parse()
	if *machinePath == "" || *eventsPath == "" {
		fmt.Fprintln(os.Stderr, "usage: xstate6-verify -machine machine.json -events events.json")
		flag.PrintDefaults()
		os.Exit(1)
	}
	var machine map[string]any
	var events []map[string]any
	if err := readJSON(*machinePath, &machine); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := readJSON(*eventsPath, &events); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	candidate, err := candidateTrace(machine, events)
	if err != nil {
		fmt.Fprintln(os.Stderr, "xstate6:", err)
		os.Exit(1)
	}
	baseline, panicMsg := baselineTrace(machine, events)
	if panicMsg != "" {
		fmt.Printf("v5 cannot load this definition: %s\n", panicMsg)
		fmt.Printf("xstate6 ports %s; the definition uses a v6 feature the v5 JSON layer cannot express\n", xs6.XStateVersion)
		os.Exit(3)
	}
	if len(baseline) != len(candidate) {
		fmt.Printf("step counts differ: v5 %d, xstate6 %d\n", len(baseline), len(candidate))
		os.Exit(2)
	}
	differs := false
	for i := range baseline {
		if baseline[i] == candidate[i] {
			fmt.Printf("%d same   %s\n", i, candidate[i])
			continue
		}
		differs = true
		fmt.Printf("%d DIFF\n   v5      %s\n   xstate6 %s\n", i, baseline[i], candidate[i])
	}
	if differs {
		os.Exit(2)
	}
	fmt.Printf("traces agree on %d steps\n", len(candidate))
}

func candidateTrace(machine map[string]any, events []map[string]any) ([]string, error) {
	m, err := xs6.MachineFromJSON(machine)
	if err != nil {
		return nil, err
	}
	actor := xs6.CreateActor(m).Start()
	defer actor.Stop()
	out := []string{describeV6(actor.GetSnapshot())}
	for _, e := range events {
		actor.Send(xs6.Event(e))
		out = append(out, describeV6(actor.GetSnapshot()))
	}
	return out, nil
}

func baselineTrace(machine map[string]any, events []map[string]any) (out []string, panicMsg string) {
	defer func() {
		if r := recover(); r != nil {
			out, panicMsg = nil, fmt.Sprint(r)
		}
	}()
	m := xs.CreateMachineFromJSON(v5json.Shape(machine))
	actor := xs.CreateActor(m).Start()
	defer actor.Stop()
	out = append(out, describeV5(actor.GetSnapshot()))
	for _, e := range events {
		actor.Send(xs.E(e))
		out = append(out, describeV5(actor.GetSnapshot()))
	}
	return out, ""
}

func describeV6(s *xs6.Snapshot) string {
	return fmt.Sprintf("value=%s context=%s status=%s", jsonOf(s.Value), jsonOf(contextOrEmpty(s.Context)), s.Status)
}

func describeV5(s *xs.MachineSnapshot[any]) string {
	return fmt.Sprintf("value=%s context=%s status=%s", jsonOf(s.Value), jsonOf(contextOrEmpty(s.Context)), s.Status)
}

// contextOrEmpty treats a nil context and an empty one as the same state.
func contextOrEmpty(v any) any {
	if v == nil {
		return map[string]any{}
	}
	return v
}

func jsonOf(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(raw)
}

func readJSON(path string, out any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
