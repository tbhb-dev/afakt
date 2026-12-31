// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverfailure

import (
	"context"
	"errors"
	"time"

	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	// Patience is how long a command that waits for a workload asks again for a read
	// that gets no answer, such as after its computer slept. The server stops the
	// command of a run that it has heard nothing from for as long.
	Patience = 30 * time.Second
	// longestTry is the most that one try counts, so that a computer's sleep during
	// a try doesn't use up the patience.
	longestTry = 10 * time.Second
	// longestPause is the longest wait between two tries, and pauses is how many of
	// them a shorter Limit still has room for.
	longestPause = time.Second
	pauses       = 10
)

// Silence counts how long a read has got no answer from the server. Its zero value
// never asks again.
type Silence struct {
	// Limit is how long the read can go unanswered.
	Limit time.Duration
	spent time.Duration
}

// Again says whether to send a read once more, which began at began and failed with
// err, as the client returned it. It waits before it says yes. It says no once the
// server has answered, ctx has ended, or the tries have taken Limit. Only a request
// that changes nothing may be sent again.
func (s *Silence) Again(ctx context.Context, began time.Time, err error) bool {
	_, refused := errors.AsType[*sdk.Error](err)
	if s.spent >= s.Limit || refused || errors.Is(err, sdk.ErrAnswerTooLarge) || Unreadable(err) {
		return false
	}

	select {
	case <-ctx.Done():
		return false
	case <-time.After(min(longestPause, s.Limit/pauses)):
	}

	s.spent += min(time.Since(began), longestTry)

	return ctx.Err() == nil
}
