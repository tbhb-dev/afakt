// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"sync"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	transferPrefix = "/v1/transfers/"
	// MaxPatch is the most bytes of a patch, whatever the caller's own limit is.
	MaxPatch = 8 << 20
	// patchLimit is the longest that a workspaceDiff may take.
	patchLimit = time.Minute
)

// Why a Diff failed although the guest's answer was fine, or before it came.
var (
	// ErrTooLarge is a transfer over its limit.
	ErrTooLarge = errors.New("the transfer is over its limit")
	// ErrCutOff is a transfer that ended before the guest said that it's whole.
	ErrCutOff = errors.New("the transfer ended early")
	// ErrMismatch is a transfer whose size or digest isn't what the guest said.
	ErrMismatch = errors.New("the size or the digest of the transfer is wrong")
)

// Diff is the params of a workspaceDiff for Call, whose result is a
// guestv1.WorkspaceDiffResult or nil. Call gives up after a minute.
//
// Out has the guest's whole patch only if Call returns nil. After any error, what
// it has is no patch, and the caller discards it. Call writes nothing more once it
// has returned, so it waits for a Write that runs.
type Diff struct {
	From  string // The full ID of a commit in the workspace.
	Out   io.Writer
	Limit int // The most bytes to take, at most MaxPatch.
}

// diff makes one workspaceDiff.
func (c *Control) diff(ctx context.Context, diff Diff, result *guestv1.WorkspaceDiffResult) error {
	ctx, cancel := context.WithTimeout(ctx, patchLimit)
	defer cancel()

	ctx, abort := context.WithCancel(ctx)
	defer abort()

	deadline, _ := ctx.Deadline()
	// The guest stops earlier, so that it can still say so.
	limit := max(time.Until(deadline)-answerSlack, time.Millisecond)

	incoming := newTransfer(diff.Out, min(diff.Limit, MaxPatch), abort)
	tunnelID := c.execs.expectTransfer(incoming)

	defer c.execs.open(tunnelID, transferPrefix+tunnelID) // The guest can't open it anymore.

	err := c.call(ctx, methodDiff, guestv1.WorkspaceDiffParams{
		UnderscoreMeta: &guestv1.Meta{
			TimeoutMs: new(int(limit / time.Millisecond)), Traceparent: nil, Tracestate: nil,
		},
		Tunnel: guestv1.TransferTunnel{Id: tunnelID}, From: diff.From,
	}, result)

	return incoming.finish(err, result.Bytes, result.Sha256)
}

// transfer is the host's end of a tunnel for the bytes of one call.
type transfer struct {
	abort func()        // ends the call
	over  chan struct{} // closes when the call is over

	mu    sync.Mutex // held while out gets something
	ended bool       // out gets nothing anymore
	out   io.Writer
	left  int // the bytes until the limit
	bytes int
	sum   hash.Hash
	// status is what the guest said behind the last byte. Without it, the
	// transfer isn't whole.
	status *guestv1.TransferStatus
	failed error // why the host gave up
}

// newTransfer is a transfer of at most limit bytes to out, of which none has come.
func newTransfer(out io.Writer, limit int, abort func()) *transfer {
	made := new(transfer)
	made.out, made.left, made.sum = out, limit, sha256.New()
	made.abort, made.over = abort, make(chan struct{})

	return made
}

// finish ends the transfer of a call whose answer names bytes and digest, or that
// failed with err. It returns nil only for a whole transfer.
func (t *transfer) finish(err error, bytes int, digest string) error {
	close(t.over)

	t.mu.Lock() // Waits for a write that runs.
	defer t.mu.Unlock()

	t.ended = true

	switch got := hex.EncodeToString(t.sum.Sum(nil)); {
	case t.failed != nil:
		return t.failed
	case err != nil:
		return err
	case t.status == nil: // An honest guest answers after the end of the tunnel.
		return ErrCutOff
	case t.status.Bytes != t.bytes || bytes != t.bytes || t.status.Sha256 != got || digest != got:
		return fmt.Errorf("%w: got %d bytes with %s, not %d with %s or %d with %s", ErrMismatch,
			t.bytes, got, t.status.Bytes, t.status.Sha256, bytes, digest)
	default:
		return nil
	}
}

// take passes on the next bytes, and reports whether the transfer goes on.
func (t *transfer) take(data []byte) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.ended || t.failed != nil {
		return false
	}

	if len(data) > t.left {
		t.failed = ErrTooLarge
		t.abort()

		return false
	}

	_, err := t.out.Write(data)
	if err != nil {
		t.failed = fmt.Errorf("store the transfer: %w", err)
		t.abort()

		return false
	}

	_, _ = t.sum.Write(data) // A hash never fails.
	t.left -= len(data)
	t.bytes += len(data)

	return true
}

// complete takes the guest's status, behind which the tunnel has ended.
func (t *transfer) complete(status guestv1.TransferStatus) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.status = &status
}

// transferStream serves the tunnel of a transfer. If it ends early, the call goes
// on, because the guest's answer can say why.
func (s *session) transferStream(writer http.ResponseWriter, request *http.Request) {
	entry := s.execs.open(request.Header.Get(tunnelHeader), request.URL.Path)
	if entry == nil {
		refuse(writer, http.StatusNotFound)

		return
	}

	writer.WriteHeader(http.StatusOK)

	if http.NewResponseController(writer).Flush() != nil {
		return
	}

	end := make(chan struct{})
	defer close(end)

	go func() {
		select {
		case <-entry.transfer.over:
			_ = request.Body.Close()
		case <-end:
		}
	}()

	if !s.readTransfer(request.Body, entry.transfer) {
		panic(http.ErrAbortHandler)
	}
}

// readTransfer reports whether the transfer is whole.
func (s *session) readTransfer(body io.ReadCloser, incoming *transfer) bool {
	for {
		frame, err := shared.ReadTransfer(body)

		switch {
		case errors.Is(err, shared.ErrMalformed):
			s.end(fmt.Errorf("%w: %w", ErrViolation, cut{err}))

			return false
		case err != nil:
			return false
		case frame.Channel == shared.Output:
			if !incoming.take(frame.Payload) {
				return false
			}

			continue
		}

		status, err := wirecheck.Decode[guestv1.TransferStatus](
			s.server.checker, "TransferStatus", frame.Payload,
		)
		if err != nil {
			s.end(fmt.Errorf("%w: %w", ErrViolation, cut{err}))

			return false
		}

		ended, more := atEnd(body)
		if more {
			s.end(fmt.Errorf("%w: %w", ErrViolation, errAfterEnd))
		}

		if ended {
			incoming.complete(status)
		}

		return ended
	}
}
