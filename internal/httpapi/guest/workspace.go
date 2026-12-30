// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"sync/atomic"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// maxTransfers is the most transfers whose status the host hasn't asked for.
const maxTransfers = 16

var (
	errNoTransfer = errors.New("no transfer has this id")
	errShort      = errors.New("the bundle has fewer bytes than its size")
	errLong       = errors.New("the bundle has more bytes than its size")
)

// Checkout checks a commit of the bundle in the body out. Canceling it ends the body too.
func (h *Handler) Checkout(
	writer http.ResponseWriter,
	request *http.Request,
	params CheckoutParams,
) {
	err := checkCheckout(params)
	if err != nil {
		fail(writer, err)

		return
	}

	reply := new(stream)
	reply.writer = writer

	spec := ordinary(checkoutLimit)
	spec.id, spec.settles = params.Id, true

	result, err := h.run(request.Context(), spec, func(ctx context.Context) (any, error) {
		defer context.AfterFunc(ctx, reply.interruptRead)()

		commit, err := h.guest.Checkout(ctx, workloads.GuestCheckout{
			ID: params.Id, Format: string(params.Format), Commit: params.Commit, Size: params.Size,
		}, &exactly{from: request.Body, left: params.Size})

		return CheckoutResult{Commit: commit}, err
	})

	reply.end()

	_ = answer(writer, result, err) // The host has the failure in its answer.
}

// exactly reads a body of left bytes, and fails if it has more or fewer.
type exactly struct {
	from io.Reader
	left int64
}

func (e *exactly) Read(data []byte) (int, error) {
	if e.left == 0 {
		return e.ended()
	}

	count, err := e.from.Read(data[:min(int64(len(data)), e.left)])
	e.left -= int64(count)

	switch {
	case errors.Is(err, io.EOF) && e.left > 0:
		return count, errShort
	case errors.Is(err, io.EOF):
		return count, io.EOF
	case err != nil:
		return count, fmt.Errorf("read the bundle: %w", err)
	default:
		return count, nil
	}
}

// ended is the end of a bundle that has all its bytes, unless more follow.
func (e *exactly) ended() (int, error) {
	var one [1]byte

	count, err := e.from.Read(one[:])

	switch {
	case count > 0:
		return 0, errLong
	case errors.Is(err, io.EOF):
		return 0, io.EOF
	case err != nil:
		return 0, fmt.Errorf("read the bundle: %w", err)
	default:
		return 0, nil
	}
}

// transfer is what a diff carried, or why it failed.
type transfer struct {
	status TransferStatus
	failed error
}

// patch is the answer of a diff. Its headers leave with its first bytes, so that a diff which fails before them
// answers with the reason.
type patch struct {
	stream

	started atomic.Bool
	bytes   int
	sum     hash.Hash
}

func (p *patch) Write(data []byte) (int, error) {
	p.writing.Lock()
	defer p.writing.Unlock()

	p.mu.Lock()
	over := p.over
	p.mu.Unlock()

	if over {
		return 0, errLost
	}

	if !p.started.Swap(true) {
		err := begin(p.writer, "application/octet-stream")
		if err != nil {
			return 0, err
		}
	}

	count, err := p.writer.Write(data)
	_, _ = p.sum.Write(data[:count]) // A hash never fails.
	p.bytes += count

	if err == nil {
		err = http.NewResponseController(p.writer).Flush()
	}

	if err != nil {
		return count, fmt.Errorf("send the patch: %w", err)
	}

	return count, nil
}

// cutShort ends a write that waits for a host which doesn't read, and would outlast the call.
func (p *patch) cutShort() {
	if p.started.Load() {
		p.interrupt((*http.ResponseController).SetWriteDeadline)
	}
}

// Diff streams a patch of the workspace, and keeps what it carried until the host asks.
func (h *Handler) Diff(writer http.ResponseWriter, request *http.Request) {
	var params Diff
	if !accept(writer, request, &params, checkDiff) {
		return
	}

	out := new(patch)
	out.writer, out.sum = writer, sha256.New()

	spec := ordinary(diffLimit)
	spec.id, spec.settles = params.Id, true

	result, err := h.run(request.Context(), spec, func(ctx context.Context) (any, error) {
		defer context.AfterFunc(ctx, out.cutShort)()

		return h.guest.Diff(ctx, params.From, out)
	})

	out.end()

	diff, _ := result.(workloads.GuestDiff)
	h.keep(params.Id, transfer{status: status(diff, out), failed: err})

	switch {
	case err != nil && out.started.Load():
		panic(http.ErrAbortHandler) // The patch is broken off, and the transfer's status says why.
	case err != nil:
		fail(writer, err)
	case !out.started.Load():
		_ = begin(writer, "application/octet-stream") // an empty patch
	}
}

func status(diff workloads.GuestDiff, out *patch) TransferStatus {
	nested := []string{}
	size := 0

	// The list stops early when it gets too long for the answer.
	for _, folder := range diff.NestedRepositories {
		size += len(folder)
		if size > maxAnswer/2 {
			break
		}

		nested = append(nested, folder)
	}

	return TransferStatus{
		Bytes: out.bytes, Sha256: hex.EncodeToString(out.sum.Sum(nil)),
		NestedRepositories: nested, IgnoredNewFiles: diff.IgnoredNewFiles,
	}
}

// keep holds the status of a transfer, and drops any other one if it holds too many.
func (h *Handler) keep(callID string, done transfer) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for other := range h.transfers {
		if len(h.transfers) < maxTransfers {
			break
		}

		delete(h.transfers, other)
	}

	h.transfers[callID] = done
}

// TransferStatus says what a diff carried, or why it failed. It answers once.
func (h *Handler) TransferStatus(writer http.ResponseWriter, _ *http.Request, callID TaskId) {
	h.mu.Lock()
	done, found := h.transfers[callID]
	delete(h.transfers, callID)
	h.mu.Unlock()

	if !found {
		fail(writer, failure(workloads.GuestNotFound, "no_transfer", errNoTransfer))

		return
	}

	_ = answer(writer, done.status, done.failed) // The host has the failure in its answer.
}
