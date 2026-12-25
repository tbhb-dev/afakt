// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"

	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// ProfileResolver finds the secret that an LLM profile names. A call can wait for a
// person at a prompt, within the caller's context.
type ProfileResolver interface {
	Resolve(
		ctx context.Context, projectID string, ref llmprofile.Ref,
	) (llmprofiles.Resolved, error)
	// NoteAnswer keeps for the profile's state whether the provider refused this
	// version of the secret.
	NoteAnswer(secretID string, version uint64, refused bool)
}

// Renewer refreshes a sign-in only if the given version is still current and due.
type Renewer interface {
	Refresh(ctx context.Context, secretID string, version uint64) error
}

// Gateway answers the model requests of workloads through the LLM profiles of one
// project.
type Gateway struct {
	profiles  ProfileResolver
	forwarder *Forwarder
	projectID string
	renewer   Renewer
}

// NewGateway returns a gateway for the project's profiles.
func NewGateway(
	profiles ProfileResolver, forwarder *Forwarder, projectID string, renewer Renewer,
) *Gateway {
	return &Gateway{profiles, forwarder, projectID, renewer}
}

// Serve reads the harness's request from message, and answers writer as
// [Forwarder.Forward] does, with the secret that the profile names right now. It
// gets the secret only for a request with the placeholder. The caller vouches for the
// workload's ID. The profile can be any text.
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

		reply := checkProvider(ref)
		if reply != nil {
			return reply
		}

		credential := sync.OnceValues(func() (string, error) {
			resolved, err := g.profiles.Resolve(ctx, g.projectID, ref)
			if err != nil {
				return "", unresolved(ref, err)
			}

			if ref.Provider == llmprofile.Agy && g.renewer != nil {
				resolved, err = g.renewAgy(ctx, out, resolved)
				if err != nil {
					return "", err
				}
			}

			out.binding.Scope.SecretID = resolved.SecretID
			out.binding.Scope.SecretVersion = resolved.SecretVersion
			out.note = func(refused bool) {
				g.profiles.NoteAnswer(resolved.SecretID, resolved.SecretVersion, refused)
			}

			return string(resolved.Value()), nil
		})

		return g.forwarder.forward(ctx, out, message, credential)
	})
}

// unresolved is the refusal for an error of Resolve. The error's own text goes only
// to the log, because it can quote the database or the secret store.
func unresolved(ref llmprofile.Ref, err error) *RefusalError {
	retry := "Try again once this is fixed"
	if errors.Is(err, llmprofiles.ErrLoadPaused) {
		retry = "afakt can try again after one minute, or at once with a new version of the secret"
	}

	found := failure{
		nil, down, "secret-store-unavailable",
		"afakt can't get its secret right now",
	}

	for _, known := range failures {
		if errors.Is(err, known.cause) {
			found = known

			break
		}
	}

	reply := refusal(found.status, found.code,
		"LLM profile "+ref.String()+": "+found.problem+". "+retry, err)
	reply.final = found.status != down // What's down can come back by itself.

	return reply
}

const forbidden, down = http.StatusForbidden, http.StatusServiceUnavailable

type failure struct {
	cause         error
	status        int
	code, problem string
}

// failures are the errors of Resolve that have a refusal of their own.
var failures = []failure{ //nolint:gochecknoglobals // The table of refusals.
	{llmprofile.ErrNotFound, forbidden, "profile-not-found", "it doesn't exist"},
	{llmprofile.ErrSecretDeleted, forbidden, "secret-not-found", "its secret was deleted"},
	{secret.ErrNotFound, forbidden, "secret-not-found", "its secret was deleted"},
	{llmprofile.ErrSecretNeedsRotation, forbidden, "secret-needs-rotation", "its secret is broken"},
	{secrets.ErrUnusable, forbidden, "secret-needs-rotation", "its secret is broken"},
	{llmprofile.ErrSecretMissing, forbidden, "secret-missing", "its secret has no stored value"},
	{secrets.ErrAuditUnavailable, down, "audit-unavailable", "the audit log can't be written"},
	{port.ErrDatabaseUnavailable, down, "database-unavailable", "afakt can't read its database"},
	{port.ErrSecretStoreLocked, down, "secret-store-locked", "the secret store is locked"},
	{
		port.ErrSecretStoreUnanswered, down, "secret-store-unanswered", "the keychain didn't " +
			"answer in time. If the Mac shows a window about afakt, a person has to choose " +
			"Always Allow there",
	},
	{port.ErrSecretStoreDenied, down, "secret-store-denied", "the secret store refused access"},
}
