// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// The worker gets what a supervisor needs for the workload API right before it starts
// it, and gives it to the supervisor over the pipe whose end says that the worker is
// gone.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadfaults "go.tbhb.dev/afakt/internal/modules/workloads/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/retry"
)

const (
	// The first wait after a try for a token that failed. Each one that follows is
	// twice as long, up to the longest.
	firstPause, longestPause = time.Second, 8 * time.Second
	// accessLimit is how long the worker's document may take to reach a supervisor.
	accessLimit = 10 * time.Second
	// accessTries is more tries than fit into the time for a boot, so that the time
	// ends them.
	accessTries = 100
)

var errNoAccess = errors.New("the server gave no token for the supervisor in the time of the boot")

// Reissue asks the server once for what the supervisor of an instance needs. It fails
// with [workloads.ErrInstanceEnded], [workloads.ErrRunSuperseded],
// [workloads.ErrRemoved] or a [workloads.RefusalError] for an instance that mustn't
// boot here, and with any other error when another try can succeed.
type Reissue func(ctx context.Context) (handover.Access, error)

// access asks for what the supervisor of the instance needs. While the server doesn't
// answer, it asks again until the time for the boot is over. It looks for a reason to
// end before each try and after the last, so that no supervisor starts for an instance
// that has one.
func (p Provider) access(
	ctx context.Context, instance workloads.Folder, claim claimed, reissue Reissue,
) (handover.Access, error) {
	var none, given handover.Access

	limit := cmp.Or(p.launch, launchLimit)
	tries := retry.Options{
		Operation: "vmprovider.access",
		Subject:   claim.Instance,
		Limit:     limit,
		Tries:     accessTries,
		FirstWait: firstPause, LongestWait: longestPause,
		Again:    []faults.FailureMode{workloadfaults.CredentialDeliveryBreaks()},
		Reporter: faults.LogReporter{Log: slog.Default()},
	}

	err := retry.Retry(ctx, tries, func(ctx context.Context) error {
		err := p.lastCheck(instance, claim)
		if err != nil {
			return err
		}

		given, err = reissue(ctx)
		if err == nil || mustNotBoot(err) {
			return err
		}

		return faults.Wrap(workloadfaults.CredentialDeliveryBreaks(), "", err)
	})

	switch {
	case err == nil:
		return given, p.lastCheck(instance, claim)
	case ctx.Err() != nil:
		return none, errors.Join(context.Cause(ctx))
	case mustNotBoot(err):
		return none, fmt.Errorf("%w: %w", errNotDue, err)
	default:
		return none, fmt.Errorf("%w: %w", errNoAccess, err)
	}
}

// mustNotBoot says whether an answer to [Reissue] forbids the boot. The worker's next
// report then says what happened.
func mustNotBoot(err error) bool {
	_, refused := errors.AsType[workloads.RefusalError](err)

	return refused || errors.Is(err, workloads.ErrInstanceEnded) ||
		errors.Is(err, workloads.ErrRunSuperseded) || errors.Is(err, workloads.ErrRemoved)
}

// give writes the document into the pipe of the supervisor that has started. A
// supervisor that gets none ends without a boot, and the worker's log says why.
func (p Provider) give(ctx context.Context, handle *guest, given handover.Access) {
	// The supervisor has the only end that reads from now on, so that a write fails
	// once it's gone.
	_ = p.life.Close()

	once := retry.Options{
		Operation: "vmprovider.give", Subject: handle.dir, Limit: accessLimit, Tries: 1,
		Reporter: faults.LogReporter{Log: slog.Default()},
	}

	err := retry.Call(context.WithoutCancel(ctx), once, func(context.Context) error {
		// A write to a pipe ends by itself once the supervisor is gone.
		return faults.Wrap(
			workloadfaults.CredentialDeliveryBreaks(), "", given.Encode(handle.life),
		)
	})
	if err != nil {
		_ = handle.life.Close()
	}
}

// fromWorker takes what the worker that started the supervisor gives over their pipe:
// first the document for the workload API, and then the pipe's end, which says that the
// worker is gone. Without the whole document in time, nothing boots.
func fromWorker(client Client, stopping *halt) (attachment, error) {
	life := osdrivers.InheritedPipe(client.Pipe)

	return fromPipe(life, client, stopping)
}

func fromPipe(life *os.File, client Client, stopping *halt) (attachment, error) {
	given, err := handover.ReceiveAccess(life, accessLimit)
	if err != nil {
		return attachment{}, err
	}

	attached := attachClient(life, client, stopping)
	attached.access = given

	return attached, nil
}
