// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/support/health"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	secretIDField = "secretID"
	tagField      = "If-Match"
)

var errNoPrecondition = errors.New("no If-Match")

// LLMProfileService manages LLM profiles. Only Get can wait for a person.
type LLMProfileService interface {
	Create(ctx context.Context, projectID, provider, name, secretID string) (llmprofile.View, error)
	List(ctx context.Context, projectID, secretID string) ([]llmprofile.View, error)
	Get(ctx context.Context, projectID string, key llmprofile.Lookup) (llmprofile.View, error)
	// Update and Delete fail with llmprofile.ErrStale unless the profile still has this ID
	// and revision.
	Update(ctx context.Context, projectID string, key llmprofile.Lookup,
		profileID string, revision uint64, secretID string) (llmprofile.View, error)
	Delete(ctx context.Context, projectID string, key llmprofile.Lookup,
		profileID string, revision uint64) error
}

// profileError keeps the cause's text out of the log, because a store can put
// anything into it. The field is empty if no field of the request is to blame.
type profileError struct {
	failed, field string
	cause         error
}

func (e *profileError) Error() string { return e.failed + " (the cause may hold private data)" }
func (e *profileError) Unwrap() error { return e.cause }

func badField(field string) error {
	return &profileError{"read " + field, field, errInvalidRequest}
}

// RegisterLLMProfiles adds the routes that create, list, view, change, and delete LLM
// profiles, for the same callers as RegisterSecrets. The end of ctx also ends a wait for a person.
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
	handle("PATCH /api/v1/llm-profiles/{ref}", updateProfile(projectID, service))
	handle("DELETE /api/v1/llm-profiles/{ref}", deleteProfile(projectID, service))

	return nil
}

