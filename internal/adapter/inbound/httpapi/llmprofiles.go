// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	// A person has 30 seconds to answer a prompt for a secret.
	maxView       = 35 * time.Second
	secretIDField = "secret_id"
)

// LLMProfileService manages LLM profiles. Only Get can wait for a person.
type LLMProfileService interface {
	Create(ctx context.Context, projectID, provider, name, secretID string) (llmprofile.View, error)
	List(ctx context.Context, projectID, secretID string) ([]llmprofile.View, error)
	Get(ctx context.Context, projectID string, key llmprofile.Lookup) (llmprofile.View, error)
}

// profileError keeps the cause's text out of the log, because a store can put
// anything into it. The field is empty if no field of the request is to blame.
type profileError struct {
	failed, field string
	cause         error
}

func (e *profileError) Error() string { return e.failed + " (the cause may hold private data)" }
func (e *profileError) Unwrap() error { return e.cause }

// RegisterLLMProfiles adds the routes that create, list, and view LLM profiles, for the same
// callers as RegisterSecrets. The end of ctx also ends a wait for a person.
func RegisterLLMProfiles(
	ctx context.Context, mux *http.ServeMux, log *slog.Logger,
	projectID string, service LLMProfileService, uid int,
) error {
	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		return fmt.Errorf("register LLM profiles: %w", err)
	}

	handle := secretRoutes(mux, log, uid)
	handle("POST /api/v1/llm-profiles", createProfile(checker, projectID, service))
	handle("GET /api/v1/llm-profiles", listProfiles(projectID, service))
	handle("GET /api/v1/llm-profiles/{ref}", viewProfile(ctx, projectID, service))

	return nil
}

func createProfile(
	checker *wirecheck.Checker, projectID string, service LLMProfileService,
) secretHandler {
	return func(writer http.ResponseWriter, request *http.Request) (int, any, error) {
		raw, err := readBody(writer, request, "")
		if err != nil {
			return 0, nil, err
		}

		asked, err := wirecheck.Decode[serverv1.CreateLLMProfileRequest](
			checker, "CreateLLMProfileRequest", raw,
		)
		if err != nil {
			return 0, nil, errInvalidRequest
		}

		id, err := typeid.Parse("secret", asked.SecretId)
		if err != nil {
			return 0, nil, &profileError{"read secret ID", secretIDField, errInvalidRequest}
		}

		view, err := service.Create(request.Context(), projectID, asked.Provider, asked.Name, id)
		if err != nil {
			return 0, nil, &profileError{"create LLM profile", wrongField(err), err}
		}

		writer.Header().Set("Location", "/api/v1/llm-profiles/"+view.Record.Profile.Ref.String())
		writer.Header().Set("ETag", profileTag(view.Record.Profile))

		return http.StatusCreated, profileBody(view), nil
	}
}

func listProfiles(projectID string, service LLMProfileService) secretHandler {
	return func(_ http.ResponseWriter, request *http.Request) (int, any, error) {
		id, err := secretFilter(request.URL.RawQuery)
		if err != nil {
			return 0, nil, err
		}

		views, err := service.List(request.Context(), projectID, id)
		if err != nil {
			return 0, nil, &profileError{"list LLM profiles", "", err}
		}

		body := serverv1.LLMProfileList{Profiles: make([]serverv1.LLMProfile, 0, len(views))}
		for _, view := range views {
			body.Profiles = append(body.Profiles, profileBody(view))
		}

		return http.StatusOK, body, nil
	}
}

// secretFilter returns the ID of the secret whose profiles a query asks for. An empty
// one means all profiles.
func secretFilter(rawQuery string) (string, error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return "", errInvalidRequest
	}

	given := query[secretIDField]
	if len(given) == 0 || len(given) == 1 && given[0] == "" {
		return "", nil
	}

	id, err := typeid.Parse("secret", given[0])
	if err != nil || len(given) > 1 {
		return "", &profileError{"read secret ID", secretIDField, errInvalidRequest}
	}

	return id, nil
}

func viewProfile(ctx context.Context, projectID string, service LLMProfileService) secretHandler {
	return func(writer http.ResponseWriter, request *http.Request) (int, any, error) {
		key, err := llmprofile.ParseLookup(request.PathValue("ref"))
		if err != nil {
			return 0, nil, err //nolint:wrapcheck // No answer holds an error's text.
		}

		// The answer gets ServeListener's usual time once the wait is over.
		err = http.NewResponseController(writer).SetWriteDeadline(time.Now().Add(maxView + timeout))
		if err != nil {
			return 0, nil, &profileError{"extend the view of an LLM profile", "", err}
		}

		use, cancel := context.WithTimeout(request.Context(), maxView)
		defer cancel()
		defer context.AfterFunc(ctx, cancel)()

		//nolint:contextcheck // The request's context, which ctx also ends.
		view, err := service.Get(use, projectID, key)
		if secretChanged(err) { // The profile has another secret by now.
			view, err = service.Get(use, projectID, key) //nolint:contextcheck // As before.
		}

		if err != nil {
			return 0, nil, &profileError{"view LLM profile", "", err}
		}

		writer.Header().Set("ETag", profileTag(view.Record.Profile))

		return http.StatusOK, profileBody(view), nil
	}
}

// fieldErrors names the field of the request that the error is about, if it's known.
func fieldErrors(err error, detail string) *[]serverv1.FieldError {
	failed, ok := errors.AsType[*profileError](err)
	if !ok || failed.field == "" {
		return nil
	}

	return &[]serverv1.FieldError{{Field: failed.field, Detail: detail}}
}

// wrongField names the field of a new profile that the service refused.
func wrongField(err error) string {
	switch {
	case errors.Is(err, llmprofile.ErrUnknownProvider):
		return "provider"
	case errors.Is(err, llmprofile.ErrInvalidName):
		return "name"
	case errors.Is(err, llmprofile.ErrSecretTypeMismatch), errors.Is(err, secret.ErrNotFound):
		return secretIDField
	}

	return ""
}

// profileTag has the ID too, because a profile that's deleted and created again
// starts at the same revision.
func profileTag(profile llmprofile.Profile) string {
	return `"` + profile.ID + ":" + strconv.FormatUint(profile.Revision, 10) + `"`
}

func profileBody(view llmprofile.View) serverv1.LLMProfile {
	profile := view.Record.Profile
	body := serverv1.LLMProfile{
		Id: profile.ID, Provider: string(profile.Ref.Provider), Name: profile.Ref.Name,
		Ref: profile.Ref.String(), SecretId: profile.SecretID, SecretName: view.Record.SecretName,
		Revision: int(profile.Revision), //nolint:gosec // Revisions count changes.
		State:    serverv1.LLMProfileState(view.State), StateReason: nil,
		CreatedAt: profile.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: profile.UpdatedAt.UTC().Format(time.RFC3339),
	}

	if view.Reason != "" {
		body.StateReason = new(serverv1.LLMProfileStateReason(view.Reason))
	}

	return body
}
