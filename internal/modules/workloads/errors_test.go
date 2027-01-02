// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

func TestRefusalError(t *testing.T) {
	t.Parallel()

	var refused error = workloads.RefusalError{Answer: "not-found"}

	if !strings.HasSuffix(refused.Error(), ": not-found") {
		t.Errorf("got %q", refused.Error())
	}
}

func TestGuestErrorPreservesCause(t *testing.T) {
	t.Parallel()

	cause := workloads.ErrStopped
	err := &workloads.GuestError{Kind: workloads.GuestCanceled, Reason: "canceled", Err: cause}

	if !errors.Is(err, cause) || err.Error() != cause.Error() {
		t.Errorf("guest error %q should wrap %q", err, cause)
	}
}

type sentinel struct {
	err  error
	text string
}

// comparableSentinels has each sentinel error of the type Error with its text.
func comparableSentinels() []sentinel {
	return []sentinel{
		{workloads.ErrStopped, "workload stopped"},
		{workloads.ErrUnsupported, "unsupported workload operation"},
		{workloads.ErrImage, "workload image not ready"},
		{
			workloads.ErrUnsaved,
			"guest stopped before it saved its " +
				"disks: unwritten data is lost",
		},
		{
			workloads.ErrFilesLeft,
			"workload stopped, but not all its files were deleted",
		},
		{
			workloads.ErrManaged,
			"it's a workload from the server, so " +
				"--local commands don't reach it",
		},
		{
			workloads.ErrNotCheckedOut,
			"the repository wasn't checked out, so " +
				"the command didn't start",
		},
		{workloads.ErrWorkloadNotFound, "no such workload"},
		{workloads.ErrWorkerPlatform, "this platform doesn't support a named worker"},
		{
			workloads.ErrWorkerNoLaunches,
			"named workers on Linux report, " +
				"but take no launches yet",
		},
		{workloads.ErrNoRepository, "the launch has no repository"},
		{workloads.ErrNoImageToken, "image-token-missing"},
		{workloads.ErrImageNotFound, "image-not-found"},
		{workloads.ErrImageRefused, "image-token-refused"},
		{workloads.ErrImageUnsigned, "image-not-signed"},
		{workloads.ErrImagePull, "image-pull-failed"},
		{workloads.ErrImageUnreachable, "image-registry-unreachable"},
		{workloads.ErrImageProcessor, "image-for-other-processor"},
		{
			workloads.ErrPrivateTarget,
			"needs a private IPv4 address (10.0.0.0/8, 172.16.0.0/12, or " +
				"192.168.0.0/16) and a port, such as 10.0.0.5:5432",
		},
		{workloads.ErrContentTooLarge, "content-too-large"},
		{workloads.ErrContentSize, "content-size-mismatch"},
		{workloads.ErrContentDigest, "content-digest-mismatch"},
		{workloads.ErrContentBusy, "content-writes-busy"},
		{workloads.ErrContentStoreFull, "content-store-full"},
		{workloads.ErrContentStoreUnavailable, "content-store-unavailable"},
		{workloads.ErrContentDamaged, "content-damaged"},
		{workloads.ErrContentNotAvailable, "content-not-available"},
		{workloads.ErrInvalidContentHold, "invalid-content-hold"},
		{workloads.ErrInputRefused, "input-not-accepted"},
		{workloads.ErrNoInput, "no-input"},
		{workloads.ErrOutputRefused, "output-not-accepted"},
		{workloads.ErrOutputConflict, "output-conflict"},
		{workloads.ErrOutputOffset, "output-offset-past-end"},
	}
}

// valueSentinels has each of the other sentinel errors with its text.
func valueSentinels() []sentinel {
	return []sentinel{
		{workloads.ErrWorkerNotFound, "worker not found"},
		{workloads.ErrStale, "worker changed"},
		{workloads.ErrRemoved, "worker removed"},
		{workloads.ErrRunSuperseded, "a newer run of the worker has reported"},
		{workloads.ErrInvalidLabel, "invalid label change"},
		{workloads.ErrNoLabel, "no such label"},
		{workloads.ErrTooManyLabels, "too many labels"},
		{workloads.ErrImageNotResolved, "the instance's image has no digest"},
		{workloads.ErrHasWorkloads, "the worker still has workloads"},
		{workloads.ErrClaimRefused, "the worker doesn't hold this instance's claim"},
		{workloads.ErrNameInUse, "worker name in use"},
	}
}

// Safety: no two sentinel errors are one, and each keeps the text that callers
// and the API's answers have.
func TestSentinelsStayApart(t *testing.T) {
	t.Parallel()

	sentinels := append(comparableSentinels(), valueSentinels()...)

	for first, one := range sentinels {
		if one.err.Error() != one.text {
			t.Errorf("got %q, want %q", one.err, one.text)
		}

		for second, other := range sentinels {
			if first != second && errors.Is(one.err, other.err) {
				t.Errorf("%q is also %q", one.err, other.err)
			}
		}
	}
}

func TestHasWorkloadsError(t *testing.T) {
	t.Parallel()

	var refused error = &workloads.HasWorkloadsError{Held: workloads.Held{Workloads: nil, Total: 3}}

	if !errors.Is(refused, workloads.ErrHasWorkloads) ||
		refused.Error() != "the worker still has workloads: 3" {
		t.Errorf("got %q", refused)
	}
}
