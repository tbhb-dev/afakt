// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"testing"

	server "go.tbhb.dev/afakt/internal/httpapi/models"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/models"
)

const (
	profileID  = "llm_profile_a"
	profileRef = "claude-code:primary"
	profileTag = `"llm_profile_a:2"`
)

// fakeModels is a server with one LLM profile. It notes what each operation got.
type fakeModels struct {
	server.StrictServerInterface // Nil, because answer replaces each of its methods.

	got []string
}

func profile() models.LLMProfile {
	var one models.LLMProfile

	one.Id, one.Ref, one.SecretID = profileID, profileRef, secretID
	one.State = models.LLMProfileStateNotLoaded

	return one
}

// answer takes the place of the methods, after the generated server has decoded the request into its object.
func (f *fakeModels) answer(server.StrictHandlerFunc, string) server.StrictHandlerFunc {
	return func(_ context.Context, _ http.ResponseWriter, _ *http.Request, request any) (any, error) {
		switch request := request.(type) {
		case server.ListLLMProfilesRequestObject:
			return f.list(request), nil
		case server.CreateLLMProfileRequestObject:
			return f.create(request), nil
		case server.GetLLMProfileRequestObject:
			return f.view(request.Ref), nil
		case server.UpdateLLMProfileRequestObject:
			return f.update(request), nil
		case server.DeleteLLMProfileRequestObject:
			return f.remove(request), nil
		default:
			return nil, fmt.Errorf("%w: %T", errors.ErrUnsupported, request)
		}
	}
}

func (f *fakeModels) list(request server.ListLLMProfilesRequestObject) any {
	f.got = append(f.got, "profiles")

	if id := request.Params.SecretID; id != nil {
		f.got = append(f.got, *id)
	}

	return server.ListLLMProfiles200JSONResponse{Profiles: []models.LLMProfile{profile()}}
}

func (f *fakeModels) create(request server.CreateLLMProfileRequestObject) any {
	asked := request.Body
	f.got = append(f.got, "new profile", asked.Provider, asked.Name, asked.SecretID)

	return server.CreateLLMProfile201JSONResponse{
		Body: profile(),
		Headers: server.CreateLLMProfile201ResponseHeaders{
			ETag: profileTag, Location: "/api/v1/models/llm-profiles/" + profileRef,
		},
	}
}

func (f *fakeModels) view(ref string) any {
	f.got = append(f.got, "profile", ref)

	if ref != profileRef {
		var missing server.GetLLMProfiledefaultApplicationProblemPlusJSONResponse

		missing.StatusCode, missing.Body.Code = http.StatusNotFound, "ProfileNotFound"
		missing.Body.Detail = "no such LLM profile"

		return missing
	}

	return server.GetLLMProfile200JSONResponse{
		Body: profile(), Headers: server.GetLLMProfile200ResponseHeaders{ETag: profileTag},
	}
}

func (f *fakeModels) update(request server.UpdateLLMProfileRequestObject) any {
	change := (*request.Body)[0]
	f.got = append(f.got, "change", request.Ref, request.Params.IfMatch,
		string(change.Op), change.Path, change.Value, strconv.Itoa(len(*request.Body)))

	return server.UpdateLLMProfile200JSONResponse{
		Body: profile(), Headers: server.UpdateLLMProfile200ResponseHeaders{ETag: profileTag},
	}
}

func (f *fakeModels) remove(request server.DeleteLLMProfileRequestObject) any {
	f.got = append(f.got, "removal", request.Ref, request.Params.IfMatch)

	if request.Params.IfMatch != profileTag {
		var stale server.DeleteLLMProfiledefaultApplicationProblemPlusJSONResponse

		stale.StatusCode, stale.Body.Code = http.StatusPreconditionFailed, "RevisionMismatch"

		return stale
	}

	return server.DeleteLLMProfile204Response{}
}

