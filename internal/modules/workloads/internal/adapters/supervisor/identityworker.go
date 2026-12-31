// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// The identity's question to its worker, for when it can't renew by itself. A question stays open until there's an
// answer. Each new worker gets it too, and only the first answer counts.

import (
	"context"
	"crypto/rand"
	"errors"
	"time"
)

// question is the open question to the worker.
type question struct {
	// send asks the worker that's connected now.
	send func()
	// cancel ends each call of it that still runs.
	cancel context.CancelFunc
	got    chan told
	open   int // Calls without a result.
}

// told is what one call to a worker came to.
type told struct {
	grant Grant
	err   error
}

func (q *question) answered() <-chan told {
	if q == nil {
		return nil
	}

	return q.got
}

func newQuestion(ctx context.Context, worker Worker) *question {
	ctx, cancel := context.WithCancel(ctx)
	made := &question{send: nil, cancel: cancel, got: make(chan told), open: 0}
	id := rand.Text()
	made.send = func() {
		made.open++

		go func() {
			grant, err := worker.Reissue(ctx, id)
			select {
			case made.got <- told{grant: grant, err: err}:
			case <-ctx.Done():
			}
		}()
	}

	return made
}

// askWorker sends the open question, or a new one, unless a call for it runs already. An answer starts no wait, so a
// worker whose tokens run out as they arrive would otherwise be asked without end.
func (i *Identity) askWorker(ctx context.Context, now time.Duration) {
	if i.question == nil {
		i.question = newQuestion(ctx, i.config.Worker)
	}

	if i.question.open == 0 && now >= i.askAt {
		i.askAt = now + askEvery
		i.question.send()
	}
}

// told takes what a call to a worker came to. A failure counts once no other call is open.
func (i *Identity) told(got told) {
	i.question.open--

	switch {
	case errors.Is(got.err, ErrInstanceEnded):
		i.over = true
	case got.err != nil || got.grant.check() != nil:
		if i.question.open == 0 {
			i.failed(errWorker) // The worker's own error can quote its answer.
		}
	default:
		i.question.cancel()
		i.question = nil

		now := i.config.Clock.Now()
		i.refused = false
		changed := i.trust(got.grant.Bundle, got.grant.Origin, now)
		i.keep(now, got.grant.Token)

		if changed {
			i.push(now)
		}
	}
}
