// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// renewRoute is the pattern of the route that renews what a supervisor has.
const renewRoute = "POST /v1/token"

// Routes returns the audience of the token of each route of the workload API, by its
// pattern. A route that isn't here can't be registered, and no caller gets past
// [Handler.Caller] to one.
func Routes() map[string]identity.Audience {
	return map[string]identity.Audience{
		renewRoute:       identity.AudienceWorkloadAPI,
		credentialsRoute: identity.AudienceWorkloadAPI,
		workspaceRoute:   identity.AudienceWorkloadAPI,
		ModelRoute:       identity.AudienceModels,
	}
}

// ErrProofRefused means that a token fails a check of its form, its signature, its
// end, its audience or its subject.
var ErrProofRefused = errors.New("the token isn't accepted")

// Proof is what a workload's token says.
type Proof struct {
	WorkloadID string
	// Instance is the number of the workload's instance, from 1 up.
	Instance uint64
	// VouchedAt is when a worker last vouched for the supervisor. It's zero in a
	// token without that time.
	VouchedAt time.Time
}

// Proofs checks what a caller of the workload API shows.
type Proofs interface {
	// Token checks a workload's token in the value of an Authorization header, for
	// the one audience of a route. A token that it doesn't accept is an
	// [ErrProofRefused], and any other error is a failure of the server.
	Token(
		ctx context.Context, authorization secrets.Bytes, audience identity.Audience,
	) (Proof, error)
}

// Instances is what the server's records say about the instance of a token.
type Instances interface {
	// Current fails with [workloads.ErrInstanceNotCurrent] unless the instance with
	// this number is the workload's newest, it hasn't ended, and a worker that
	// nobody has removed has claimed it.
	Current(ctx context.Context, workloadID string, number int64) (
		workloads.CurrentInstance, error)
	// Credentials returns the credentials of the workload of that instance. It fails
	// with [workloads.ErrClaimRefused] for one with a stop.
	Credentials(ctx context.Context, workloadID string, number int64) (
		[]workloads.Credential, error)
	// RecordWorkspace keeps what the workspace of the workload of that instance
	// started with. The first answer stays. It fails as Credentials does.
	RecordWorkspace(
		ctx context.Context, workloadID string, number int64,
		status workloads.WorkspaceStatus,
	) error
}

// Requests are those that are open for instances, which end with their instance.
type Requests interface {
	// EnterRequest adds a request of an instance to the open ones, under its ID. Its
	// context ends when the instance ends. Call done when the request is over.
	EnterRequest(ctx context.Context, instanceID string) (context.Context, func())
}

// Authority is what the authority does for the workload API.
type Authority interface {
	// WorkloadToken signs one token of a workload's instance.
	WorkloadToken(ctx context.Context, wanted identity.WorkloadToken) (identity.Token, error)
	// WorkloadCertificate signs a certificate with the ID of this workload for the
	// public key of the request, which is in PEM. It takes nothing else from the
	// request, and fails with [identity.ErrRequest] for one that it refuses.
	WorkloadCertificate(
		ctx context.Context, workloadID string, request secrets.Bytes,
	) (*x509.Certificate, error)
	// TrustBundle returns the current trust bundle in the SPIFFE format.
	TrustBundle(ctx context.Context) ([]byte, error)
}

// API is what the workload API needs.
type API struct {
	Proofs    Proofs
	Instances Instances
	Requests  Requests
	Models    Models
	Authority Authority
	// VouchClock is the clock that says how long ago a worker vouched.
	VouchClock func() time.Time
}

func (a *API) complete() bool {
	return a.Proofs != nil && a.Instances != nil && a.Requests != nil && a.Models != nil &&
		a.Authority != nil && a.VouchClock != nil
}

// instance is what Caller found out about the instance of a request's token.
type instance struct {
	id, projectID string
	number        int64
	vouchedAt     time.Time
	// profile is the LLM profile that the instance started with, or empty.
	profile string
}

// Caller says who makes a request on the workload API. It's the one check of a
// caller: the server of the mux has it as its Options.Caller, so it runs at each
// request, because an instance can end while a connection stays open. It checks the
// token, enters the request as one of the instance that the token names, and then
// checks the server's record of that instance. So the end of the instance also ends
// the request. The ID that it returns is the workload's. Nothing else in the request
// says who calls.
func (h *Handler) Caller(request *http.Request) (httpserver.Caller, error) {
	caller, err := h.identify(request)
	if err != nil && request.Pattern == ModelRoute {
		return caller, h.asModelRefusal(err)
	}

	return caller, err
}

// identify is [Handler.Caller] with each refusal as a problem.
func (h *Handler) identify(request *http.Request) (httpserver.Caller, error) {
	var caller httpserver.Caller

	audience, known := Routes()[request.Pattern]
	if !known {
		// A path without a route gets the same answer from any caller.
		return caller, problemdetails.New(http.StatusNotFound, "NotFound", "no such route")
	}

	values := request.Header.Values("Authorization")
	if len(values) != 1 {
		return caller, invalidToken()
	}

	ctx := request.Context()

	proof, err := h.api.Proofs.Token(ctx, secrets.NewBytes([]byte(values[0])), audience)

	switch {
	case errors.Is(err, ErrProofRefused):
		return caller, invalidToken()
	case err != nil:
		return caller, unavailable(err)
	case proof.Instance > math.MaxInt64:
		return caller, invalidToken()
	}

	// A token names its instance by number, and requests count under its ID, which
	// only the record has.
	number := int64(proof.Instance)

	named, err := h.current(ctx, proof.WorkloadID, number)
	if err != nil {
		return caller, err
	}

	// Enter first, and check the record after that. In the other order, the instance
	// can end between the two, and the request stays open.
	entered, done := h.api.Requests.EnterRequest(ctx, named.ID)

	// Not with entered: an end right now has to read as one, and not as a failure.
	current, err := h.current(ctx, proof.WorkloadID, number)
	if err != nil {
		done()

		return caller, err
	}

	caller.ID, caller.Instance = proof.WorkloadID, proof.Instance
	caller.Detail = instance{
		id: current.ID, number: number, projectID: current.ProjectID,
		vouchedAt: proof.VouchedAt, profile: current.LLMProfile,
	}
	caller.Bound, caller.Release = request.WithContext(entered), done

	return caller, nil
}

// current is the record of the instance that a token names, or the refusal.
func (h *Handler) current(
	ctx context.Context, workloadID string, number int64,
) (workloads.CurrentInstance, error) {
	current, err := h.api.Instances.Current(ctx, workloadID, number)

	switch {
	case errors.Is(err, workloads.ErrInstanceNotCurrent):
		return current, problemdetails.New(http.StatusForbidden, "InstanceNotCurrent",
			"the token's instance has ended, a newer one has its place, or no worker holds it")
	case err != nil:
		return current, unavailable(err)
	}

	return current, nil
}

func invalidToken() error {
	return problemdetails.New(http.StatusUnauthorized, "InvalidToken",
		"the request needs one token of a workload that this route accepts now")
}

func notCurrent() error {
	return problemdetails.New(http.StatusForbidden, "InstanceNotCurrent",
		"the token's instance has ended, a newer one has its place, or no worker holds it")
}

// unavailable answers a request whose caller the server can't check. cause goes to
// the log, and has no token in it.
func unavailable(cause error) error {
	answer := problemdetails.New(http.StatusServiceUnavailable, "DatabaseUnavailable",
		"the server can't check the request for now: send the same request again")

	return fmt.Errorf("%w: %w", answer, cause)
}
