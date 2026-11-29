// Command v6-viz prints a v6 machine as the graph the CLI reports, or as a diagram
// generated from that graph.
//
//	v6-viz -machine machine.json -format json     # same shape as `xstate inspect`
//	v6-viz -machine machine.json -format mermaid  # stateDiagram-v2 text
//	v6-viz -machine machine.json -format dot      # Graphviz digraph
//
// The renderers are pure functions of the graph, so what a diagram shows is what
// Inspect reports. A definition with @code expressions is refused, like the CLI.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

func main() {
	machinePath := flag.String("machine", "", "machine definition JSON")
	format := flag.String("format", "mermaid", "json, mermaid, or dot")
	flag.Parse()
	if *machinePath == "" {
		fmt.Fprintln(os.Stderr, "usage: v6-viz -machine machine.json -format json|mermaid|dot")
		flag.PrintDefaults()
		os.Exit(1)
	}
	raw, err := os.ReadFile(*machinePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var definition map[string]any
	if err := json.Unmarshal(raw, &definition); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", *machinePath, err)
		os.Exit(1)
	}
	machine, err := xs6.MachineFromJSON(definition)
	if err != nil {
		fmt.Fprintln(os.Stderr, "v6-viz:", err)
		os.Exit(1)
	}
	switch *format {
	case "json":
		out, err := json.MarshalIndent(machine.Inspect(), "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("%s\n", out)
	case "mermaid":
		fmt.Print(xs6.Mermaid(machine))
	case "dot":
		fmt.Print(xs6.DOT(machine))
	default:
		fmt.Fprintf(os.Stderr, "unknown format %q; use json, mermaid, or dot\n", *format)
		os.Exit(1)
	}
}
