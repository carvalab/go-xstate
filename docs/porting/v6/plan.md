# XState v6 port plan

Status: rungs 1 to 3 of the ladder are in. Go 1.27 is the floor in both modules, and
`v6/` runs the machines below. The rest is planned, not written.

| Implemented in `v6/` | Proof |
| --- | --- |
| atomic, compound, parallel, final states; nested values | 5 translated `initial.test.ts` tests, 3 traces |
| v6 section 30 parallel region exits | `parallel` trace |
| `always` (eventless), settling at creation | `always` trace |
| `raise`, `emit`, `log`, `assign` actions; microstep loop | `raise` trace, effects test |
| done events (`xstate.done.state` with `matches.stateId`) | `done-event` trace |
| history states, shallow | `history` trace |
| multiple targets | `multi-target` trace |
| named guards from `Sources`, custom named actions | guard test |
| `Select` (1.27 generic method), single-use actors | select and lifecycle tests |
| persistence round trip | persist test |
| path exploration and SUT comparison (`§xstate/test` `testPaths`) | `Explore`, `CheckPaths`, 3 tests |
| property test with shrinking (`§xstate/test` `propertyTest`) | `Property`, 1 test |
| differential verify (codemod `baseline`/`verify`) | `TestDifferentialVerify`, 3 matched, 5 explained |
| pin marker and move tooling | `v6/version.go`, `scripts/v6-pin.sh` |
| async settlement contract and effect descriptors | 6 tests, plus `terminate` and `emit` traces |
| invoked logic and delayed transitions (`invoke`, `after`), a clock | 6 tests: timer fires on the clock, exit cancels it, done and error events, JSON forms |
| the ledger check | `TestLedgerAccountsForEveryUpstreamTest` fails on a missing row, a stale Go path, or a wrong total |
| conformance corpus | 15 machines, 95 event sequences, every step compared with the CLI by `TestCorpusConformance` |
| child actors: invoke a machine, `SendTo`, stop on exit, output to the parent | 4 tests |
| deep history and choice states (a `Choice` function, as v6 requires) | 3 tests |
| `xstate/fsm` subpath: `createFSM`, `initialState`, `transition` | `v6/fsm`, 5 tests |
| `snapshot.children` in step with the running children | 1 test |
| the v2 match turn running as a v6 machine (invoke, after, choice) | `examples/chessmatch/v2machine.go` and `badukmatch/v2machine.go`, 4 tests |
| API names audited against the beta | `docs/porting/v6/api-names.md`, 77 rows |
| behaviour audited against the beta, id rules fixed | `docs/porting/v6/parity.md`, 5 id tests |
| persistence refuses a snapshot with running children | 1 test, with the reason in the error |

Child actors run through the same effect queue as async logic: a machine named in
`Sources.Machines` is created on entry, its final output arrives as
`xstate.done.actor.<id>`, and leaving the invoking state stops it, so a late result
cannot move the parent. `Actor.Children` and `Actor.SendTo` are the host's view of
them.
| inspected graph equal to the CLI, Mermaid and DOT renderers, live inspection events | 10 recorded graphs, 4 renderer and observer tests |

Not written, and what carries each one:

| Feature | Why not yet |
| --- | --- |
| `spawn` from a context factory and cross-actor `sendTo` | a child is reachable by id from its parent only; there is no system registry |
| async logic as v6 states it | the Go port uses `Logic.Start`, which is the same idea without v6's descriptor fields |
| durable timers and `after` across restarts | `after` works with a clock; surviving a restart needs the persisted format |
| actor systems, cross-actor `sendTo` | rung 9; the addressing model has to land first |
| deep history | **in**: `history: "deep"` restores the configuration, proven by a test |
| `select`/`trigger` on the machine surface | `Actor.Select` is in; machine-level is cosmetic |
| v6 persisted format and versions | our format is `v6/1`; v6's has a schema and children |

Target: XState 6, tag `xstate@6.0.0-beta.6`, commit `fd16fbc` (2026-11-27).
Base: this repo at `main`, engine `xstate/`, pinned to XState 5.33.2 at `38dcaff`.

## 0. What was measured

Every number below comes from a command in the appendix. None is taken from the
migration guide.

| Measure | v5 pin `38dcaff` | v6 pin `fd16fbc` |
| --- | --- | --- |
| `packages/core/src` files | 72 | 98 (24 removed, 51 added, 118 touched) |
| `packages/core/src` churn | | +36,956 / −11,664 |
| `packages/core/test` files | 64 | 181 |
| `it()` / `test()` calls | 1,370 | 2,680 |
| Tests in type-level files | — | 426 of 2,680 (25 files) |
| **Runtime tests to account for** | 1,370 | **2,254** |
| New test files with no v5 twin | — | 123 (1,163 tests) |
| Public exports, core index | — | 309 public, 45 experimental, 13 internal |
| Public exports, subpaths | — | actors 46, graph 33, fsm 15, persist 4 |
| Exports across all packages | — | 272 experimental, of which 147 are `@xstate/test` |
| Go engine today | 47 impl files, 8,237 lines, 276 exported symbols, 1,529 tests | |

The oracle is `node bin/xstate.js simulate <machine.json> <events.json>`, shipped
inside the beta.6 tarball. It runs offline and returns a step-by-step trace. `validate`
works too. `replay` and `diff` were not tried.

## 1. Decision: where v6 lives

**v6 is its own module, `github.com/nguyenvanduocit/go-xstate/v6`, with package name
`xstate`. v5 keeps the root module, and the root module never imports v6.**

Call site: `xs6 "github.com/nguyenvanduocit/go-xstate/v6"`. The import path did not
change when the module split landed, because the directory was named `v6` from the
start.

| Option | Import path | Verdict |
| --- | --- | --- |
| module at `v6/` | `…/go-xstate/v6` | taken |
| package `v6/` inside the root module | same path, one module | what the port was built in; superseded |
| package named `xstate6` | `…/go-xstate/xstate6` | rejected: a package named after a version |
| v5 moved to `/v5` | `…/go-xstate/v5` | rejected |

Evidence, each tested rather than assumed:

- A cross-module `internal` import works when the importing module path sits inside
  the parent tree: `example.com/n/v6` imports `example.com/n/internal/helper`, and
  `go build` and `go test` both pass. So `v6/verify_test.go` keeps using
  `internal/v5json` without a copy.
