# API names: ours against XState 6 beta.6

Every exported name in `v6` and `v6/fsm`, with the v6 name it corresponds to and a
verdict. The rule this file enforces: a name that v6 has keeps its role; a name v6
does not have is marked, and is a Go-side necessity, not an invention passed off as
v6 API.

Counts: invented 29, renamed 25, same 20, collides 2, removed-upstream 1.

| Our name | v6 name | Verdict | Note |
| --- | --- | --- | --- |
| `Action` | `Action` | same | same role |
| `Actor` | `Actor` | same | same role |
| `After` | `after` | renamed | config helper |
| `AfterConfig` | `after` | renamed | config struct |
| `Analysis` | `none (CLI output shape)` | same | transitionTargetsComplete and diagnostics |
| `Args` | `none` | invented | no v6 name; Go-side helper |
| `Assign` | `assign (removed in v6)` | removed-upstream | v6 deleted assign; a patch is returned instead |
| `Async` | `createAsyncLogic` | renamed | a Go function that runs work and returns an event |
| `AsyncError` | `none` | invented | the event an effect failure becomes |
| `CheckPaths` | `testPaths (@xstate/test)` | renamed | the model-versus-SUT check |
| `ChildSpec` | `none (invoke src)` | invented | registering a child machine |
| `Clock` | `none (v6 uses the host clock)` | invented | v6 has no clock seam; v5 did |
| `Config` | `MachineConfig` | renamed | Config is the root definition in this package |
| `Config` | `MachineConfig` | renamed | Config is the root definition in this package |
| `Coverage` | `TestCoverage (@xstate/test)` | renamed | what a run reached |
| `CreateActor` | `createActor` | same | constructor, same meaning |
| `CreateFSM` | `createFSM` | same | fsm subpath |
| `CreateMachine` | `createMachine` | same | constructor, same meaning |
| `Custom` | `none (inline action)` | renamed | a named host action |
| `DOT` | `none` | invented | renderer |
| `DescribeEvents` | `none` | invented | test helper |
| `Diagnostic` | `none (CLI output shape)` | same | the CLI diagnostic object |
| `DynamicTargetMessage` | `none` | invented | no v6 name; Go-side helper |
| `Effect` | `ExecutableEffect` | renamed | short form; Describe matches describeExecutableEffect |
| `Emit` | `enq.emit` | renamed | v6 groups these on enq |
| `EmitEffect` | `none` | invented | descriptor helper |
| `ErrSettled` | `none` | invented | no v6 name; Go-side helper |
| `Event` | `EventObject` | renamed | Go reserves nothing here, but Event reads better as the dynamic shape |
| `ExploreOptions` | `none` | invented | conformance tooling |
| `Graph` | `none (CLI output shape)` | same | the graph JSON the CLI prints |
| `GraphEdge` | `none (CLI output shape)` | same | part of that JSON |
| `GraphLabel` | `none (CLI output shape)` | same | part of that JSON |
| `Guard` | `Guard` | same | same role |
| `Inspection` | `InspectionEvent` | renamed | the event struct |
| `InvokeConfig` | `InvokeConfig` | same | invoke surface |
| `InvokeOn` | `none` | invented | config helper |
| `Log` | `enq.log` | renamed | v6 groups these on enq |
| `Logic` | `ActorLogic` | renamed | the Go form of actor logic |
| `LogicFunc` | `none` | invented | adapter for a function |
| `Machine` | `StateMachine` | renamed | v6 calls the compiled definition StateMachine; Machine is shorter and is what this package already exported |
| `Machine` | `StateMachine` | renamed | v6 calls the compiled definition StateMachine; Machine is shorter and is what this package already exported |
| `MachineFromJSON` | `machineFromJSON` | same | same JSON vocabulary |
| `MachineFromJSONWith` | `machineFromJSON (second argument: sources)` | same | Go cannot pass an options object, so a second constructor is used |
| `Mermaid` | `none` | invented | renderer, not part of v6 |
| `NewSimulatedClock` | `none` | invented | constructor |
| `On` | `none` | invented | no v6 name; Go-side helper |
| `Patch` | `none` | invented | the Go form of returning { context } — v6 has no name for it |
| `Patch` | `none` | invented | the Go form of returning { context } — v6 has no name for it |
| `Path` | `none` | invented | conformance tooling |
| `Persisted` | `PersistedSnapshot` | renamed |  |
| `PropertyOptions` | `PropertyTestOptions (@xstate/test)` | renamed |  |
| `PropertyResult` | `none` | invented | the outcome of Property |
| `Raise` | `enq.raise` | renamed | v6 groups these on enq |
| `Readable` | `Readable` | same | actor.select result |
| `RealClock` | `none` | invented | the wall clock |
| `Restore` | `restoreActor (xstate/persist)` | renamed |  |
| `Result` | `none` | invented | no v6 name; Go-side helper |
| `SUT` | `Sut (@xstate/test)` | renamed | system under test |
| `SendToAction` | `enq.sendTo` | renamed | v6 groups these on enq |
| `SimulatedClock` | `SimulatedClock` | same | same role |
| `Sink` | `inspect callback` | invented | Go needs an interface for a callback with a named type |
| `SinkFunc` | `none` | invented | adapter |
| `Snapshot` | `Snapshot` | same | same role |
| `Snapshot` | `Snapshot` | same | same role |
| `SnapshotView` | `none` | invented | inspection payload |
| `Sources` | `Sources` | same | guards, actions, actors, delays |
| `StateConfig` | `StateNodeConfig` | renamed | a child state definition |
| `StateConfig` | `StateNodeConfig` | renamed | a child state definition |
| `StateNode` | `StateNode` | same | same role |
| `StatusActive` | `none` | invented | no v6 name; Go-side helper |
| `StopChild` | `enq.stop` | renamed | v6 groups these on enq |
| `TerminateEffect` | `none` | invented | descriptor for @xstate.terminate |
| `Transition` | `transition (function)` | collides | v6 transition() is a pure function; ours is a struct. The name is taken by a different thing |
| `Transition` | `transition (function)` | collides | v6 transition() is a pure function; ours is a struct. The name is taken by a different thing |
| `TransitionFor` | `none` | invented | Go helper to build a transition with an event name |
| `TransitionFunc` | `none` | invented | no v6 name; Go-side helper |
| `Transitions` | `none` | invented | a list of transitions; Go needs a type |

