package xstate

// Live inspection, shaped after docs/inspection.md at the pin: two event types,
// "@xstate.actor" for topology and "@xstate.transition" for movement. The relay
// that feeds a viewer is deliberately not here; a Sink is the seam it plugs into.
//
// Fields the engine has nothing to report for yet are still present in the struct
// and empty in the output: actions (our actions are opaque functions), sent
// (there are no children yet), and the actor references (there is one actor).

// SnapshotView is the readable part of a snapshot inside an event.
type SnapshotView struct {
	Value   any    `json:"value"`
	Context any    `json:"context"`
	Status  string `json:"status"`
}

// Inspection is one inspection event, discriminated by Type.
type Inspection struct {
	Type    string `json:"type"`
	RootID  string `json:"rootId"`
	ActorID string `json:"actorId"`

	// "@xstate.actor" fields.
	ID  string `json:"id,omitempty"`
	Src string `json:"src,omitempty"`

	// "@xstate.transition" fields.
	EventType string   `json:"eventType,omitempty"`
	Event     Event    `json:"event,omitempty"`
	Source    string   `json:"source,omitempty"`
	Targets   []string `json:"targets,omitempty"`
	Actions   []string `json:"actions,omitempty"`

	Snapshot SnapshotView `json:"snapshot"`
}

// Sink receives inspection events. A relay client or a logger implements it.
type Sink interface {
	Send(Inspection)
}

// SinkFunc adapts a function to a Sink.
type SinkFunc func(Inspection)

// Send calls the function.
func (f SinkFunc) Send(event Inspection) { f(event) }

// view renders the snapshot for an inspection event.
func (s *Snapshot) view() SnapshotView {
	return SnapshotView{Value: s.Value, Context: s.Context, Status: s.Status}
}

// actorEvent announces the actor, as the CLI's topology event does.
func (a *Actor) actorEvent() Inspection {
	return Inspection{
		Type:     "@xstate.actor",
		RootID:   a.machine.ID(),
		ActorID:  a.machine.ID(),
		ID:       a.machine.ID(),
		Src:      "machine",
		Snapshot: a.snapshot.view(),
	}
}

// transitionEvent reports one send. A send that no transition handled has no
// source and no targets, and carries the unchanged snapshot.
func (a *Actor) transitionEvent(event Event, handled bool) Inspection {
	source, targets := a.snapshot.lastSource, append([]string(nil), a.snapshot.lastTargets...)
	if !handled {
		source, targets = "", nil
	}
	return Inspection{
		Type:      "@xstate.transition",
		RootID:    a.machine.ID(),
		ActorID:   a.machine.ID(),
		EventType: event.EventType(),
		Event:     event,
		Source:    source,
		Targets:   targets,
		Snapshot:  a.snapshot.view(),
	}
}

// Observe registers a sink. It returns a function that unregisters it. The actor
// announces itself immediately, then reports one event per Send.
func (a *Actor) Observe(sink Sink) func() {
	if sink == nil {
		return func() {}
	}
	a.sinks = append(a.sinks, sink)
	a.report(a.actorEvent())
	index := len(a.sinks) - 1
	once := false
	return func() {
		if once || index >= len(a.sinks) {
			return
		}
		once = true
		a.sinks = append(a.sinks[:index], a.sinks[index+1:]...)
	}
}

// report sends an event to every sink. A sink that panics is not allowed to stop
// the actor, so the panic is recovered and dropped: inspection is a side channel.
func (a *Actor) report(event Inspection) {
	for _, sink := range a.sinks {
		func() {
			defer func() { _ = recover() }()
			sink.Send(event)
		}()
	}
}