- The house pattern already exists: `examples/go.mod` requires the root at `v0.0.0`
  with `replace github.com/nguyenvanduocit/go-xstate => ../`. `v6/go.mod` does the
  same.
- A module path without a major suffix cannot take a v5 tag: `go list` answers
  `require example.com/thing: version "v5.0.0" invalid: should be v0 or v1, not v5`.
  Moving v5 to `/v5` would break every importer for no functional gain, so v5 stays at
  the root and keeps publishing v0/v1.

What the split buys: independent versions, a name that matches the path, and v5's
eventual deletion is `rm -rf xstate`. What it costs, counted: one `go.mod` and
`go.sum`, one CI job in the matrix, and a `require` of the root module inside
`v6/go.mod` so that consumers see v5 in their module graph, though no v5 package is
compiled into a program that only imports `…/v6`.

What it does not buy: any simplification of the code. The lines and exported symbols
fall only where section 4 deletes machinery v6 removed, and that is measured there
(8,237 engine lines toward 6,000, 276 exported symbols toward 276 or fewer). A
version split is release engineering, and this plan does not count it as
simplification.

The invoked and delayed paths: `Logic.Start` runs on entry, its result becomes
`xstate.done.actor.<id>` (or `xstate.error.actor.<id>`), and `after` registers its
timer on the machine's goroutine, so a simulated clock can be advanced the moment a
state is entered without racing the effect goroutine. Both effects carry an owner
state, and leaving that state cancels them, which is why a timer cannot fire after
its state is gone.

Where the compatibility bits live: `v6/verify_test.go` and `v6/cmd/xstate6-verify`,
both inside the v6 module, because both need the v5 engine.

### Releasing

Two modules, two tag shapes. A module in a subdirectory needs the directory as a tag
prefix: "each tag name must be prefixed with the module subdirectory, followed by a
slash" (Go modules reference). A version must also match the path's major suffix.

| Module | Tag | Example |
| --- | --- | --- |
| root (v5) | `<version>`, v0 or v1 only | `v0.4.0`, `v1.0.0` |
| `v6/` | `v6/<version>`, v6 or later | `v6/v6.0.0-beta.1` |

```bash
git tag v6/v6.0.0-beta.1 && git push origin v6/v6.0.0-beta.1
go get github.com/nguyenvanduocit/go-xstate/v6@v6.0.0-beta.1
```

The three ways this fails, and what `go get` says:

- root tagged `v5.0.0`: `version "v5.0.0" invalid: should be v0 or v1, not v5`
  (reproduced with `go list` on a scratch module)
- `v6` tagged without the prefix, such as `v6.0.0-beta.1`: the version is not found
- `v6` tagged `v6/v1.0.0`: the version does not match the major suffix

A `go.work` at the repository root covers the three modules (`.`, `./v6`,
`./examples`). It is committed, with `go.work.sum`, and it is what lets one command
from the root reach every module:

```
go test ./... ./v6/... ./examples/...     # works with the workspace
go test ./v6/...                          # without it: "directory prefix v6 does
                                          # not contain main module or its selected
                                          # dependencies"
```

What it does not change: `./...` still means the root module only, so no existing
command changes meaning. Checked with `go list ./...` in a two-module workspace.
`GOFLAGS=-mod=readonly`, which CI sets, is accepted in workspace mode (checked with
`go build` and `go vet`).

Each module keeps its own `replace ../` line, so a module still builds and tests on
its own when the workspace file is absent. That redundancy is deliberate: the
workspace is a convenience for working in the repository, not a requirement for
consuming a module.

## 2. The 30 sections of the migration guide, classified

A port is not a translation of prose. Each section is one of: RUNTIME (Go must
change), TYPE-ONLY (does not exist in Go), PACKAGE (outside core), or PROCESS (JS
tooling).

| § | Section | Class | Note |
| --- | --- | --- | --- |
| 1 | Inline functions replace action creators | RUNTIME | deletes `Assign`, `EnqueueActions`, 9 action creators |
| 2 | Guards | RUNTIME | `and`/`or`/`not` deleted; guard is a ref or a function |
| 3 | `schemas` replace `types` | TYPE-ONLY | no Go equivalent needed |
| 4 | `setup()` and providing sources | RUNTIME | sources map, addresses |
| 5 | State input | RUNTIME | the oracle emits `snapshot.stateInputs` |
| 6 | Typed `actor.trigger` | RUNTIME | becomes a 1.27 generic method |
| 7 | `fromPromise` → `createAsyncLogic` | RUNTIME | merges 5 actor files |
| 8 | `createStepLogic` | RUNTIME | replaces `fromTransition` |
| 9 | `enq.listen` / `enq.subscribeTo` | RUNTIME | new enq members |
| 10 | `interpret` removed | TYPE-ONLY | Go never had the alias |
| 11 | `invoke.src` resolves logic directly | RUNTIME | |
| 12 | Internal events | RUNTIME | naming and ordering |
| 13 | Choice states | RUNTIME | |
| 14 | State and async timeouts | RUNTIME | replaces `after` semantics partly |
| 15 | `always` function form | RUNTIME | |
| 16 | Removed top-level exports | RUNTIME | API surface |
| 17 | Removed packages (`@xstate/immer`, `@xstate/inspect`) | PACKAGE | out of scope |
| 18 | Framework bindings | PACKAGE | out of scope, as today |
| 19 | `assertEvent` | RUNTIME | small, `assert.go` exists |
| 20 | Persistence, versioning, durable timers | RUNTIME | new format + schema |
| 21 | Machine as data | RUNTIME | the slice proves this gap |
| 22 | `actor.select` | RUNTIME | 1.27 generic method |
| 23 | Route states | RUNTIME | `route.go` exists |
| 24 | Actor registry | RUNTIME | `system.go` |
| 25 | Actor ownership | RUNTIME | `system.go`, `sync.go` |
| 26 | Missing send targets, error precedence | RUNTIME | `xstateError.ts` is new |
| 27 | Codemod, side-by-side installs | PROCESS | informs §1 above |
| 28 | Leftover v5 keys | RUNTIME | must warn or reject |
| 29 | Names changed during prereleases | PROCESS | read, do not port |
| 30 | Runtime behavior changes | RUNTIME | 11 items, each needs a test |