## Verdict meanings

- **same** — the name and the role match v6.
- **renamed** — v6 has the concept under another name; the difference is either Go
  convention (exported identifiers, no camelCase) or a deliberate shortening.
- **collides** — the spelling matches a v6 export with a different meaning. This is
  the worst case, because a reader can assume it is the same thing.
- **removed-upstream** — v6 deleted this name and we still export it.
- **invented** — v6 has no equivalent; the name exists because Go needs a type, an
  interface, or a seam that JavaScript does not.

## What the audit found

1. ~~`Assign` is a v5 name that v6 removed.~~ **Fixed**: `Assign` is gone from this
   package, and `Patch` is the only context-patching helper. v6 returns a `{ context }`
   patch from a function; a Go action returns nothing, so a constructor is the
   smallest form of the same idea, and its doc says so.
2. `Transition` collides: v6 `transition()` is a pure function, ours is a struct.
   A reader who knows v6 will read it as a function. Renaming the struct to
   `TransitionConfig` (v6 has `TransitionConfigOrTarget`) removes the collision.
   **Open**: the name is used in every state config, so it is a wide but mechanical
   rename, and it should land before the first PR.
3. The action creators (`Raise`, `Emit`, `Log`, `SendToAction`, `StopChild`) are
   v6 `enq.*` members. Faithful shape: one `Enq` value with those methods, passed to
   a transition function, as v6 does. **Open**: it changes the action signature, so it
   is its own rung.
4. Example vocabulary is not XState vocabulary, and should not look like it. The v2
   files carried a `V2` prefix on every symbol (`ComposeV2`, `V2Machine`, `V2Facts`,
   `V2Questions`, `V2Decision`, `V2Turn`). The version belongs in the file name
   (`v2.go`, `v2machine.go`), so the symbols are now plain: `Compose`, `TurnMachine`,
   `TurnOptions`, `TurnState`, `Facts`, `Questions`, `Composed`, `Position`. Nothing
   in that list claims to be an XState name, and `Compose` is the article's verb, not
   v6's.

5. Everything else is either the same name or a Go necessity (interfaces, options
   structs, constructors), and the table says which.
