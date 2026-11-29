# Parity with XState 6 beta.6

Two questions, answered separately because they fail differently: do we expose the
same **names** (`api-names.md`), and does the engine **behave** the same (this file).
Every row names the evidence, so a reader can check it instead of trusting it.

## Callable surface

v6's manifest lists 126 callable (lowercase) exports. We export a matching name for
three of them: `createMachine`, `createActor`, `machineFromJSON`. The rest group like
this, with the verdict for a Go port:

| Group | Count | Examples | Verdict |
| --- | --- | --- | --- |
| logic constructors | 24 | `createAsyncLogic`, `createStepLogic`, `createCallbackLogic`, `createObservableLogic`, `createSubscriptionLogic`, `createListenerLogic`, `createSystem`, `createFSM`, `createEmptyActor`, `createActorContext`, `createStateConfig` | **in-scope gaps**. `createFSM` is done (`v6/fsm`); `createAsyncLogic` is our `Async` + `Logic`; the other six are open |
| actor and system helpers | 6 | `stopActor`, `terminateActor`, `deliverEvent`, `runStep`, `executeEffects`, `systemTransition` | open; the effect vocabulary is designed but not exposed |
| serialization | 5 | `machineToJSON`, `machineConfigToJSON`, `machineVersions`, `serializeSnapshot` | **gap**: we read the v6 JSON and never write it |
| persistence | 5 | `restoreActor`, `getPersistedSnapshot`, `snapshots`, `snapshotSchema` | partly: `Persist`/`Restore` exist under our own names |
| inspection | 1 | `inspect` | ours is `Actor.Observe` |
| test tooling (`@xstate/test`) | 9 | `testPaths`, `propertyTest`, `test`, `replayTest` | partly: `Explore`, `CheckPaths`, `Property` |
| effect package (`@xstate/effect`) | ~10 | `createEffectActor`, `setupEffect` | out of scope: a separate package |
| validation | ~5 | `validate`, `standardSchemaValidator` | out of scope: schemas are a TypeScript surface |
| framework bindings | ~10 | `useSelector`, `createActorContext` | out of scope: no React in Go |
| utilities | 36 | `assertEvent`, `getInitialMicrosteps`, `getDescendantStateNodes`, `toPromise`, `waitFor` | mixed: some are trivial and open (`assertEvent`), some we have under another name |

What that means in one line: the **engine** is close, the **packages around it** are
not, and the biggest single gap is writing machine JSON.

## Behaviour

Every runtime rule the beta documents, with its state here.

| Rule | Where v6 states it | Ours | Evidence |
| --- | --- | --- | --- |
| parallel regions exit only the targeted region | §30 | same | `parallel` oracle trace, corpus `05`, `10` |
| a transition carrying actions has no static destination | CLI `inspect` | same graph, and the diagram shows it as `(dynamic)` | `TestInspectGraph`, `TestMermaidDrawsDynamicTransitions` |
| final states are inert | §30 | refused at creation (on, children, invoke) | `machine.check`, no test yet |
| a completed child leaves `snapshot.children` | §30 | same | `TestChild_AppearsInSnapshotChildren` |
| output comes from the top-level final state | §30 | same | corpus `15-final-top` |
| root id is the machine id, empty when there is none | §16 | same | `TestIDs_NoPlaceholderWithoutAMachineID` |
| implicit ids are the path, prefixed by the machine id | §16 | same | `TestIDs_MachineIDPrefixesThePath` |
| an invoke without an id gets `<stateId>:<index>` | §16 | same | `TestIDs_InvokeIDIsDerived` |
| `#` is an exact id and cannot name an id-less root | §16 | same | `TestIDs_HashNeedsAnID` |
| two states with one id are refused | §16 | same | `TestIDs_DuplicateIDIsRefused` |
| two children with one id are refused | §30 | same (panics the parent) | `TestChild_DuplicateIDIsRefused` |
| actors are single use | §30 | same | `TestActor_IsSingleUse` |
| the microstep loop is bounded | §30 | 1000 microsteps, then a panic | `maxMicrosteps` |
| an effect's completion is not delivered inside the call that started it | our rule, §5c | same | `TestAsync_*` |
| `always` settles at creation | §15 | same | `always` oracle trace, `TestFSM_AlwaysSettlesAtInitial` |
| deep and shallow history | §30 | same | corpus `06`, `07`, `TestHistoryDeepRestoresTheConfiguration` |
| choice states leave on entry | §13 | same, as a function | `TestChoiceStateTransitionsOnEntry` |
| `after` cancels when its state is left | §14 | same | `TestAfter_CancelledOnExit` |
| an undeclared delay name is an error | §30 | not applicable: only durations are accepted, and a bad key is an error | `TestJSON_AfterNeedsADuration` |
| a bare string target is refused | §16 | not representable: `Target` is a field | n/a |
| state `input` | §5 | **missing** | — |
| internal events (`schemas.internalEvents`) | §12 | **missing** | — |
| `enq.listen` / `enq.subscribeTo` | §9 | **missing** | — |
| route states | §23 | **missing** | — |
| state `timeout` and `onTimeout` | §14 | **missing** (only `after`) | — |
| hot swap | §25 | **missing** | — |
| durable execution | §20 | **missing** | — |
| `assertEvent` | §19 | **missing** | — |
| `stateIn` → `matches` | §16 | `Snapshot.Matches` | `TestMatches*` |

## Fixed by this pass

Four id rules that contradicted v6, found by reading §16 against the code:

1. the `(machine)` placeholder is gone: a machine without an id has an empty root id,
   so `#` cannot name it;
2. child ids are the path with no leading dot;
3. an invoke without an id derives `<stateId>:<index>` instead of panicking;
4. two children with one id are refused instead of one silently winning.

## What to fix next, in order

| # | Gap | Why it is next | Size |
| --- | --- | --- | --- |
| 1 | `Transition` collides with v6's `transition()` | the worst name verdict, and it is in every state config | mechanical, wide |
| 2 | the action creators should be one `Enq` value (`enq.raise`, `enq.emit`, …) | the shape of every transition function | with the interface refactor |
| 3 | `ActorLogic` interface so `createActor` takes logic, not a machine | v6's first call, and it unblocks `fsm`-as-actor and `createAsyncLogic` | large |
| 4 | `machineToJSON` | we read v6 JSON and cannot write it; the round trip is the compatibility proof | medium |
| 5 | state `input`, internal events, `enq.listen` | documented runtime features with no equivalent here | medium each |
| 6 | the actor system (`registryKey`, `system.get`) | needs 3 | large |