func modelsClient(t *testing.T, handlers *fakeModels) *models.ClientWithResponses {
	t.Helper()

	transport := onSocket(t, server.HandlerFromMux(
		server.NewStrictHandler(handlers, []server.StrictMiddlewareFunc{handlers.answer}),
		http.NewServeMux(),
	))

	client, err := models.NewClientWithResponses(transport.URL(), models.WithHTTPClient(transport))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return client
}

// finds calls the operations that list and show profiles.
func finds(ctx context.Context, t *testing.T, client *models.ClientWithResponses) {
	t.Helper()

	id := secretID

	list, err := client.ListLLMProfilesWithResponse(
		ctx,
		&models.ListLLMProfilesParams{SecretID: &id},
	)
	if err != nil || len(list.JSON200.Profiles) != 1 || list.JSON200.Profiles[0].Ref != profileRef {
		t.Fatalf("list: %v", err)
	}

	got, err := client.GetLLMProfileWithResponse(ctx, profileRef)
	if err != nil || got.JSON200.State != models.LLMProfileStateNotLoaded ||
		got.Headers200.ETag != profileTag {
		t.Fatalf("get: %v", err)
	}
}

// writes calls the operations that create, change and delete a profile.
func writes(ctx context.Context, t *testing.T, client *models.ClientWithResponses) {
	t.Helper()

	created, err := client.CreateLLMProfileWithResponse(ctx, models.CreateLLMProfileRequest{
		Provider: "claude-code", Name: "primary", SecretID: secretID,
	})
	if err != nil || created.JSON201.Id != profileID || created.Headers201.ETag != profileTag ||
		created.Headers201.Location != "/api/v1/models/llm-profiles/"+profileRef {
		t.Fatalf("create: %v", err)
	}

	changed, err := client.UpdateLLMProfileWithApplicationJSONPatchPlusJSONBodyWithResponse(
		ctx, profileRef, &models.UpdateLLMProfileParams{IfMatch: profileTag},
		models.UpdateLLMProfileRequest{
			{Op: models.LLMProfilePatchOpReplace, Path: "/secretID", Value: secretID},
		},
	)
	if err != nil || changed.JSON200.SecretID != secretID || changed.Headers200.ETag != profileTag {
		t.Fatalf("update: %v", err)
	}

	deleted, err := client.DeleteLLMProfileWithResponse(
		ctx, profileRef, &models.DeleteLLMProfileParams{IfMatch: profileTag},
	)
	if err != nil || deleted.StatusCode() != http.StatusNoContent {
		t.Fatalf("delete: %v", err)
	}
}

func TestModelOperations(t *testing.T) {
	t.Parallel()

	handlers := &fakeModels{StrictServerInterface: nil, got: nil}
	client, ctx := modelsClient(t, handlers), t.Context()

	finds(ctx, t, client)
	writes(ctx, t, client)

	want := []string{
		"profiles",
		secretID,
		"profile",
		profileRef,
		"new profile",
		"claude-code",
		"primary",
		secretID,
		"change",
		profileRef,
		profileTag,
		"replace",
		"/secretID",
		secretID,
		"1",
		"removal",
		profileRef,
		profileTag,
	}
	if !slices.Equal(handlers.got, want) {
		t.Errorf("the server got %q", handlers.got)
	}
}

func TestModelProblems(t *testing.T) {
	t.Parallel()

	client, ctx := modelsClient(t, &fakeModels{StrictServerInterface: nil, got: nil}), t.Context()

	_, err := client.GetLLMProfileWithResponse(ctx, "codex:gone")

	problem, isProblem := errors.AsType[*sdk.Error](err)
	if !isProblem || problem.Status != http.StatusNotFound ||
		problem.Error() != "ProfileNotFound: no such LLM profile" {
		t.Fatalf("get: %v", err)
	}

	_, err = client.DeleteLLMProfileWithResponse(
		ctx, profileRef, &models.DeleteLLMProfileParams{IfMatch: `"llm_profile_a:1"`},
	)

	problem, isProblem = errors.AsType[*sdk.Error](err)
	if !isProblem || problem.Status != http.StatusPreconditionFailed ||
		problem.Problem.Code != "RevisionMismatch" {
		t.Errorf("delete: %v", err)
	}
}