Totals: 24 RUNTIME, 2 TYPE-ONLY, 2 PACKAGE, 2 PROCESS.

Known gaps at the pin, from the shipped docs:

- `serialization.md:100`: state `input`, `enq.listen`/`enq.subscribeTo`, and `choice`
  functions have no JSON representation, so a machine that uses them cannot round-trip.
- `fsm.md:197`: the `xstate/fsm` subpath has a narrower guard API than the full engine.
- Everything in `@xstate/test` (147 exports), `xstate/durable` (13), `xstate/validation`
  (10), and `@xstate/effect` (55) is marked experimental, with no public export.
- The shipped CLI is data-only: it validates and simulates definitions, and it executes
  no effects. `@code` expressions need an evaluator, so the CLI cannot run them either.

What each gap means here. The JSON gaps limit the oracle and the port in the same way:
a machine that uses them cannot be traced, so it is out of scope for a trace comparison,
not broken. The narrower `xstate/fsm` surface is a subpath this repo has not ported, and
it is small enough (15 public exports) to be its own rung. The experimental marks say
which parts of the pin can change, which is why every claim here names a commit.

Beta.6 adds one runtime concept the guide does not cover yet: `reject`. It is part of
the transition arguments (`stateUtils.ts` passes `reject` next to `context`, `event`,
and `input`), a transition function returns `{ reject: [event, ...] }`, and a rejecting
transition counts as handled, changes no state, and may not enqueue effects. New in the
pin: `rejections.ts`, `test/rejections.test.ts` (21 tests),
`test/systemOnRejectedEvent.test.ts` (5 tests). Size M. It belongs with the
inline-function work, not with persistence.

## 3. Go file map and verdicts

Upstream v6 files are from `git ls-tree fd16fbc packages/core/src`.

The row-by-row map is `docs/porting/v6/file-map.tsv`: 125 rows, 98 files that exist at
the pin and 27 that v6 removed, covering all 118 touched files. Verdicts: 33 keep, 25
rewrite, 38 new, 14 delete, 10 package, 5 drop. That is 38 new Go files, of which 12
are tests, and 14 deletions to plan for. The table below groups them by role; the TSV
has one line per upstream file for the reviewer who wants the detail.

| Go files (today) | v6 upstream | Verdict |
| --- | --- | --- |
| `config.go`, `event.go` | `types.ts`, `types.v6.ts`, `eventTypes.ts`, `schema.types.ts` | rewrite: events become a map keyed by type (§16) |
| `machine.go`, `statenode.go`, `definition.go`, `setup.go` | `createMachine.ts`, `StateMachine.ts`, `StateNode.ts`, `setup.ts`, `machineSchemas.ts` | rewrite |
| `transition_config.go`, `route.go` | `transition.ts`, `transitionActions.ts`, `transitionSelection.ts` | rewrite |
| `machine_logic.go` | `StateMachine.ts`, `actors/logic.ts` | rewrite |
| `macrostep.go`, `microstep.go` | `stateUtils.ts`, `effectDescriptor.ts`, `actorScope.ts` | keep, change region exits (§30) |
| `transition_select.go`, `transition_domain.go`, `state_entry.go` | `transitionSelection.ts`, `stateUtils.ts` | rewrite selection |
| `statevalue.go`, `snapshot.go` | `State.ts`, `legacySnapshot.ts`, `snapshotActorRef.ts` | keep |
| `action.go`, `action_exec.go`, `spawn.go`, `guard.go` | `transitionActions.ts`, `actors/*`, `guards.ts` (deleted) | delete and rebuild: the largest removal |
| `actor.go`, `actor_options.go`, `mailbox.go`, `observer.go` | `createActor.ts`, `Mailbox.ts` | keep, add `select` and `trigger` |
| `system.go`, `scheduler.go`, `sync.go` | `system.ts`, `systemTransition.ts`, `actorScope.ts`, `timerClock.ts` | rewrite ownership and registry (§24, §25) |
| `logic.go`, `promise_actor.go`, `callback_actor.go`, `observable_actor.go`, `transition_actor.go` | `actors/logic.ts`, `actors/promise.ts`, `actors/callback.ts`, `actors/observable.ts`, `actors/listener.ts`, `actors/subscription.ts`, `actors/attached.ts` | merge 5 files into 2 |
| `transition.go`, `promise.go`, `wait.go` | `transition.ts`, `toPromise.ts`, `waitFor.ts` | keep |
| `clock.go`, `inspect.go`, `select.go`, `assert.go`, `map.go` | `SimulatedClock.ts`, `inspection.ts`, `inspectionAmbient.ts`, `assert.ts`, `mapState.ts`, `memo.ts` | keep, `select` becomes a method |
| `persist.go`, `json.go`, `machine.schema.json` | `persistedSnapshotFormat.ts`, `persistedSnapshot.schema.json`, `persistedSnapshotValidation.ts`, `machineFromJSON.ts`, `serialize.ts`, `machineVersions.ts`, `machine.schema.json` | rewrite: the largest new surface |
| — | `rejections.ts`, `delay.ts`, `timerKey.ts`, `durable/index.ts`, `hotSwap.ts`, `remoteActorRef.ts`, `fsm.ts`, `fsm/index.ts`, `validation.ts`, `persist/index.ts`, `systemLogicMetadata.ts`, `xstateError.ts`, `devDiagnostics.ts`, `IndexedHeap.ts` | new files, in this order |

`graph/` in this repo maps to `packages/core/src/graph/*` at the v6 pin, not to the
`@xstate/graph` package. v6 moved traversal in and added `diagnostics` and
`traversal-regressions` tests.

## 4. Simplification: what v6 lets us delete

The port got big because v5 needed machinery that v6 does not. Each row is a
deletion in `v6/`, not a rewrite. No compatibility shims.

