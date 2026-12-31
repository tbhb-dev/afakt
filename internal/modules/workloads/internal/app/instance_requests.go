// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"sync"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// errEndAlone means that a store wrote the end of an instance outside
// [InstanceRequests.InTx], so nothing would cut its requests.
var errEndAlone = errors.New("an instance can end only in a transaction that cuts its requests")

// InstanceRequests are the requests that the server has open for instances, and it
// cuts them when their instance ends. It's in memory: one server has the lock on
// its database, and no request is open after a restart.
//
// There's no gap between a request's check and its entry, as long as each caller
// keeps to this order: a request enters with [InstanceRequests.Enter] first, and
// checks the instance's record after that. An end is stored first, and cuts after
// that. So whichever comes second sees the other. A request that checks before it
// enters can miss the end, and stay open.
type InstanceRequests struct {
	mu sync.Mutex
	// open has the instance of each request that isn't done or cut.
	open map[*context.CancelCauseFunc]string
}

// NewInstanceRequests has no open request.
func NewInstanceRequests() *InstanceRequests {
	return &InstanceRequests{mu: sync.Mutex{}, open: make(map[*context.CancelCauseFunc]string)}
}

// Enter adds a request for an instance, whose ID is in the form that the store
// returns. The context ends with ctx, or when the instance ends, and then its
// cause is [workloads.ErrInstanceEnded]. Call done when the request is over.
//
// A read or a write that watches no context doesn't end by itself: unblock it
// with [context.AfterFunc] on the context. Check the instance's record only after
// this call.
func (r *InstanceRequests) Enter(
	ctx context.Context, instanceID string,
) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)

	r.mu.Lock()
	defer r.mu.Unlock()

	r.open[&cancel] = instanceID

	return ctx, func() {
		r.mu.Lock()
		delete(r.open, &cancel)
		r.mu.Unlock()

		cancel(nil)
	}
}

// endsKey finds in a context the instances that its transaction ends.
type endsKey struct{}

// InTx runs work in a transaction of run, and after the commit cuts the requests
// of each instance that work noted with [NoteEnd]. Nothing is cut after an error.
// A nested call joins the transaction, and the outermost one cuts.
//
// A store runs each of its transactions through this, so that no use case has to
// cut by itself.
func (r *InstanceRequests) InTx(
	ctx context.Context,
	run func(context.Context, func(context.Context) error) error,
	work func(context.Context) error,
) error {
	if ctx.Value(endsKey{}) != nil {
		return errors.Join(run(ctx, work))
	}

	var ended []string

	err := run(context.WithValue(ctx, endsKey{}, &ended), work)
	if err != nil {
		return errors.Join(err)
	}

	for _, instanceID := range ended {
		r.cut(instanceID)
	}

	return nil
}

// NoteEnd notes that the transaction of ctx stores the end of an instance. A store
// calls it wherever it writes one. It fails outside [InstanceRequests.InTx].
func NoteEnd(ctx context.Context, instanceID string) error {
	ended, within := ctx.Value(endsKey{}).(*[]string)
	if !within {
		return errEndAlone
	}

	*ended = append(*ended, instanceID)

	return nil
}

// cut ends the context of every open request of an instance. It doesn't wait for
// any of them, and each hook of [context.AfterFunc] runs on its own.
func (r *InstanceRequests) cut(instanceID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for cancel, of := range r.open {
		if of == instanceID {
			(*cancel)(workloads.ErrInstanceEnded)
			delete(r.open, cancel)
		}
	}
}
