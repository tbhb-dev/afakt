// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway

import (
	"context"
	"errors"
	"io"
	"net/http"

	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// ProfileResolver finds the secret that an LLM profile names. A call can wait for a
// person at a prompt.
type ProfileResolver interface {
	Resolve(
		ctx context.Context, projectID string, ref llmprofile.Ref,
	) (llmprofiles.Resolved, error)
}

// Gateway answers the model requests of workloads through the LLM profiles of one
// project.
type Gateway struct {
	profiles  ProfileResolver
	forwarder *Forwarder
	projectID string
}

// NewGateway returns a gateway for the project's profiles.
func NewGateway(profiles ProfileResolver, forwarder *Forwarder, projectID string) *Gateway {
	return &Gateway{profiles, forwarder, projectID}
}

// Serve reads the harness's request from message, and answers writer as
// [Forwarder.Forward] does, with the secret that the profile names right now. The
// caller vouches for the workload's ID. The profile can be any text.
func (g *Gateway) Serve(
	ctx context.Context, writer http.ResponseWriter, message io.Reader, workloadID, profile string,
) {
	var binding Binding

	binding.Scope.WorkloadID = workloadID

	g.forwarder.answer(ctx, writer, message, binding, func(out *callerWriter) *RefusalError {
		ref, err := llmprofile.ParseRef(profile)
		if err != nil {
			return finalRefusal(http.StatusForbidden, "profile-invalid",
				"the LLM profile needs a provider and a name, such as claude-code:primary")
		}

		out.binding.Profile = ref

		// Before Resolve, which could open a prompt for a secret that's of no use.
		reply := checkProvider(ref)
		if reply != nil {
			return reply
		}

		resolved, err := g.profiles.Resolve(ctx, g.projectID, ref)
		if err != nil {
			return unresolved(ref, err)
		}

		out.binding.Scope.SecretID = resolved.SecretID
		out.binding.Scope.SecretVersion = resolved.SecretVersion

		return g.forwarder.forward(ctx, out, message, string(resolved.Value()))
	})
}

// unresolved is the refusal for an error of Resolve. The error's own text goes
// nowhere, because it can quote the database or the secret store.
func unresolved(ref llmprofile.Ref, err error) *RefusalError {
	retry := "Try again once this is fixed"
	if errors.Is(err, llmprofiles.ErrLoadPaused) {
		retry = "afakt can try again after one minute, or at once with a new version of the secret"
	}

	found := failure{
		nil, http.StatusServiceUnavailable, "secret-store-unavailable",
		"afakt can't get its secret right now",
	}

	for _, known := range failures {
		if errors.Is(err, known.cause) {
			found = known

			break
		}
	}

	return finalRefusal(found.status, found.code,
		"LLM profile "+ref.String()+": "+found.problem+". "+retry)
}

type failure struct {
	cause         error
	status        int
	code, problem string
}

// failures are the errors of Resolve that have a refusal of their own.
var failures = func() []failure { //nolint:gochecknoglobals // The table of refusals.
	const (
		refused, down = http.StatusForbidden, http.StatusServiceUnavailable
		notFound      = "secret-not-found"
		deleted       = "its secret was deleted"
		rotation      = "secret-needs-rotation"
		unusable      = "its secret needs a new version"
	)

	return []failure{
		{llmprofile.ErrNotFound, refused, "profile-not-found", "it doesn't exist"},
		{llmprofile.ErrSecretDeleted, refused, notFound, deleted},
		{secret.ErrNotFound, refused, notFound, deleted},
		{llmprofile.ErrSecretNeedsRotation, refused, rotation, unusable},
		{secrets.ErrUnusable, refused, rotation, unusable},
		{llmprofile.ErrSecretMissing, refused, "secret-missing", "its secret has no stored value"},
		{secrets.ErrAuditUnavailable, down, "audit-unavailable", "afakt can't write its audit log"},
		{port.ErrSecretStoreLocked, down, "secret-store-locked", "the secret store is locked"},
		{port.ErrSecretStoreDenied, down, "secret-store-denied", "the secret store refused access"},
	}
}()