| Today in `xstate/` | v6 replacement | Result |
| --- | --- | --- |
| `Assign` (`action.go:166`), `AssignArgs`, assign exec | a transition or entry function returns a context patch | remove |
| `EnqueueActions` (`action.go:630`), `EnqueueArgs` | an `enq` value passed to the function | remove |
| 9 action creators: raise, sendTo, sendParent, forwardTo, emit, log, cancel, spawnChild, stopChild | `enq.Raise`, `enq.SendTo`, `enq.Emit`, `enq.Log`, `enq.Cancel`, `enq.Spawn`, `enq.Stop` | 9 constructors and their exec branches become one struct |
| `and`, `or`, `not` (`guard.go`) | plain Go closures returning bool | remove |
| `stateIn` helper | `snapshot.Matches`, which already exists | remove the helper, keep the test |
| `FromPromise`, `FromCallback`, `FromObservable`, `TransitionActorLogic` | `createAsyncLogic`, `createCallbackLogic`, `createObservableLogic`, `createStepLogic` | 5 files to 2 |
| `Select[S,T](actor, …)` (`select.go:22`), `WaitFor` (`wait.go:18`), `ToPromise` (`promise.go:59`), `Await` (`await.go:13`), `As` (`actor.go:642`) | methods, with Go 1.27 generic methods | 5 package-level names become methods |
| JSON serialized-action vocabulary (none today) | one `@xstate.*` decoder shared by `machineFromJSON` and persistence | one path instead of two later |

Rules for the new package, so it stays simple:

1. Delete before adding. A v5 name that v6 does not have must not appear in `v6/`,
   even as an alias.
2. One representation per concept: a context change is a returned patch, never an action.
3. The engine keeps its non-generic internal path. `StateNode` stays non-generic and
   `anyMachineSnapshot` stays; 1.27 helps the public surface only, because a generic
   method cannot implement an interface method (verified, appendix).
4. Every deletion keeps its test. A test moves to the v6 file that covers the same
   subject; it is not dropped, and the ledger row says where it went.

Targets to check at the end of the ladder, from the same commands:

- Engine lines: 8,237 today, target 6,000 or less.
- Exported symbols in the engine: 276 today, target no more than 276.
- No file over 1,000 lines.

## 5. Go 1.27

The maintainer accepted the bump. Order: land the bump first, alone, so nothing else
is entangled with it.

Load-bearing, each verified with the local toolchain (`go1.27.4`):

| Feature | Use | Where |
| --- | --- | --- |
| Generic methods | `actor.Select[T](selector, equal…)`, `actor.Trigger[E](event)`, `store.Select[T]` | `actor.go`, `store/store.go:628` |
| Generalized function type inference | `Assign`, `ActionFunc`, `GuardFunc`, `NewExpr` call sites and translated tests lose explicit type arguments | `action.go`, `guard.go` |
| `goroutineleak` profile (GA) | one helper for the cross-root `SendTo` hazard in `ARCHITECTURE.md` | tests only |
| `encoding/json/v2` + `jsontext` | `json.Deterministic(true)` for fixture output, strict duplicate-name rejection, token-level parse for the machine JSON decoder | `json.go`, `persist.go`, `v6_json_trace_test.go` |
| vet `%w` on pointer-to-error, gofmt | already clean on this tree | CI |

Limits that stay:

- A generic method cannot satisfy `interface{ M(int) int }`. Verified. So
  `TypedActorLogic[S]` and `logicImpl` keep the non-generic path.
- No interface method may declare type parameters. Verified.
- Do not use the new `uuid` package for actor ids. v6 ids are deterministic counters
  (`worker:0`, `x:0`), and the oracle traces compare them.

## 5b. Evaluator: goja (already here), yaegi v2 (no)

This repo already depends on `github.com/dop251/goja`
(`v0.0.0-20261004200024-481fdb442bb4`), used in `scxml/ecmascript.go` for the SCXML
ECMAScript datamodel. yaegi is not a dependency anywhere. Question: does the v6
port need yaegi v2?

What v6 needs. `machineFromJSON(json, { evaluators })` revives inline functions
(`{ "@code": "...", "@lang": "ts" }`) through an evaluator keyed by language. There
is no silent fallback (`machineFromJSON.ts` at `fd16fbc`):

- no `@lang` and no `expressionLanguage`: `Missing @exprLang for expression at <path>` (line 331)
- `@lang` without a matching evaluator: `Missing evaluator for @lang 'ts' at <path>` (line 337)

So a machine with no `@code` revives with no evaluator at all, which is the path the
three slice fixtures take. A machine that carries `@code` needs one, and its language
is TypeScript by default.

What goja does, measured with the version this repo already pins:

| `@code` shape | Result |
| --- | --- |
| `({context}) => ({ context: { count: context.count + 1 } })` | runs, `count` 41 to 42 |
| `(args, enq) => args.event.type === 'INC' ? { context: … } : undefined` | runs |
| `(args, enq) => { enq.log('hi'); enq.raise({type:'NEXT'}) }` | runs when `enq` is a `map[string]any` of Go funcs |
| `(args: any) => ({ context: {} })` | SyntaxError, line 1 col 7 |
| `(args) => ({ context: {} as Record<string, number> })` | SyntaxError, line 1 col 27 |

Decision:

1. Data-only machines revive with no evaluator. That is the default and the common
   case; it is what `machineFromJSON` does upstream too.
2. The `ts` evaluator, when a host asks for one, is goja. It runs the JS-compatible
   subset of TypeScript. It is documented as a subset, and a type annotation fails
   with the language, line, and column. We do not claim to parse TypeScript.
3. The `enq` object exposed to `@code` is a `map[string]any` of Go funcs, so a JS
   `enq.log(…)` calls back into the engine. Verified above.
4. Honoring `@code` means executing code that came from a JSON file. It stays off
   unless the caller registers an evaluator, and the package doc says so.

Why not yaegi v2:

- It is a Go interpreter. It cannot evaluate the JS or TS in `@code` at all, so it
  does not solve the one problem v6 creates.
