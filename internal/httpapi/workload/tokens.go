// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	sdk "go.tbhb.dev/afakt/sdk/go/workload"
)

var errNotProven = errors.New("a route of the workload API ran without its proof")

// IssueWorkloadTokens gives the supervisor of an instance new tokens, a new
// certificate, or both. Every name in them comes from its token and the server's
// records. One refused audience refuses the whole request.
func (h *Handler) IssueWorkloadTokens(
	ctx context.Context, request IssueWorkloadTokensRequestObject,
) (IssueWorkloadTokensResponseObject, error) {
	caller, _ := httpserver.CallerFrom(ctx)

	who, proven := caller.Detail.(instance)
	if !proven {
		return nil, errNotProven
	}

	if who.vouchedAt.IsZero() ||
		h.api.VouchClock().Sub(who.vouchedAt) > identity.SupervisorRenewalLimit {
		return nil, problemdetails.New(http.StatusUnauthorized, "VouchTooOld",
			"no worker has vouched for this supervisor in the last 24 hours: ask the worker")
	}

	audiences, err := wanted(request.Body, who)
	if err != nil {
		return nil, err
	}

	var certificate *string

	if csr := request.Body.CertificateRequest; csr != nil {
		certificate, err = h.certificate(ctx, caller.ID, string(*csr))
		if err != nil {
			return nil, err
		}
	}

	tokens, err := h.tokens(ctx, caller, who, audiences)
	if err != nil {
		return nil, err
	}

	bundle, err := h.api.Authority.TrustBundle(ctx)
	if err != nil {
		return nil, unsigned(err)
	}

	return IssueWorkloadTokens200JSONResponse{
		Body:    sdk.TokenAnswer{Certificate: certificate, Tokens: tokens, TrustBundle: bundle},
		Headers: IssueWorkloadTokens200ResponseHeaders{CacheControl: "no-store"},
	}, nil
}

// tokens has the authority sign one token for each audience, of the instance that
// the caller's token names.
func (h *Handler) tokens(
	ctx context.Context, caller httpserver.Caller, who instance, audiences []identity.Audience,
) ([]sdk.IssuedToken, error) {
	tokens := make([]sdk.IssuedToken, 0, len(audiences))

	for _, audience := range audiences {
		asked := identity.WorkloadToken{
			WorkloadID: caller.ID, Instance: caller.Instance, Audience: audience,
			VouchedAt: time.Time{},
		}
		lifetime := identity.TokenLifetime

		// A renewal copies the time of the vouching, and never moves it.
		if audience == identity.AudienceWorkloadAPI {
			asked.VouchedAt, lifetime = who.vouchedAt, identity.WorkloadAPITokenLifetime
		}

		token, err := h.api.Authority.WorkloadToken(ctx, asked)
		if err != nil {
			return nil, unsigned(err)
		}

		tokens = append(tokens, sdk.IssuedToken{
			Audience:         sdk.Audience(audience),
			Token:            sdk.SignedToken(token.Value.Reveal()),
			ExpiresInSeconds: int(lifetime / time.Second),
		})
	}

	return tokens, nil
}

// wanted returns the audiences of a request, if it asks for something that the
// workload of the instance may have.
func wanted(body *sdk.TokenRequest, who instance) ([]identity.Audience, error) {
	if body == nil {
		return nil, nothingAsked()
	}

	var asked []sdk.Audience
	if body.Audiences != nil {
		asked = *body.Audiences
	}

	if len(asked) == 0 && body.CertificateRequest == nil {
		return nil, nothingAsked()
	}

	audiences, err := known(asked)
	if err != nil {
		return nil, err
	}

	for _, audience := range audiences {
		if !allowed(audience, who) {
			return nil, problemdetails.New(http.StatusForbidden, "AudienceNotAllowed",
				"the workload's spec doesn't allow a token for "+string(audience))
		}
	}

	return audiences, nil
}

func nothingAsked() error { return invalid("ask for an audience, a certificate, or both") }

// known refuses an audience that doesn't exist, and one that's there twice.
func known(asked []sdk.Audience) ([]identity.Audience, error) {
	audiences := make([]identity.Audience, 0, len(asked))

	for _, name := range asked {
		audience := identity.Audience(name)

		switch {
		case !name.Valid():
			return nil, invalid("there's no such audience")
		case slices.Contains(audiences, audience):
			return nil, invalid("an audience is there twice")
		}

		audiences = append(audiences, audience)
	}

	return audiences, nil
}

// allowed says whether the workload's spec allows a token for an audience.
func allowed(audience identity.Audience, who instance) bool {
	switch audience {
	case identity.AudienceWorkloadAPI:
		return true
	case identity.AudienceModels:
		return who.profile != ""
	case identity.AudienceAPI:
		return false // No spec can have an afaktAPI entry yet.
	default:
		return false
	}
}

// certificate has the authority sign a certificate of the workload, and returns it
// in PEM.
func (h *Handler) certificate(
	ctx context.Context, workloadID, request string,
) (*string, error) {
	signed, err := h.api.Authority.WorkloadCertificate(
		ctx, workloadID, secrets.NewBytes([]byte(request)),
	)

	switch {
	case errors.Is(err, identity.ErrRequest):
		return nil, invalid("the certificate request isn't one that the server takes")
	case err != nil:
		return nil, unsigned(err)
	}

	block := &pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: signed.Raw}

	return new(string(pem.EncodeToMemory(block))), nil
}

func invalid(detail string) error {
	return problemdetails.New(http.StatusBadRequest, "InvalidRequest", detail)
}

func unsigned(cause error) error {
	answer := problemdetails.New(http.StatusServiceUnavailable, "SigningFailed",
		"the server can't sign for now: send the same request again")

	return fmt.Errorf("%w: %w", answer, cause)
}

// LogValue returns what a log may have of the answer, without any token. fmt shows
// [secret] for each token by itself.
func (r IssueWorkloadTokens200JSONResponse) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Any("body", r.Body.LogValue()),
		slog.String("cacheControl", r.Headers.CacheControl),
	)
}
