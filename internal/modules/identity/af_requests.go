// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import (
	"context"
	"sync"
)

// AFRequests are the open requests on the af API, by sign-in and key, and it ends
// them when their sign-in ends. It's in memory: one server has the lock on its
// database, and no request is open after a restart. The zero value has none.
//
// There's no gap between a request's check and its entry, as long as each caller
// enters with [AFRequests.Enter] first, and checks the sign-in after that. A change
// of a sign-in is stored first, and [AFRequests.End] comes after that. So whichever
// comes second sees the other.
type AFRequests struct {
	mu   sync.Mutex
	open map[*context.CancelCauseFunc]afRequest
}

type afRequest struct{ afID, key string }

// Enter adds a request of the sign-in with this ID, whose certificate has this key.
// The context ends with ctx, or when the sign-in ends or has another key, and then
// its cause is [ErrAFSignInEnded]. Call done when the request is over.
func (r *AFRequests) Enter(ctx context.Context, afID, key string) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.open == nil {
		r.open = make(map[*context.CancelCauseFunc]afRequest)
	}

	r.open[&cancel] = afRequest{afID: afID, key: key}

	return ctx, func() {
		r.mu.Lock()
		delete(r.open, &cancel)
		r.mu.Unlock()

		cancel(nil)
	}
}

// End ends each open request of a sign-in whose key isn't current, which is empty
// once the sign-in is gone. It doesn't wait for any of them.
func (r *AFRequests) End(afID, current string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for cancel, request := range r.open {
		if request.afID == afID && request.key != current {
			(*cancel)(ErrAFSignInEnded)
			delete(r.open, cancel)
		}
	}
}
