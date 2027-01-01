// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"bytes"
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// patchCall names the one diff of a boot to the guest.
const patchCall = "patch"

// Patch has the guest make a patch from the commit to the files of the
// workspace, and gives it only if it's whole: its size and digest are those that
// the guest names for it.
func (c *containers) Patch(ctx context.Context, from string) ([]byte, error) {
	guest, err := c.session(ctx)
	if err != nil {
		return nil, err
	}

	var patch bytes.Buffer

	_, err = guest.Diff(ctx, guestclient.Patch{
		ID: patchCall, From: from, Out: &patch, Limit: workloads.MaxPatch,
	})
	if errors.Is(err, guestclient.ErrPatchTooLarge) {
		return nil, &workloads.GuestError{
			Kind: workloads.GuestResourceExhausted, Reason: workloads.PatchTooLargeReason,
			Err: words(workloads.ErrPatchTooLarge.Error()),
		}
	}

	if err != nil {
		return nil, refused(err)
	}

	return patch.Bytes(), nil
}
