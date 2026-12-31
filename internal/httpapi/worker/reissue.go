// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/typeid"
	api "go.tbhb.dev/afakt/sdk/go/worker"
)

const reissueRoute = "POST /v1/workload-instances/{id}/reissue"

// Instances says whether a worker may get a token for an instance.
type Instances interface {
	// Vouch returns what a token of the instance names. It fails with
	// [workloads.ErrRunSuperseded] for a run that's older than the latest
	// report's, with [workloads.ErrInstanceEnded] for an instance that this worker
	// had claimed and that has ended, and with [workloads.ErrClaimRefused] for
	// every other one that it refuses.
	Vouch(ctx context.Context, workerID string, run int64, instanceID string) (
		workloads.Vouched, error)
}

// Reissued is what the record of a token for a supervisor has. It has no token.
type Reissued struct {
	WorkerID, InstanceID string
	// TokenJTI is the token's jti, which is for records only.
	TokenJTI string
	// Address is the caller's IP address.
	Address string
}

// ReissueWorkloadInstanceToken gives a worker a token for the supervisor of an
// instance that it has claimed, with the time at which it vouched. Only this route
// gives a supervisor its first token.
func (h *Handler) ReissueWorkloadInstanceToken(
	ctx context.Context, request ReissueWorkloadInstanceTokenRequestObject,
) (ReissueWorkloadInstanceTokenResponseObject, error) {
	who, ok := ctx.Value(provenKey{}).(proven)
	if !ok {
		return nil, errNotProven
	}

	instanceID, err := typeid.Parse("workload_instance", request.Id)
	if err != nil || instanceID != request.Id {
		return nil, noInstance()
	}

	vouched, err := h.join.Instances.Vouch(
		ctx, who.workerID, int64(request.Body.Run), instanceID,
	)
	if err != nil {
		return nil, unvouched(err)
	}

	if vouched.Number < 1 {
		return nil, errNoNumber
	}

	token, err := h.join.Authority.WorkloadToken(ctx, identity.WorkloadToken{
		WorkloadID: vouched.WorkloadID, Instance: uint64(vouched.Number),
		Audience: identity.AudienceWorkloadAPI, VouchedAt: h.join.VouchClock(),
	})
	if err != nil {
		return nil, noToken(err)
	}

	bundle, err := h.join.Authority.TrustBundle(ctx)
	if err != nil {
		return nil, noToken(err)
	}

	// The token has its record before it leaves.
	err = h.join.Audit.Reissued(ctx, Reissued{
		WorkerID: who.workerID, InstanceID: instanceID,
		TokenJTI: token.ID, Address: who.address,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", unrecorded(), err)
	}

	return ReissueWorkloadInstanceToken200JSONResponse{
		Body: api.ReissueAnswer{
			Token:             api.SignedToken(token.Value.Reveal()),
			ExpiresInSeconds:  int(identity.WorkloadAPITokenLifetime / time.Second),
			TrustBundle:       bundle,
			WorkloadAPIOrigin: h.join.WorkloadAPIOrigin,
		},
		Headers: ReissueWorkloadInstanceToken200ResponseHeaders{CacheControl: "no-store"},
	}, nil
}

var errNoNumber = errors.New("the instance has no number")

func noInstance() error {
	return problemdetails.New(http.StatusNotFound, "NotFound", "no such instance")
}

// unvouched answers an error of [Instances.Vouch]. An instance of another worker
// gets the same answer as one that doesn't exist.
func unvouched(err error) error {
	switch {
	case errors.Is(err, workloads.ErrRunSuperseded):
		return problemdetails.New(http.StatusConflict, "RunSuperseded",
			"a newer run of this worker has reported")
	case errors.Is(err, workloads.ErrInstanceEnded):
		return problemdetails.New(http.StatusForbidden, "InstanceEnded",
			"the instance has ended")
	case errors.Is(err, workloads.ErrClaimRefused):
		return noInstance()
	default:
		answer := problemdetails.New(http.StatusServiceUnavailable, "DatabaseUnavailable",
			"the server can't read the instance for now: send the same request again")

		return fmt.Errorf("%w: %w", answer, err)
	}
}

func noToken(cause error) error {
	answer := problemdetails.New(http.StatusServiceUnavailable, "SigningFailed",
		"the server has no token for now: send the same request again")

	return fmt.Errorf("%w: %w", answer, cause)
}

// LogValue returns what a log may have of the answer, without the token. fmt shows
// [secret] for it by itself.
func (r ReissueWorkloadInstanceToken200JSONResponse) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Any("body", r.Body.LogValue()),
		slog.String("cacheControl", r.Headers.CacheControl),
	)
}
