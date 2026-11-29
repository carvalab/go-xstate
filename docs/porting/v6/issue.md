# Port XState v6 to a new `xstate6` package

We maintain a Go port of XState 5.33.2, pinned at `38dcaff`. XState v6 is beta (6.0.0-beta.6, 2026-11-27), and
the API is settled enough to port: the package ships its own migration guide, a
stability manifest (303 public exports, 45 still experimental), and a data-only CLI
that produces traces from a machine definition.

I compared the two pins:

- `packages/core/src`: 72 to 98 files, 118 touched, +37.0k/−11.7k lines.
- Tests: 1,370 to 2,680. Of those, 426 are type-level and cannot exist in Go, so
  2,254 runtime tests to account for. 123 test files are new.
- Nine action creators, `assign`, `enqueueActions` and the `and/or/not` guards are
  gone. A transition function returns a context patch and queues effects through
  `enq`. That removes more code than it adds in a Go port.

The full plan is in `docs/porting/v6/plan.md` on the `docs/v6-port-plan` branch. It
has a file-by-file map, a 30-section classification, a ten-PR ladder, and a test
ledger. A small slice already runs: one fixture matches the v6 oracle trace, two more
record real differences with a skip reason (`xstate/v6_json_trace_test.go`).

One decision is yours. Do we add the port as `xstate6/` in this module now, and cut a
`/v6` module path when v6 is stable, or cut the `/v6` module path from the start? The
plan recommends the first, and v5 stays untouched either way.

Second question, smaller: is requiring Go 1.27 acceptable? It gives generic methods,
which turn `Select(actor, …)` and the typed `trigger` into methods, plus
`encoding/json/v2` with deterministic output for the JSON fixtures. I would land that
bump as its own PR.
