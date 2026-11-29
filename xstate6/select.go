package xstate6

import "reflect"

// Readable is a memoized view of part of a snapshot, the Go form of v6's
// actor.select. It notifies only when the selected value changes.
type Readable[T any] struct {
	actor    *Actor
	selector func(*Snapshot) T
	equal    func(a, b T) bool
	value    T
	ready    bool
	subs     []func(T)
}

// Select returns a view of one part of the snapshot. Go 1.27 lets the method
// carry its own type parameter, which is what v6 gets from a generic method too.
func (a *Actor) Select[T any](selector func(*Snapshot) T, equal ...func(a, b T) bool) *Readable[T] {
	r := &Readable[T]{actor: a, selector: selector, equal: func(x, y T) bool { return reflect.DeepEqual(x, y) }}
	if len(equal) > 0 && equal[0] != nil {
		r.equal = equal[0]
	}
	return r
}

// Get returns the current value, computing it on first use.
func (r *Readable[T]) Get() T {
	if r.ready {
		return r.value
	}
	r.value = r.selector(r.actor.GetSnapshot())
	r.ready = true
	return r.value
}

// Subscribe calls fn with the current value, then on each change. The returned
// function unsubscribes.
func (r *Readable[T]) Subscribe(fn func(T)) func() {
	previous := r.Get()
	index := len(r.subs)
	r.subs = append(r.subs, fn)
	fn(previous)
	unsubscribeActor := r.actor.Subscribe(func(s *Snapshot) {
		next := r.selector(s)
		if r.equal(previous, next) {
			return
		}
		previous = next
		r.value = next
		r.ready = true
		for _, sub := range r.subs {
			sub(next)
		}
	})
	once := false
	return func() {
		if once {
			return
		}
		once = true
		unsubscribeActor()
		if index < len(r.subs) {
			r.subs = append(r.subs[:index], r.subs[index+1:]...)
		}
	}
}