func createProfile(
	checker *wirecheck.Checker, projectID string, service LLMProfileService,
) secretHandler {
	return func(writer http.ResponseWriter, request *http.Request) (int, any, error) {
		raw, err := readBody(writer, request, "", maxRequest)
		if err != nil {
			return 0, nil, err
		}

		asked, err := wirecheck.Decode[serverv1.CreateLLMProfileRequest](
			checker, "CreateLLMProfileRequest", raw,
		)
		if err != nil {
			return 0, nil, errInvalidRequest
		}

		id, err := typeid.Parse("secret", asked.SecretID)
		if err != nil {
			return 0, nil, badField(secretIDField)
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
	// Another name, such as a misspelled one, would otherwise list every profile.
	if err != nil || len(query) > 1 || len(query) == 1 && !query.Has(secretIDField) {
		return "", errInvalidRequest
	}

	given := query[secretIDField]
	if len(given) == 0 || len(given) == 1 && given[0] == "" {
		return "", nil
	}

	id, err := typeid.Parse("secret", given[0])
	if err != nil || len(given) > 1 {
		return "", badField(secretIDField)
	}

	return id, nil
}

func viewProfile(ctx context.Context, projectID string, service LLMProfileService) secretHandler {
	return func(writer http.ResponseWriter, request *http.Request) (int, any, error) {
		key, err := llmprofile.ParseLookup(request.PathValue("ref"))
		if err != nil {
			return 0, nil, err
		}

		// The answer gets ServeListener's usual time once the wait is over.
		err = http.NewResponseController(writer).
			SetWriteDeadline(time.Now().Add(llmprofile.LoadLimit + health.Timeout))
		if err != nil {
			return 0, nil, &profileError{"extend the view of an LLM profile", "", err}
		}

		use, cancel := context.WithTimeout(request.Context(), llmprofile.LoadLimit)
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

// updateProfile points a profile to another secret, whose value it doesn't read.
func updateProfile(projectID string, service LLMProfileService) secretHandler {
	return func(writer http.ResponseWriter, request *http.Request) (int, any, error) {
		key, seen, err := readTarget(request)
		if err != nil {
			return 0, nil, err
		}

		raw, err := readBody(writer, request, "", maxRequest)
		if err != nil {
			return 0, nil, err
		}

		secretID, err := parsePatch(raw)
		if err != nil {
			return 0, nil, err
		}

		view, err := service.Update(
			request.Context(), projectID, key, seen.ID, seen.Revision, secretID,
		)
		if err != nil {
			return 0, nil, &profileError{"change LLM profile", wrongField(err), err}
		}

		writer.Header().Set("ETag", profileTag(view.Record.Profile))

		return http.StatusOK, profileBody(view), nil
	}
}

func deleteProfile(projectID string, service LLMProfileService) secretHandler {
	return func(_ http.ResponseWriter, request *http.Request) (int, any, error) {
		key, seen, err := readTarget(request)
		if err != nil {
			return 0, nil, err
		}

		if request.URL.RawQuery != "" { // Could be a mistyped dry run, as in readBody.
			return 0, nil, errInvalidRequest
		}

		err = service.Delete(request.Context(), projectID, key, seen.ID, seen.Revision)
		if err != nil {
			return 0, nil, &profileError{"delete LLM profile", "", err}
		}

		return http.StatusNoContent, nil, nil
	}
}

// readTarget returns the profile that a request names, and the ID and revision that its
// caller saw last.
func readTarget(request *http.Request) (llmprofile.Lookup, llmprofile.Profile, error) {
	var seen llmprofile.Profile

	key, err := llmprofile.ParseLookup(request.PathValue("ref"))
	if err != nil {
		return key, seen, err
	}

	tags := request.Header.Values(tagField)
	if len(tags) == 0 {
		return key, seen, errNoPrecondition
	}

	seen, err = parseTag(strings.Join(tags, ", ")) // It refuses a list.

	return key, seen, err
}

// parseTag returns a profile with the ID and revision of a tag. It takes only what
// profileTag writes: no list, weak tag, or other spelling.
func parseTag(tag string) (llmprofile.Profile, error) {
	var seen llmprofile.Profile

	var err error

	seen.ID, seen.Revision, err = parseEntityTag("llm_profile", tag)

	return seen, err
}

// parseEntityTag returns the ID and revision of a tag that entityTag wrote for an ID with
// this prefix.
func parseEntityTag(prefix, tag string) (string, uint64, error) {
	given, number, _ := strings.Cut(strings.Trim(tag, `"`), ":")
	identifier, idErr := typeid.Parse(prefix, given)
	revision, numberErr := strconv.ParseUint(number, 10, 63) // The database's numbers are signed.

	if idErr != nil || numberErr != nil || revision == 0 || entityTag(identifier, revision) != tag {
		return "", 0, badField(tagField)
	}

	return identifier, revision, nil
}

// parsePatch returns the ID of the secret that a JSON Patch sets. It checks what the
// schema says, because wirecheck decodes only objects.
func parsePatch(raw []byte) (string, error) {
	var patch serverv1.UpdateLLMProfileRequest

	err := json.Unmarshal(raw, &patch, json.RejectUnknownMembers(true))
	if err != nil || len(patch) != 1 || patch[0].Op != serverv1.LLMProfilePatchOpReplace ||
		patch[0].Path != "/"+secretIDField {
		return "", errInvalidRequest
	}

	id, err := typeid.Parse("secret", patch[0].Value)
	if err != nil {
		return "", badField(secretIDField)
	}

	return id, nil
}

// fieldErrors names the field of the request that the error is about, if it's known.
func fieldErrors(err error, detail string) *[]serverv1.FieldError {
	failed, ok := errors.AsType[*profileError](err)
	if !ok || failed.field == "" {
		return nil
	}

	return &[]serverv1.FieldError{{Field: failed.field, Detail: detail}}
}

// wrongField names the field of a new or changed profile that the service refused.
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

func profileTag(profile llmprofile.Profile) string {
	return entityTag(profile.ID, profile.Revision)
}

// entityTag has the ID too, because what's deleted and created again starts at the
// same revision.
func entityTag(id string, revision uint64) string {
	return `"` + id + ":" + strconv.FormatUint(revision, 10) + `"`
}

func profileBody(view llmprofile.View) serverv1.LLMProfile {
	profile := view.Record.Profile
	body := serverv1.LLMProfile{
		Id: profile.ID, Provider: string(profile.Ref.Provider), Name: profile.Ref.Name,
		Ref: profile.Ref.String(), SecretID: profile.SecretID, SecretName: view.Record.SecretName,
		Revision: int(profile.Revision), //nolint:gosec // Revisions count changes.
		State:    serverv1.LLMProfileState(serverv1.Value(view.State)), StateReason: nil,
		CreatedAt: profile.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: profile.UpdatedAt.UTC().Format(time.RFC3339),
	}

	if view.Reason != "" {
		body.StateReason = new(serverv1.LLMProfileStateReason(serverv1.Value(view.Reason)))
	}

	return body
}
