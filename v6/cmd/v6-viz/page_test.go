package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// JS: (Go-only) the page carries the diagram text and hands it to pele
func TestPageCarriesTheDiagramAndPele(t *testing.T) {
	mermaid := "stateDiagram-v2\n    [*] --> a\n    a --> b : GO\n"
	got := page("toggle", mermaid)

	if !strings.Contains(got, peleURL) {
		t.Fatalf("page does not load pele:\n%s", got)
	}
	if !strings.Contains(got, "pele.mount(document.getElementById('diagram'), source)") {
		t.Fatal("page does not call pele.mount")
	}
	if !strings.Contains(got, "a --&gt; b : GO") {
		t.Fatalf("diagram was not escaped into the page:\n%s", got)
	}
	if !strings.Contains(got, "<title>toggle - go-xstate v6</title>") {
		t.Fatal("page title does not name the machine")
	}
	// The source is text, never markup: a label with angle brackets must not
	// become an element.
	evil := page("x", "stateDiagram-v2\n    a --> b : <script>alert(1)</script>\n")
	if strings.Contains(evil, "<script>alert(1)</script>") {
		t.Fatal("a label was injected as markup")
	}
}

// JS: (Go-only) the handler serves the page at / and nothing else
func TestHandlerServesThePage(t *testing.T) {
	server := httptest.NewServer(handler("toggle", "stateDiagram-v2\n    [*] --> a\n"))
	defer server.Close()

	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	if ct := response.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content type = %q, want text/html", ct)
	}

	missing, err := http.Get(server.URL + "/nope")
	if err != nil {
		t.Fatal(err)
	}
	defer missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", missing.StatusCode)
	}
}

// JS: (Go-only) -dir serves an index and one page per machine, and nothing else
func TestServeDirListsEveryMachine(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"alpha", "beta"} {
		definition := `{"id":"` + name + `","initial":"a","states":{"a":{"on":{"GO":{"target":"b"}}},"b":{}}}`
		if err := os.WriteFile(filepath.Join(dir, name+".machine.json"), []byte(definition), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	handler, names, err := dirHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 {
		t.Fatalf("names = %v, want two", names)
	}
	server := httptest.NewServer(handler)
	defer server.Close()

	index := get(t, server.URL+"/")
	if !strings.Contains(index, `/m/alpha`) || !strings.Contains(index, `/m/beta`) {
		t.Fatalf("index does not link both machines:\n%s", index)
	}
	page := get(t, server.URL+"/m/alpha")
	if !strings.Contains(page, "pele.mount") || !strings.Contains(page, "s_alpha_a --&gt; s_alpha_b : GO") {
		t.Fatalf("machine page is wrong:\n%s", page)
	}
	if code := status(t, server.URL+"/m/missing"); code != http.StatusNotFound {
		t.Fatalf("missing machine status = %d, want 404", code)
	}
}

func get(t *testing.T, url string) string {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("%s: status %d", url, response.StatusCode)
	}
	return string(body)
}

func status(t *testing.T, url string) int {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	return response.StatusCode
}
