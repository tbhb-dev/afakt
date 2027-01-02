// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wire"
)

// exitLinger is how long a command's exit status may take to reach the host
// before the input stream ends, so that the host knows why it did.
const exitLinger = 250 * time.Millisecond

// resizeTimeout is how long a process may take to apply a window size.
const resizeTimeout = 2 * time.Second

// inputWatcher is a Process that has to hear when its input stream has ended,
// which by itself doesn't end the input.
type inputWatcher interface{ InputEnded() }

// serveInput opens the stream of a command's input, and passes on what arrives
// until the stream or the command ends. sent closes once the output's stream
// has ended. Only the host's message ends the input itself.
func (s *Session) serveInput(
	ctx context.Context, taskID, tunnelID string, process Process, sent <-chan struct{},
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	if watcher, ok := process.(inputWatcher); ok {
		defer watcher.InputEnded() // also if it never opens
	}

	timer := time.AfterFunc(openTimeout, cancel)
	body, err := s.post(ctx, "/v1/execs/"+taskID, tunnelID, http.NoBody)

	timer.Stop()

	if err != nil {
		return fmt.Errorf("open input stream: %w", err)
	}

	defer func() { _ = body.Close() }()

	linger := func() {
		select {
		case <-sent:
		case <-time.After(exitLinger):
		}
	}

	// A host that waits to send more input must not outwait the command.
	go func() {
		_, _ = process.ExitCode(ctx)

		linger()
		cancel()
	}()

	err = copyInput(ctx, process, body)

	linger() // A write also fails when the command has just ended.

	return err
}

// copyInput passes the frames of one stream on to the process. A canceled
// stream still gives the frames that had arrived, and then an error.
func copyInput(ctx context.Context, process Process, body io.Reader) error {
	//nolint:exhaustruct_v5 // no size yet
	sizes := resizer{busy: make(chan struct{}, 1)}
	defer sizes.pending.Wait()

	ended := false

	for {
		frame, err := shared.ReadInput(body)
		if frame.Channel != shared.WindowSize {
			sizes.pending.Wait() // What follows a size finds it applied.
		}

		switch {
		case err != nil: // The stream has ended, which doesn't end the input.
		case frame.Channel == shared.WindowSize:
			err = sizes.set(ctx, process, frame.Payload)
		case ended:
			err = fmt.Errorf("%w: input after its end", shared.ErrMalformed)
		case frame.Channel == shared.EndOfInput:
			ended = true
			err = process.CloseWrite()
		default:
			_, err = process.Write(frame.Payload)
		}

		if err != nil {
			return fmt.Errorf("input stream: %w", err)
		}
	}
}

// resizer applies window sizes in order. While the process is busy with one,
// only the newest of the others waits.
type resizer struct {
	newest  atomic.Pointer[guestv1.TtySize] // the one that waits
	busy    chan struct{}
	pending sync.WaitGroup
}

func (r *resizer) set(ctx context.Context, process Process, message []byte) error {
	size, err := wire.Decode[guestv1.TtySize](message)
	low, high := min(size.Width, size.Height), max(size.Width, size.Height)

	if err != nil || low < 1 || high > math.MaxUint16 {
		return fmt.Errorf("%w: window size %.64q", shared.ErrMalformed, message)
	}

	if r.newest.Swap(&size) != nil {
		return nil // It takes the place of the one that waited.
	}

	r.pending.Go(func() {
		r.busy <- struct{}{}
		defer func() { <-r.busy }()

		next := r.newest.Swap(nil)

		// A size that arrived before a cut counts too.
		limited, cancel := context.WithTimeout(context.WithoutCancel(ctx), resizeTimeout)
		defer cancel()

		//nolint:gosec // The range is checked above. A size that fails isn't worth the input.
		_ = process.Resize(limited, uint32(next.Width), uint32(next.Height))
	})

	return nil
}
