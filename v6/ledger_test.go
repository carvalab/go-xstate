package xstate_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The ledger is the port's accounting: one row per upstream test file, with its v6
// test count and where it went. This check fails when a row is missing, when a row
// claims a Go file that does not exist, or when the totals stop matching the pin.
const (
	pinnedTestFiles = 178
	pinnedTests     = 2680
	pinnedTypeLevel = 426
)

var statuses = map[string]bool{
	"":                          true, // todo
	"todo":                      true,
	"ported":                    true,
	"partly":                    true,
	"blocked":                   true,
	"out-of-scope":              true,
	"not-portable (type-level)": true,
}

func TestLedgerAccountsForEveryUpstreamTest(t *testing.T) {
	path := filepath.Join("..", "docs", "porting", "v6", "ledger.tsv")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) < 2 {
		t.Fatalf("ledger has no rows")
	}
	rows := lines[1:]
	if len(rows) != pinnedTestFiles {
		t.Fatalf("ledger has %d rows, the pin has %d test files", len(rows), pinnedTestFiles)
	}
	total, typeLevel := 0, 0
	for _, row := range rows {
		cols := strings.Split(row, "\t")
		for len(cols) < 6 {
			cols = append(cols, "")
		}
		count, err := strconv.Atoi(cols[2])
		if err != nil {
			t.Fatalf("row %q has no test count: %v", cols[0], err)
		}
		total += count
		status := cols[4]
		if !statuses[status] {
			t.Fatalf("row %q has status %q, which is not in the vocabulary", cols[0], status)
		}
		if status == "not-portable (type-level)" {
			typeLevel += count
		}
		if status == "ported" || status == "partly" {
			if cols[3] == "" {
				t.Fatalf("row %q is %s with no Go test file", cols[0], status)
			}
			if _, err := os.Stat(filepath.Join("..", cols[3])); err != nil {
				t.Fatalf("row %q names %q, which does not exist: %v", cols[0], cols[3], err)
			}
		}
	}
	if total != pinnedTests {
		t.Fatalf("ledger counts %d tests, the pin has %d", total, pinnedTests)
	}
	if typeLevel != pinnedTypeLevel {
		t.Fatalf("ledger counts %d type-level tests, the pin has %d", typeLevel, pinnedTypeLevel)
	}
}
