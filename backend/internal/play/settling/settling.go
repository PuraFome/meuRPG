// Package settling keeps what a change of a combat made outside its write read before its transaction, in the call's context,
// and judges it against the combat the transaction found under the session's lock.
package settling

import "context"

// At names a combat as it stands; the zero value is no combat.
type At struct {
	ID       string
	Revision int32
}

// Read is what one try carries in its context. S is what was read of the combat.
type Read[S any] struct {
	Sight  S
	Combat At
	Err    error // the read failed: only a change that settles is told
	found  *At   // the combat the running attempt found under the lock, before it wrote anything
	spent  bool  // the transaction committed: what runs after it notes and checks nothing
}

type key struct{}

// With is ctx carrying r.
func With[S any](ctx context.Context, r *Read[S]) context.Context {
	return context.WithValue(ctx, key{}, r)
}

// Of is the read of the context, nil for none and once it is spent.
func Of[S any](ctx context.Context) *Read[S] {
	if r, ok := ctx.Value(key{}).(*Read[S]); ok && !r.spent {
		return r
	}
	return nil
}

// Found keeps the combat as the attempt that holds the lock finds it.
func (r *Read[S]) Found(at At) { r.found = &at }

// Spend says the transaction committed. A nil read is nothing to spend.
func (r *Read[S]) Spend() {
	if r != nil {
		r.spent = true
	}
}

// Same says the attempt found the very combat that was read. sighted says a sight of it was read: it is only good for the
// revision it was read at, as a write checks it. With no sight, the combat may have changed since.
func (r *Read[S]) Same(sighted bool) bool {
	return r.found != nil && r.found.ID == r.Combat.ID && (!sighted || r.found.Revision == r.Combat.Revision)
}
