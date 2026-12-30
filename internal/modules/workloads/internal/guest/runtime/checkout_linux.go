// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"reflect"

	_ "embed"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/hostconn"
)

// The checkout's scripts. repositoryScript is the host's own, and a test keeps
// the two files equal.
var (
	//go:embed checkout-before.sh
	beforeScript string
	//go:embed repository.sh
	repositoryScript string
	//go:embed checkout-verify.sh
	verifyScript string
)

// The exit statuses that say why a step of the checkout failed. Any other but 0
// says nothing more.
const (
	statusNoGit       = 90
	statusUnusable    = 91
	statusWrongCommit = 92
	// The launcher's status for a program that the image lacks.
	statusNoShell = 127
)

// bundleFile is where repository.sh puts the bundle, below the workspace.
const bundleFile = ".git/copy.bundle"

var (
	errStopping   = errors.New("the guest is shutting down")
	errShort      = errors.New("the bundle is too short")
	errLong       = errors.New("the bundle is too long")
	errUnfinished = errors.New("the checkout didn't finish")
)

// checkout is the one checkout of a boot.
type checkout struct {
	params guestv1.WorkspaceCheckoutParams // without _meta
	stop   context.CancelCauseFunc
	done   chan struct{} // closes once nothing of it runs, and err is set
	err    error
}

func (c *checkout) running() bool {
	if c == nil {
		return false
	}

	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

func (c *checkout) failed() bool { return c != nil && !c.running() && c.err != nil }

// WorkspaceCheckout checks the commit of the host's bundle out in the empty
// workspace, before the container starts. The bundle is the input of the task
// that Serve gets. It returns once nothing of the checkout runs, also after ctx
// has ended. After a failure, the container never starts. A repeat of the call
// gets the first one's answer.
func (w *Workload) WorkspaceCheckout(
	ctx context.Context, params guestv1.WorkspaceCheckoutParams,
) (guestv1.WorkspaceCheckoutResult, error) {
	var none guestv1.WorkspaceCheckoutResult

	params.UnderscoreMeta = nil // A repeat can have another time limit.

	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)

	current, first, err := w.claim(params, stop)
	if err != nil {
		return none, err
	}

	if first {
		defer w.starts.Done()
		defer close(current.done)

		current.err = w.checkOut(ctx, stop, params)
	} else {
		select {
		case <-current.done:
		case <-ctx.Done():
			return none, verdict(ctx, 0, ctx.Err(), "")
		}
	}

	if current.err != nil {
		return none, current.err
	}

	return guestv1.WorkspaceCheckoutResult{Commit: params.Commit}, nil
}

// claim returns the checkout that answers params, and whether the caller has to
// run it, which Stop then waits for.
func (w *Workload) claim(
	params guestv1.WorkspaceCheckoutParams, stop context.CancelCauseFunc,
) (*checkout, bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	switch {
	case w.stopped:
		return nil, false, refused(guestv1.ErrorCodeUnavailable, "shutting_down")
	case w.checkout != nil && reflect.DeepEqual(w.checkout.params, params):
		return w.checkout, false, nil
	case w.checkout != nil:
		return nil, false, refused(guestv1.ErrorCodeAlreadyExists, "checkout_exists")
	case w.container == nil:
		return nil, false, refused(guestv1.ErrorCodeNotFound, "no_such_container")
	case w.started:
		return nil, false, refused(guestv1.ErrorCodeFailedPrecondition, "container_started")
	}

	w.checkout = &checkout{params, stop, make(chan struct{}), errUnfinished}
	w.starts.Add(1)

	return w.checkout, true, nil
}

// checkOut runs the checkout, and returns once no process, container or
// temporary file of it is left.
func (w *Workload) checkOut(
	ctx context.Context, stop context.CancelCauseFunc, params guestv1.WorkspaceCheckoutParams,
) error {
	// Nothing else runs, so this holds until the checkout writes.
	entries, err := os.ReadDir(w.Workspace)
	if err != nil {
		return verdict(ctx, 0, fmt.Errorf("read the workspace: %w", err), "")
	}

	if len(entries) > 0 {
		return refused(guestv1.ErrorCodeFailedPrecondition, "workspace_not_empty")
	}

	task, err := w.newCheckoutTask(params, stop)
	if err != nil {
		return verdict(ctx, 0, err, "")
	}

	status, err := w.checkoutSteps(ctx, params, task)
	if err == nil && status == 0 && !task.input.whole() {
		err = errShort
	}

	answer := verdict(ctx, status, err, task.printed.text())
	task.finish(status, context.Cause(ctx) == nil)

	if answer != nil {
		removeBundle(w.Workspace)
	}

	return answer
}

// verdict is the answer for a checkout whose last script ended with status, or
// that failed with err: nil, or an error with a fixed reason and, as its text,
// the end of what the scripts printed.
func verdict(ctx context.Context, status int, err error, printed string) error {
	cause := context.Cause(ctx)

	var why fault

	switch {
	case cause != nil:
		why = cut(cause)
	case err != nil:
		slog.Warn("a checkout failed", "error", err)

		why, printed = otherFault(), cmp.Or(printed, escaped([]byte(err.Error())))
	case status == 0:
		return nil
	default:
		why = cmp.Or(statusFaults()[status], otherFault())
	}

	text := diagnosis(cmp.Or(printed, why.reason))

	return &hostconn.CallError{Code: why.code, Reason: why.reason, Err: text}
}

// diagnosis is the text of a checkout's error: what its scripts printed.
type diagnosis string

func (d diagnosis) Error() string { return string(d) }

// fault is the fixed part of a checkout's error.
type fault struct {
	code   guestv1.ErrorCode
	reason string
}

// otherFault is the fault without a more precise one.
func otherFault() fault { return fault{guestv1.ErrorCodeInternal, "checkout_failed"} }

// cut is the fault of a checkout whose context ended for cause.
func cut(cause error) fault {
	switch {
	case errors.Is(cause, errStopping):
		return fault{guestv1.ErrorCodeUnavailable, "shutting_down"}
	case errors.Is(cause, errShort):
		return fault{guestv1.ErrorCodeInvalidParams, "bundle_too_short"}
	case errors.Is(cause, errLong):
		return fault{guestv1.ErrorCodeInvalidParams, "bundle_too_long"}
	case errors.Is(cause, context.DeadlineExceeded):
		return fault{guestv1.ErrorCodeDeadlineExceeded, "deadline_exceeded"}
	default:
		return fault{guestv1.ErrorCodeCancelled, "canceled"}
	}
}

// statusFaults are the faults that a step's exit status says.
func statusFaults() map[int]fault {
	return map[int]fault{
		statusNoShell:     {guestv1.ErrorCodeFailedPrecondition, "no_shell"},
		statusNoGit:       {guestv1.ErrorCodeFailedPrecondition, "no_git"},
		statusUnusable:    {guestv1.ErrorCodeInvalidParams, "bundle_unusable"},
		statusWrongCommit: {guestv1.ErrorCodeInvalidParams, "wrong_commit"},
	}
}

// removeBundle deletes what a failed checkout left of the bundle. No process of
// it runs anymore. os.Root keeps a link in the workspace from leading outside.
func removeBundle(workspace string) {
	root, err := os.OpenRoot(workspace)
	if err == nil {
		err = root.Remove(bundleFile)
		_ = root.Close()
	}

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("a failed checkout left its bundle", "error", err)
	}
}
