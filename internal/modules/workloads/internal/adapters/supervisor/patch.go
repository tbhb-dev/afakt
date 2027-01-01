// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"io"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

// Patch writes the patch from the commit to the files of the workspace to out,
// without reading it. After an error, what out has is no patch.
func (s *session) Patch(ctx context.Context, from string, out io.Writer) error {
	return s.orders.patch(ctx, from, out)
}

func (o *orders) patch(ctx context.Context, from string, out io.Writer) error {
	response, err := o.client.MakePatch(ctx, api.PatchOrder{From: from})
	if err != nil || response == nil {
		return lost(ctx, err)
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode == http.StatusOK {
		_, err = io.Copy(out, response.Body)
		if err != nil {
			return lost(ctx, err)
		}

		return nil
	}

	// Any other answer is a refusal, as for the other orders.
	err = o.carry(ctx, nil, func(context.Context) (*http.Response, error) { return response, nil })

	refused, found := errors.AsType[*control.GuestError](err)
	if found && refused.Data.Reason == workloads.PatchTooLargeReason {
		return workloads.ErrPatchTooLarge
	}

	return err
}
