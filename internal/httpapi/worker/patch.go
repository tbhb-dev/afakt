// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The route of the workspace patch, which gets longer than the other routes to
// arrive.

package worker

import (
	"context"
	"errors"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
)

const (
	// slowLink is the slowest link, in bytes a second, over which a patch of
	// patchLimit has to arrive: 512 kbit/s.
	slowLink = 64 << 10
	// patchReadLimit is how long a patch gets to arrive, in place of the server's
	// limit: 128 seconds.
	patchReadLimit = patchLimit / slowLink * time.Second
)

var errNoControl = errors.New("a patch ran without the control of its request")

// StoreInstancePatch stores the workspace patch of a claimed instance.
func (h *Handler) StoreInstancePatch(
	ctx context.Context, request StoreInstancePatchRequestObject,
) (StoreInstancePatchResponseObject, error) {
	params := request.Params

	claim, err := claimOf(ctx, request.Id, params.Run, params.Reservation)
	if err != nil {
		return nil, err
	}

	upload := workloads.PatchUpload{Claim: claim, Digest: params.Digest}

	err = h.patches.AdmitPatch(ctx, upload)
	if err != nil {
		return nil, failure(err, "")
	}

	// Only now, so that nobody else can hold a request open longer.
	err = allowSlowPatch(ctx)
	if err != nil {
		return nil, err
	}

	err = h.patches.StorePatch(ctx, upload, request.Body)
	if err != nil {
		return nil, failure(err, "")
	}

	return StoreInstancePatch200JSONResponse{}, nil
}

type patchControlKey struct{} // Holds the [http.ResponseController] of a patch.

// allowSlowPatch gives the body of a patch [patchReadLimit] from now to arrive, and the
// answer the server's usual time after that. Without the second, the server would reset
// the request at its limit for an answer, while the patch still arrives.
func allowSlowPatch(ctx context.Context) error {
	control, ok := ctx.Value(patchControlKey{}).(*http.ResponseController)
	if !ok {
		return errNoControl
	}

	until := time.Now().Add(patchReadLimit)

	return errors.Join(
		control.SetReadDeadline(until),
		control.SetWriteDeadline(until.Add(httpserver.Timeout)),
	)
}
