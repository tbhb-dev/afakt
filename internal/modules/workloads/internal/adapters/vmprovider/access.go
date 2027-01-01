// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// The worker gets what a supervisor needs for the workload API right before it starts
// it.

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadfaults "go.tbhb.dev/afakt/internal/modules/workloads/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/retry"
)

// More tries than fit into the time for a boot, even with the shortest waits, so that
// the time ends them and not their number.
const accessTries = 40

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
	reporter faults.Reporter,
) (handover.Access, error) {
	var none, given handover.Access

	away := workloadfaults.CredentialDeliveryBreaks()
	limits := retry.Options{
		Operation: "vmprovider.reissue", Subject: instance.InstanceID,
		Limit: cmp.Or(p.launch, launchLimit), Tries: accessTries,
		Again: []faults.FailureMode{away}, Reporter: reporter,
	}

	err := retry.Retry(ctx, limits, func(ctx context.Context) error {
		err := p.lastCheck(instance, claim)
		if err != nil {
			return err
		}

		given, err = reissue(ctx)
		if mustNotBoot(err) {
			return fmt.Errorf("%w: %w", errNotDue, err)
		}

		return faults.Wrap(away, instance.InstanceID, err)
	})

	switch fault, _ := faults.Of(err); {
	case err == nil:
		return given, p.lastCheck(instance, claim)
	case ctx.Err() != nil:
		return none, errors.Join(context.Cause(ctx))
	case fault == away:
		err = fmt.Errorf("%w: %w", errNoAccess, err)
	}

	return none, err
}

// mustNotBoot says whether an answer to [Reissue] forbids the boot. The worker's next
// report then says what happened.
func mustNotBoot(err error) bool {
	_, refused := errors.AsType[workloads.RefusalError](err)

	return refused || errors.Is(err, workloads.ErrInstanceEnded) ||
		errors.Is(err, workloads.ErrRunSuperseded) || errors.Is(err, workloads.ErrRemoved)
}
