package xstate_test

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

// The settlement contract: an effect's completion is delivered at the next call
// boundary, never inside the call that started it. These tests are the reason a
// JavaScript trace can be replayed here without a race.

func asyncMachine(start xs6.Action) *xs6.Machine {
	return xs6.CreateMachine(xs6.Config{
		Initial: "idle",
		States: []xs6.StateConfig{
			{Key: "idle", On: xs6.Transitions{{Event: "GO", Target: "working", Actions: []xs6.Action{start}}}},
			{Key: "working", On: xs6.Transitions{{Event: "DONE", Target: "done"}}},
			{Key: "done", On: xs6.Transitions{{Event: "RESET", Target: "idle"}}},
		},
	})
}

func instantDone() xs6.Action {
	return xs6.Async("fetch", func(context.Context) (xs6.Event, error) {
		return xs6.Event{"type": "DONE"}, nil
	})
}

// JS: (Go-only) an effect that returns at once still cannot change the snapshot
// inside Send, however often it happens
func TestAsync_ImmediateEffectDoesNotChangeSnapshotInSend(t *testing.T) {
	actor := xs6.CreateActor(asyncMachine(instantDone())).Start()
	defer actor.Stop()
	for i := 0; i < 2000; i++ {
		actor.Send(xs6.Event{"type": "GO"})
		if got := actor.GetSnapshot().Value; got != "working" {
			t.Fatalf("iteration %d: value = %v right after Send, want working", i, got)
		}
		if err := actor.Settle(context.Background()); err != nil {
			t.Fatalf("iteration %d: %v", i, err)
		}
		if got := actor.GetSnapshot().Value; got != "done" {
			t.Fatalf("iteration %d: value = %v after Settle, want done", i, got)
		}
		actor.Send(xs6.Event{"type": "RESET"})
	}
}

// JS: (Go-only) Settle delivers the completion and waits for the work
func TestAsync_SettleDelivers(t *testing.T) {
	var runs atomic.Int32
	action := xs6.Async("fetch", func(context.Context) (xs6.Event, error) {
		runs.Add(1)
		return xs6.Event{"type": "DONE"}, nil
	})
	actor := xs6.CreateActor(asyncMachine(action)).Start()
	defer actor.Stop()
	actor.Send(xs6.Event{"type": "GO"})
	started := actor.GetSnapshot()
	if got := started.Value; got != "working" {
		t.Fatalf("value = %v, want working", got)
	}
	if err := actor.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := actor.GetSnapshot().Value; got != "done" {
		t.Fatalf("value = %v after Settle, want done", got)
	}
	// The step that started the effect carries its descriptor; the next one does not.
	effects := started.Effects()
	if len(effects) != 1 || effects[0].Kind != "action" || effects[0].Type != "fetch" {
		t.Fatalf("effects on the starting step = %v, want one action fetch", effects)
	}
	// The descriptor is the one v6 gives a custom effect.
	described := started.DescribedEffects()
	if len(described) != 1 || described[0]["kind"] != "action" || described[0]["type"] != "fetch" {
		t.Fatalf("described = %v, want {kind: action, type: fetch}", described)
	}
	if later := actor.GetSnapshot().Effects(); len(later) != 0 {
		t.Fatalf("effects on the next step = %v, want none", later)
	}
	if err := actor.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := runs.Load(); got != 1 {
		t.Fatalf("the effect ran %d times, want 1", got)
	}
}

// JS: (Go-only) WaitFor stops as soon as the predicate holds
func TestAsync_WaitForSlowEffect(t *testing.T) {
	slow := xs6.Async("fetch", func(ctx context.Context) (xs6.Event, error) {
		select {
		case <-time.After(5 * time.Millisecond):
			return xs6.Event{"type": "DONE"}, nil
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
	})
	actor := xs6.CreateActor(asyncMachine(slow)).Start()
	defer actor.Stop()
	actor.Send(xs6.Event{"type": "GO"})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	snapshot, err := actor.WaitFor(ctx, func(s *xs6.Snapshot) bool { return s.Matches("done") })
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Value != "done" {
		t.Fatalf("value = %v, want done", snapshot.Value)
	}
}

// JS: (Go-only) a failing effect arrives as an event the machine can handle
func TestAsync_ErrorBecomesAnEvent(t *testing.T) {
	boom := errors.New("boom")
	machine := xs6.CreateMachine(xs6.Config{
		Initial: "idle",
		States: []xs6.StateConfig{
			{Key: "idle", On: xs6.Transitions{{Event: "GO", Target: "working", Actions: []xs6.Action{
				xs6.Async("fetch", func(context.Context) (xs6.Event, error) { return nil, boom }),
			}}}},
			{Key: "working", On: xs6.Transitions{{Event: "xstate.error", Target: "failed"}}},
			{Key: "failed"},
		},
	})
	actor := xs6.CreateActor(machine).Start()
	defer actor.Stop()
	actor.Send(xs6.Event{"type": "GO"})
	if err := actor.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := actor.GetSnapshot().Value; got != "failed" {
		t.Fatalf("value = %v, want failed", got)
	}
}

// JS: (Go-only) a context ends a wait instead of hanging it
func TestAsync_SettleHonoursContext(t *testing.T) {
	block := xs6.Async("fetch", func(ctx context.Context) (xs6.Event, error) {
		<-ctx.Done() // never finishes within the test's deadline
		return xs6.Event{"type": "DONE"}, nil
	})
	actor := xs6.CreateActor(asyncMachine(block)).Start()
	defer actor.Stop()
	actor.Send(xs6.Event{"type": "GO"})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	err := actor.Settle(ctx)
	if !errors.Is(err, xs6.ErrSettled) {
		t.Fatalf("err = %v, want ErrSettled", err)
	}
}

// TestEffectDescriptors pins our descriptor shapes and names the v6 line each one
// follows. Two serializers exist upstream: the CLI's trace view (bin/agent.js:81)
// and describeExecutableEffect for hosts (effectDescriptor.ts:134).
func TestEffectDescriptors(t *testing.T) {
	emit := xs6.EmitEffect(xs6.Event{"type": "PING", "n": 1})
	custom := xs6.Effect{Type: "fetch", Kind: "action"}
	cases := []struct {
		name   string
		got    map[string]any
		want   map[string]any
		source string
	}{
		{
			name:   "emit",
			got:    emit.Describe(),
			want:   map[string]any{"type": "PING", "kind": "emit", "params": map[string]any{"n": 1}, "event": map[string]any{"type": "PING", "n": 1}},
			source: "bin/agent.js:81 effectView, confirmed by the emit fixture",
		},
		{
			name:   "terminate",
			got:    xs6.TerminateEffect().Describe(),
			want:   map[string]any{"type": "@xstate.terminate", "kind": "builtin"},
			source: "bin/agent.js:81 effectView, confirmed by the terminate fixture",
		},
		{
			name:   "custom action",
			got:    custom.Describe(),
			want:   map[string]any{"type": "fetch", "kind": "action"},
			source: "effectDescriptor.ts:137, describeExecutableEffect action case",
		},
	}
	for _, tc := range cases {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s: got %v, want %v (from %s)", tc.name, tc.got, tc.want, tc.source)
		}
	}
}
