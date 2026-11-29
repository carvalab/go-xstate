// Command v6-viz prints a v6 machine as the graph the CLI reports, or as a diagram
// generated from that graph.
//
//	v6-viz -machine machine.json -format json     # same shape as `xstate inspect`
//	v6-viz -machine machine.json -format mermaid  # stateDiagram-v2 text
//	v6-viz -machine machine.json -format dot      # Graphviz digraph
//	v6-viz -machine machine.json -serve           # a page that draws the diagram
//
// The renderers are pure functions of the graph, so what a diagram shows is what
// Inspect reports. A definition with @code expressions is refused, like the CLI.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

func main() {
	machinePath := flag.String("machine", "", "machine definition JSON")
	format := flag.String("format", "mermaid", "json, mermaid, or dot")
	serve := flag.Bool("serve", false, "serve a page that draws the diagram with pele")
	addr := flag.String("addr", "127.0.0.1:8739", "address for -serve")
	dir := flag.String("dir", "", "with -serve, serve every *.machine.json in this directory")
	flag.Parse()
	if *machinePath == "" && !(*serve && *dir != "") {
		fmt.Fprintln(os.Stderr, "usage: v6-viz -machine machine.json -format json|mermaid|dot")
		flag.PrintDefaults()
		os.Exit(1)
	}
	var machine *xs6.Machine
	if *machinePath != "" {
		m, err := loadMachine(*machinePath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "v6-viz:", err)
			os.Exit(1)
		}
		machine = m
	}
	if *serve && *dir != "" {
		if err := serveDir(*addr, *dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *serve {
		if err := servePage(*addr, machineName(*machinePath), xs6.Mermaid(machine)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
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

// peleURL is Pele's global build on jsDelivr. It is deliberately `@latest`: the
// diagram is always drawn by the newest release, so a page in this repository
// cannot pin a renderer the rest of the world has moved past. The trade, stated
// where it belongs: a release can change how a diagram looks, or break it, with no
// commit here. For a fixed renderer, change `@latest` to a version, or render the
// SVG with pele-go instead.
const peleURL = "https://cdn.jsdelivr.net/npm/pele@latest/dist/pele.global.js"

// page returns the viewer as one self-contained document: the Mermaid text, and
// the script that hands it to Pele.
func page(name, mermaid string) string {
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"en\">\n<head>\n")
	b.WriteString("<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	fmt.Fprintf(&b, "<title>%s - go-xstate v6</title>\n", html.EscapeString(name))
	b.WriteString("<style>\n")
	b.WriteString("  :root { color-scheme: light dark; }\n")
	b.WriteString("  body { margin: 0; padding: 24px; font: 14px/1.5 ui-sans-serif, system-ui, sans-serif; }\n")
	b.WriteString("  h1 { font-size: 18px; margin: 0 0 4px; }\n")
	b.WriteString("  p { margin: 0 0 20px; opacity: .7; }\n")
	b.WriteString("  #diagram { overflow: auto; }\n")
	b.WriteString("  #error { color: #b3261e; white-space: pre-wrap; }\n")
	b.WriteString("  details { margin-top: 24px; opacity: .7; }\n")
	b.WriteString("  pre { overflow: auto; }\n")
	b.WriteString("</style>\n</head>\n<body>\n")
	fmt.Fprintf(&b, "<h1>%s</h1>\n", html.EscapeString(name))
	b.WriteString("<p>Drawn by <a href=\"https://github.com/obsidianmd/pele\">pele</a> from the Mermaid that <code>v6-viz</code> printed.</p>\n")
	b.WriteString("<div id=\"diagram\"></div>\n")
	b.WriteString("<div id=\"error\"></div>\n")
	b.WriteString("<details><summary>Mermaid source</summary>\n<pre id=\"source\">")
	b.WriteString(html.EscapeString(mermaid))
	b.WriteString("</pre>\n</details>\n")
	fmt.Fprintf(&b, "<script src=%q></script>\n", peleURL)
	b.WriteString("<script>\n")
	b.WriteString("  const source = document.getElementById('source').textContent;\n")
	b.WriteString("  try {\n")
	b.WriteString("    pele.mount(document.getElementById('diagram'), source);\n")
	b.WriteString("  } catch (err) {\n")
	b.WriteString("    document.getElementById('error').textContent = 'pele could not draw this diagram: ' + err;\n")
	b.WriteString("  }\n")
	b.WriteString("</script>\n</body>\n</html>\n")
	return b.String()
}

// handler serves the page.
func handler(name, mermaid string) http.Handler {
	document := []byte(page(name, mermaid))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(document)
	})
}

// servePage listens, prints the URL, and waits for Ctrl-C.
func servePage(addr, name, mermaid string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: handler(name, mermaid), ReadHeaderTimeout: 5 * time.Second}
	fmt.Printf("v6-viz: http://%s\n", listener.Addr())
	fmt.Println("press ctrl-c to stop")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// machineName is the fixture's name, for the page title: "toggle" from
// "toggle.machine.json".
func machineName(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(strings.TrimSuffix(base, filepath.Ext(base)), ".machine")
}

// loadMachine reads a definition and builds the machine, refusing what the CLI
// refuses.
func loadMachine(path string) (*xs6.Machine, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var definition map[string]any
	if err := json.Unmarshal(raw, &definition); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return xs6.MachineFromJSON(definition)
}

// dirHandler builds the index and one page per *.machine.json in dir. Every page
// is built from the file on request, so a fixture that changes on disk needs no
// restart.
func dirHandler(dir string) (http.Handler, []string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	machines := map[string]string{}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".machine.json")
		if !ok || entry.IsDir() {
			continue
		}
		machines[name] = filepath.Join(dir, entry.Name())
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil, nil, fmt.Errorf("v6-viz: no *.machine.json in %s", dir)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var b strings.Builder
		b.WriteString("<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\">\n")
		b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
		b.WriteString("<title>go-xstate v6 machines</title>\n")
		b.WriteString("<style>:root{color-scheme:light dark}body{margin:0;padding:24px;font:14px/1.6 ui-sans-serif,system-ui,sans-serif}a{color:inherit}</style>\n")
		b.WriteString("</head><body><h1>go-xstate v6 machines</h1><ul>\n")
		for _, name := range names {
			fmt.Fprintf(&b, "<li><a href=\"/m/%s\">%s</a></li>\n", url.PathEscape(name), html.EscapeString(name))
		}
		b.WriteString("</ul></body></html>\n")
		_, _ = w.Write([]byte(b.String()))
	})
	mux.HandleFunc("/m/", func(w http.ResponseWriter, r *http.Request) {
		name, err := url.PathUnescape(strings.TrimPrefix(r.URL.Path, "/m/"))
		path, ok := machines[name]
		if err != nil || !ok {
			http.NotFound(w, r)
			return
		}
		machine, err := loadMachine(path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page(name, xs6.Mermaid(machine))))
	})
	return mux, names, nil
}

// serveDir listens and serves every machine in dir.
func serveDir(addr, dir string) error {
	handler, names, err := dirHandler(dir)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	fmt.Printf("v6-viz: http://%s  (%d machines from %s)\n", listener.Addr(), len(names), dir)
	fmt.Println("press ctrl-c to stop")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