- Its only use would be an invented `@lang: "go"`, which upstream does not emit, plus
  a second interpreter, about 0.9 MB of embedded standard-library types per platform,
  and 110 ms for the first load in a process (the project's own numbers).
- It is not a security sandbox: the announcement says a plugin written to harm the
  host can still do it. Restricted mode removes `os/exec`, `plugin`, and
  `net/http/cgi`, which is narrower than what an evaluator needs to be safe.
- It is brand new: v2.0.0 and v2.0.1 were published 2026-11-27, the day this was
  checked. The module path is `github.com/traefik/yaegi/v2`, separate from v1's
  `github.com/traefik/yaegi`, and the API changed with it (`vm.Load`, `vm.NewSession`,
  `host.Load`; there is no `interp` package any more).

Revisit only if a user asks to carry Go source in a machine definition, and as its own
proposal with its own security review.

### The other candidate: ekuma

`github.com/hajimehoshi/ekuma` is a pure-Go JavaScript engine: ES2026, 99.99% of
test262 (53,791 of 53,795), `syscall/js`-style API, 0BSD. Measured here against the
goja version this module pins, on the `@code` workload (go 1.27.4, call = run
`({context}) => ({context:{count:context.count+1}})`, then read `context.count`):

| Measure | goja (pinned) | ekuma v0.2.0 |
| --- | --- | --- |
| call, parse once, pre-built arguments object, 100k calls | 964 ns | 635 ns |
| call with a fresh Go map each time, 200k calls | 2,372 ns | 1,841 ns |
| parse only, reused VM | 6.1 µs | 5.3 µs |
| cold start: new VM, parse, first call | 10.1 µs | 263.7 µs |
| 8 shapes we need (arrow patch, ternary, `enq`, `?.`, `??`, template, spread, class field) | 8/8 | 8/8 |
| TypeScript annotation, `as` cast | SyntaxError | SyntaxError |

Its own suite reports goja as 8.6 to 9.3 times slower. On our workload the gap is 1.5
times, because crossing the boundary with a fresh Go value dominates both engines,
and it inverts on cold start, where goja is 26 times faster. Nothing here needs an
ES2026 feature: the eight shapes run on the pinned goja.

Cost to switch, counted in this tree: `scxml/ecmascript.go` is the only file that
imports goja (200 lines, 16 references), it backs 6 call sites in `scxml.go`
(`js.eval` 4, `js.evalData` 1, `js.test` 1), and 5 methods would take a
`context.Context`, because every ekuma operation takes one. The public
`scxml.ToMachine(xml string)` has no context, so the swap either breaks it or adds
`ToMachineContext`. The v6 evaluator does not exist yet, so choosing later costs
nothing.

Decision: keep goja, and put the evaluator behind a small `Evaluator` interface so
ekuma can be a second implementation without touching the engine. Revisit when ekuma
leaves its unstable API (v0.2.0 is two weeks old and documents the API as unstable),
or when a machine needs a language feature the pinned goja lacks. None of the eight
shapes does today.

The benchmark harness is not committed: it needs ekuma as a dependency, and adding
one to prove it is not needed would be the same mistake the numbers warn about. It
takes about 90 lines and the four measurements above to rebuild.

## 5c. Async settlement: the rule, decided before async logic lands

The v5 engine carries the flake this rule removes. In `examples/fetch` a promise
stub that returns at once settled before the snapshot taken right after `Send`,
so a full run produced `failure` where the JavaScript recording had `loading`.
v5 handles it with `asyncTracker`, which waits about one millisecond to approximate
the JavaScript microtask order, and that window is lost on a loaded machine. Its
`friends` example avoids the race only by making its save take a real second,
which is why those tests are slow.

The v6 port writes the rule down first, in `v6/effect.go`:

- a transition never waits for an effect;
- an effect's completion is an event;
- the event is delivered by a call that waits for it, `Settle` or `WaitFor`, and
  never inside the call that started the effect;
- `GetSnapshot` never delivers anything, so a snapshot cannot change under a
  reader.

What it buys: the snapshot right after `Send` is deterministic by construction, so
a JavaScript trace replays with no race and no sleep. A test that wants the
JavaScript shape writes send, settle, read. What it costs: a host that only calls
`Send` sees a completion one call later, which is what a JavaScript host sees too,
because its microtask runs before the next macrotask.

Six tests hold it (`v6/effect_test.go`): 2,000 immediate completions that never
reach a snapshot inside `Send`; `Settle` delivering in order; `WaitFor` on a slow
effect; a failure arriving as an `xstate.error` event; and a context that ends a
wait with `ErrSettled` instead of hanging.

For rung 6, the same rule carries the rest:

| Piece | Uses |
| --- | --- |
| `createAsyncLogic` | the logic's `run` is the effect |
| `invoke` | start on entry, cancel on exit through the effect's context |
| delays and `after` | an effect that waits on the clock, never on wall time |
| tests | no sleep: `Settle`, or a simulated clock that the effect waits on |

Effect *descriptors* are in. `Effect.Describe` produces the shape v6's
`ExecutableEffectDescriptor` uses, `{"type": …, "kind": …}` plus `params` and `event`
when present, and two new fixtures prove it against the CLI: `terminate` reaches a
top-level final state, which v6 reports as `{"type":"@xstate.terminate","kind":"builtin"}`,
and `emit` reports `{"type":"PING","kind":"emit","params":{"n":1},"event":{…}}`.
Both match. The trace comparison now covers effects as well as value, context, and
status, over 10 fixtures.

What a snapshot carries: only the effects of the step that produced it, so the trace
reads one step at a time. The actor starts each effect once, even though the
descriptor stays on the snapshot.

Async effects cannot be checked against the CLI, and that is a property of the
tool, not a gap we can close: a data-only machine with an `invoke` is refused with
`Missing actor source "work"`, so the simulator never lists a start or stop effect
for actor logic. What it can check, and did, is the shape. v6's
`describeExecutableEffect` gives a custom effect `{kind: 'action', type, params}`,
and `Async` produces exactly that, so the vocabulary is v6's even though the
payload is ours.

Two serializers, not one, and v6 ships both on purpose:

| Serializer | Where | Emit effect | Terminate effect | Custom effect |
| --- | --- | --- | --- | --- |
| `effectView`, the CLI's trace view | `bin/agent.js:81` | `{type, kind, params, event}` | `{type, kind}` | `{type, kind}` |
| `describeExecutableEffect`, for hosts | `effectDescriptor.ts:134` | `{kind, type, source, event}` | `{kind, type}` | `{kind, type, params}` |

The first is what the fixtures hold, so `Effect.Describe` follows it. The second is
the durable shape a host journals, and `Async` follows its `action` case because a
host effect never appears in a trace. These are not two answers to one question;
they are two outputs for two consumers, and the file and line for each is written
here so a reader can check both.

What invoke will have to match, when rung 6 lands, is `{kind: 'builtin', type,
source?, actor?, id?, input?}` for `@xstate.start`, `@xstate.stop`, `@xstate.spawn`,
`@xstate.raise`, and `@xstate.cancel`.

No trace can confirm those, and that is structural, not an oversight: the CLI calls
`core.machineFromJSON(definition)` with no sources (`bin/agent.js:57`), so an
`invoke` is refused with `Missing actor source "<src>"` (`dist/xstate.cjs.js:699`)
before any snapshot exists.

So the risk is handled where it can be, at the pin move. `scripts/v6-pin.sh` now
diffs the descriptor vocabulary of `effectDescriptor.ts` between the old and the new
commit and prints either `unchanged` or the added and removed `@xstate.*` names and
kinds:

```
effect descriptor vocabulary (effectDescriptor.ts):
  unchanged                    # beta.5 -> beta.6, checked
```

A rename shows up as a diff line with a one-line instruction to copy the new field
into `v6/effect.go`, which is the earliest automatic signal possible. It was tested
by simulating a rename: `@xstate.terminate` to `@xstate.halt` produces a visible
diff. What remains unverifiable is the *shape* of those descriptors, which only a
human comparing against the pinned source can confirm.

## 5d. Visualization: the graph is the contract, not the picture

What exists at the pin, checked rather than assumed:

| Option | Consumes | Live or static | Note |
| --- | --- | --- | --- |
| `xstate inspect` | a machine definition | static JSON | ships in the CLI: nodes, edges, labels, `analysis` |
| Stately viewer (`@statelyai/sdk/inspect` 0.53.1) | `@xstate.actor` and `@xstate.transition` | live | relay `wss://sky.stately.ai`, no key, viewer URL; protocol is internal |
| Mermaid `stateDiagram-v2` | text | static | renders on GitHub and in docs, no binary |
| Graphviz DOT | text | static | `dot -Tsvg` |
| `state-machine-cat` 15 | smcat, JSON, or SCXML | static | exports svg, dot, png, pdf |
| `@statelyai/inspect` 0.7.2 | v5 events | live | legacy, not used |

Decisions: the graph is checked first, then drawn; our graph equals the CLI's;
Mermaid first, DOT from the same data to prove the renderer is swappable; live
events are emitted but the relay is deferred.

What is in:

- `Machine.Inspect` returns the CLI's graph shape, including the rule that a
  transition carrying actions is a function whose destination cannot be resolved
  statically: it gets no edge and one `dynamic-target` diagnostic, bubbled up to
  its parents. `TestInspectGraph` compares all 10 fixtures with the recorded
  `xstate inspect` output.
- `Mermaid` and `DOT` are pure functions of that graph. `docs/porting/v6/diagrams/`
  holds the Mermaid for `toggle` and `parallel`, and a test fails when the engine
  and the committed diagram disagree.
- `v6-viz -serve -dir <fixtures>` serves an index and one page per
  `*.machine.json`, so every fixture is checked in one pass: all 10 render, no
  errors, labels and viewBox from Pele itself. `counter` and `emit` come out as a
  single state with no edge, which is correct: their transitions carry actions, so
  the CLI reports them as unresolved and the graph has no edge to draw.
- `v6-viz -machine m.json -format json|mermaid|dot`, and `-serve`, which opens a page
  that draws the diagram with [Pele](https://github.com/obsidianmd/pele) (`pele@latest`
  from jsDelivr, MIT, no runtime dependencies, all Mermaid 12.1 diagram types). The
  page embeds the Mermaid text and calls `pele.mount`; nothing from Pele enters
  `go.mod`.
- `-serve` uses `@latest` on purpose: the newest renderer draws the diagram, so the
  page cannot lag. The trade is stated at the constant: a Pele release can change a
  diagram with no commit here, and CI cannot see it. Swap the suffix for a version if
  that ever bites, or render the SVG through `pele-go` (MIT, byte-identical port).
- `Actor.Observe(sink)` emits the two documented event types, `@xstate.actor` once
  and `@xstate.transition` per send, including a send nothing handled. `Sink` is
  the seam a relay client implements; a panicking sink cannot stop the actor.

Two fields cannot match the CLI, both because Go maps do not keep JSON key order
while the CLI does: sibling order inside `children`, and `transitionId`, whose
index counts a node's transitions in declaration order. The test sorts siblings and
drops `transitionId`, and says so. Fixing it properly needs an ordered JSON parser
for `states` and `on`, which is a separate change.

All 10 fixtures were compared with the official Stately inspector, using
`scripts/v6-stately.mjs`, which reads the pin from `v6/version.go`, starts one actor
per fixture with `@statelyai/sdk`, and prints a viewer URL for each. Results:

| Fixture | Stately shows | Ours | Verdict |
| --- | --- | --- | --- |
| toggle, always, done-event, history, multi-target, terminate | nested where nested, label per event | same structure | agrees |
| parallel | `p` with nested `phase` and `mode` | nested after the fix | agrees |
| counter, emit, raise | the action-bearing transition (`INC`, `GO`, `SEND`) with its effect inside | was a box with no edge | **fixed**: drawn as `EVENT (dynamic)`, dotted in DOT |
| raise (internal) | `SEND` on the state | self edge `SEND (dynamic)` | agrees |

What the page shows, checked against the official Stately inspector for the same
definitions:

- **Parallel states are nested.** An earlier version of this section said Mermaid has
  no parallel composition. That was wrong: `stateDiagram-v2` supports composite states
  and concurrency with `--`. The first renderer flattened the machine, which was our
  defect, not a limit. It now emits the root and every compound state as a block,
  separates parallel regions with `--`, and draws each region's entry arrow. Mermaid
  rejects an edge from a block to its own descendant, so all edges are declared at the
  top level.
- **A transition carrying actions has no static edge.** The graph is the CLI's, and the
  diagram now also shows the transition itself, marked `(dynamic)`, because the machine
  has it and the official inspector draws it. The graph is unchanged: `counter` and `emit` record `edges: []` with `transitionTargetsComplete:
  false` and a `dynamic-target` diagnostic. The official Stately inspector, which runs
  the machine instead of analysing it, draws that transition: for `counter` it shows an
  `INC` box holding `@xstate.assign` with an arrow into `on`. So the picture is honest
  about what static analysis cannot know, and it is more conservative than the machine.
  Reporting that difference upstream is a separate task.

Deferred, with the reason recorded: the relay. `@statelyai/sdk` speaks an internal
protocol over `wss://sky.stately.ai`; adopting it before it is documented would
make a beta SDK the source of truth for a viewer. `Actor.Observe` is where it plugs
in when that changes.

## 6. The vertical slice, and what it proved

`xstate/v6_json_trace_test.go` plus `xstate/testdata/v6/`. Three machines, three
recorded oracle traces, one Go test:

```
go test -run '^TestV6JSONTrace$' -v ./xstate
--- PASS: TestV6JSONTrace/toggle
--- SKIP: TestV6JSONTrace/parallel
--- SKIP: TestV6JSONTrace/counter
ok  github.com/nguyenvanduocit/go-xstate/xstate
```

- `toggle` passes. The same machine definition JSON, the same events, produce the
  same trace in the v6 oracle and in this engine. The harness works. The three traces
  were re-recorded with the beta.6 CLI and are identical to the beta.5 ones, so the
  pin move changes no expected value.
- `parallel` skips with a real difference, §30:
  `got step 2: value={"mode":"new","phase":"archive"}`, `want {"mode":"edit","phase":"archive"}`.
  v5 reset the untargeted region; v6 does not. This is the first behavior the port
  must change, and now it has a test.
- `counter` skips because `json.go` has no serialized-action vocabulary:
  `@xstate.assign` stays an unresolved `ActionRef`, so `count` stays 0 where v6 gives 5.

The test carries a `v5JSONShape` adapter, about 30 lines, that rewrites the v6
authoring JSON into the shape `json.go` reads today (array transitions, array
targets). That adapter is the size of the JSON gap. Delete it when `json.go` learns
the v6 shape; the skip in `counter` is the check that says when.

## 7. PR ladder

Each PR is small, green, and reviewable alone. Sizes are changed lines.

| # | PR | Proves it | Size |
| --- | --- | --- | --- |
| 1 | `chore: require Go 1.27` (go.mod, CI matrix, README badge) | CI green on 1.27 | 10 |
| 2 | `feat(xstate6): machine and actor skeleton, atomic and compound states` | the `toggle` trace fixture passes against `v6` | 350 |
| 3 | `test(porting): v6 test ledger and its check` | CI fails on an upstream test with no row | 120 |
| 4 | `feat(xstate6): parallel and history region exits (v6 §30)` | the `parallel` fixture stops skipping | 400 |
| 5 | `feat(xstate6): inline transition and entry functions, enq, reject` | §1 tests translated, `Assign` absent, `reject` in the transition args | 400 |
| 6 | `feat(xstate6): async and step logic` | §7, §8 suites translated | 400 |
| 7 | `feat(xstate6): machine as data, v6 vocabulary` | the `counter` fixture stops skipping; data-only path needs no evaluator | 400 |
| 7b | `feat(xstate6): optional ts evaluator on goja` | the two SyntaxError cases fail with language, line, column | 250 |
| 8 | `feat(xstate6): persisted snapshot format and versions` | §20 suites translated | 300 |
| 9 | `feat(xstate6): select, trigger, generic methods` | §6, §22 suites translated | 200 |
| 10 | `feat(xstate6): durable timers, hot swap, route states` | §14, §19, §23, §25 suites translated | 400 |
| 11 | `feat(xstate6): path-based conformance runner` | **in**: `Explore`, `CheckPaths` | done |
| 12 | `feat(xstate6): property test with shrinking` | **in**: `Property`, shrinks to a minimal sequence | done |
| 13 | `feat(v6): differential verify as a command` | **in**: `v6/cmd/xstate6-verify`, exit 0 match / 2 differ / 3 cannot load | done |

Two rules for the ladder: no PR touches `xstate/`, and no PR raises the
compatibility claim without a ledger row.

Honest risk: PRs 4 to 7 may each need splitting by upstream test subject. Expect 12
to 15 PRs, not 10.

## 8. Ledger

`docs/porting/v6/ledger.tsv`, one row per upstream test file: 178 rows, the v5 test
count for the same file, the v6 count, the Go test file that covers it, a status, and
a reason.

Vocabulary for status: `ported`, `partly`, `not-portable` (type-level), `out-of-scope`
(framework, package), `blocked` (needs a design decision), `todo`.

Counts today: 2,254 runtime tests, 426 in type-level files. 123 files are new in v6,
which means the v6 suite is mostly greenfield, not a rewrite: 1,163 tests have no v5
twin.

The check: a Go test that reads the ledger and the pinned file list, and fails when an
upstream test file has no row, when a row says `ported` and the named Go test file does
not exist, or when the totals in the file disagree with the pinned counts. The pinned
counts live in the test as constants with the commit hash.

## 8b. The two packages beside core

Both ship for v6: `@xstate/test` 2.0.0-beta.4 (peer `xstate@beta`) and `@xstate/codemod`
0.1.0-beta.3 (dependencies `xstate` and `xstate5`). They answer different questions, and
only one of them translates to Go as it is.

### `@xstate/test`

`testPaths()` walks the machine graph and runs every path against a system under test.
`propertyTest()` generates random sequences with fast-check and shrinks a failure to a
minimal counterexample. Both return a coverage object and throw the same
`ModelTestFailureError`. Adapters exist for vitest and playwright. 147 exports, all
experimental.

| Piece | Go form | Effort |
| --- | --- | --- |
| `testPaths()` | walk the state graph (the `graph/` package already does this for v5), run each path against a `func(Event)` SUT, compare `value` and `context` | M, about 300 lines |
| coverage | a struct with the states and transitions a run reached, plus a threshold assertion | S |
| `propertyTest()` and shrinking | `math/rand` with a fixed seed, then shrink by deleting events while the failure holds | M, about 250 lines |
| vitest and playwright adapters | not ported: Go has `testing`, and playwright drives a browser | none |

Why port it: the port's own conformance needs it. 2,254 runtime tests are the floor, and
path walking finds sequences nobody wrote a test for.

### The codemod

Two halves. `migrate` rewrites v5 TypeScript source with ts-morph, which has no Go
equivalent worth writing. `baseline` records a v5 behavior trace, `verify` replays it
against the migrated module and reports every difference. That half is this port's
missing verification piece, and it is now in: `v6/verify_test.go` runs the same
definition on `xstate/` and `v6/` and fails on any difference that is not in a
recorded list. Today it reports 3 fixtures matching, 5 differing for a recorded reason,
0 unexplained.

A `migrate` for Go (v5 calls to v6 calls, through `go/ast`) is a product decision, not a
port task. It pays off only when v6 is stable and users have v5 code to move.

### The conformance corpus

Hand-translating 178 upstream test files is the long pole, so the broad check is a
corpus instead: definitions in `xstate/testdata/v6/corpus`, traces recorded by
`scripts/v6-corpus-record.sh` for every single event, up to twelve pairs, one longer
walk, and the initial state alone. `TestCorpusConformance` replays them and compares
value, context, status and effects at every step: 15 machines, 95 sequences.

What the corpus covers today: compound and self transitions, internal actions,
parallel regions with a cross-region target, shallow and deep history, done events
through `xstate.done.state`, multiple targets, an always chain, a raise chain, emit
effects, three-level nesting, a top-level final state, and an atomic machine.

Where it stops: a data-only definition cannot carry a guard, an action function, a
choice function or an invoked source, so those paths are covered by Go tests rather
than by traces. That gap is v6's own: it refuses the same definitions.

Adding a machine to the corpus is the cheap way to widen coverage, and a pin move
re-records every file through `scripts/v6-pin.sh --record`.

## 9. Risks

1. **Beta churn.** 45 experimental exports and 6 betas so far. A port landed today
   moves again. Mitigation: the pin is explicit, the ledger is per pin, and the
   upgrade is a new pin plus a ledger diff.
2. **Parallel region change (§30).** Silent behavior change for existing v5 users of
   the pattern in the slice. The v6 port will differ from `xstate/` on the same
   machine. Document it in the package doc, not only in a test.
3. **Actor ids and single use (§30).** Code keyed by ids or restarting actors breaks.
   The oracle traces already carry the ids, so the fixtures catch drift.
4. **Persisted format.** Old snapshots will not load. The version field and
   `machineVersions.ts` exist for that; the port needs a rejection path with a clear
   error, not a silent reset.
5. **Size.** 2,254 runtime tests is more than 1.5 times the current port. The ladder
   may take months. The ledger is how a reviewer sees progress without reading code.
6. **Go 1.27 floor.** Dropping 1.26 support is a real cost for downstream users. Land
   it alone, with a release note.
7. **Evaluator.** `@code` is arbitrary code from a file. A host that enables the `ts`
   evaluator turns a machine definition into code execution. It must stay opt-in, and
   the `ts` subset must be stated where users read it, not only in a test. The engine
   behind the interface can change later; keeping it behind an interface is what makes
   the goja/ekuma choice reversible.

## 10. Order

1. Open the issue from `docs/porting/v6/issue.md`. One question: package `v6` in
   this module, or a `/v6` module.
2. While waiting: PR 1 (Go 1.27) and PR 3 (ledger and its check), both safe either way.
3. PR 2, then 4, the slice machines promoted into `v6`.
4. Then the ladder in order. Stop and ask at PR 7: that is where the new JSON surface
   decides how much of the persistence work arrives with it.

## 12. Moving the pin

Three things carry the pin: `v6/version.go` (the version and the commit), the
fixtures under `xstate/testdata/v6` (the traces that tag produced), and
`docs/porting/v6/ledger.tsv` (that tag's test counts). `TestFixtureVersion` fails
when the fixtures and `version.go` disagree, so a half-move cannot land.

```
scripts/v6-pin.sh xstate@6.0.0-beta.7
    engine and test diff against the current pin, the changed sources, and whether
    the migration guide's sections still match the 30-row classification

scripts/v6-pin.sh xstate@6.0.0-beta.7 --record
    also re-records every trace with the new CLI and rewrites the ledger, keeping
    the manual progress columns

scripts/v6-verify-all.sh
    both engines over every fixture: identical, differing, not loadable by v5
```

A move is then: set the two constants, `go test ./xstate6`, and read the guide
sections the diff names. The ladder in section 7 does not change order; only the
list of what the new tag adds does.

## Appendix: commands behind the numbers

```
git -C /tmp/xstate-gh diff --numstat 38dcaff fd16fbc -- packages/core/src
  # 118 rows, insertions 36956, deletions 11664
git -C /tmp/xstate-gh diff --numstat 04b26b8 fd16fbc -- packages/core/src
  # 27 rows, insertions 1639, deletions 390
git -C /tmp/xstate-gh ls-tree -r --name-only <pin> -- packages/core/src | wc -l   # 72, 97
comm -13 v5src.txt v6src.txt   # 50 added;  comm -23  # 24 removed
git -C /tmp/xstate-gh git grep -c -E "^\s*(it|test)(\.[a-z]+)?\(" fd16fbc -- packages/core/test
  # 178 files, 2680 tests; 25 type-level files hold 426
node /tmp/xstate-v6/beta5/bin/xstate.js validate|simulate <machine> <events>    # oracle
go vet ./... && gofmt -l . && go test -race -count=1 ./...                      # 60s, green
go doc -all ./xstate | grep -cE '^(func|type) '    # 276
go test -list '.*' ./xstate | grep -c '^Test'      # 1529
```

Evaluator checks:

```
goja spike, at the version this repo pins:
  ({context}) => ({ context: { count: context.count + 1 } })       runs, 41 -> 42
  (args, enq) => { enq.log('hi'); enq.raise({type:'NEXT'}) }       runs, enq = map of Go funcs
  (args: any) => ({ context: {} })                                 SyntaxError line 1 col 7
  (args) => ({ context: {} as Record<string, number> })            SyntaxError line 1 col 27

gh api repos/traefik/yaegi/releases
  v2.0.1 2026-11-27, v2.0.0 2026-11-27, v0.16.3 2026-11-05
curl proxy.golang.org/github.com/traefik/yaegi/v2/@v/list
  v2.0.0, v2.0.1        (separate module path from github.com/traefik/yaegi)
```

Go 1.27 checks, each compiled locally with `go1.27.4`:

```
func (s *Store[C]) Select[T any](fn func(C) T) T   # compiles and runs
var f func([]int, func(int) string) []string = Map # compiles, no instantiation
interface{ M[T any](T) T }                         # interface method must have no type parameters
var _ I2 = S2{}                                    # have M[T any](T) T, want M(int) int
```
