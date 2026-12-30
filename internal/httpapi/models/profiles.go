// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package models

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/apiroute"
	sdk "go.tbhb.dev/afakt/sdk/go/models"
)

const path = "/api/v1/models/llm-profiles/"

// ListLLMProfiles returns the profiles, newest first. It loads no secret.
func (h *Handler) ListLLMProfiles(
	ctx context.Context, request ListLLMProfilesRequestObject,
) (ListLLMProfilesResponseObject, error) {
	var secretID string

	if given := request.Params.SecretID; given != nil && *given != "" {
		id, err := parseSecretID(*given)
		if err != nil {
			return nil, err
		}

		secretID = id
	}

	views, err := h.deps.Profiles.List(ctx, h.deps.ProjectID, secretID)
	if err != nil {
		return nil, &profileError{"list LLM profiles", "", err}
	}

	list := sdk.LLMProfileList{Profiles: make([]sdk.LLMProfile, 0, len(views))}
	for _, view := range views {
		list.Profiles = append(list.Profiles, body(view))
	}

	return ListLLMProfiles200JSONResponse(list), nil
}

// CreateLLMProfile saves a profile that pairs a provider with a secret.
func (h *Handler) CreateLLMProfile(
	ctx context.Context, request CreateLLMProfileRequestObject,
) (CreateLLMProfileResponseObject, error) {
	secretID, err := parseSecretID(request.Body.SecretID)
	if err != nil {
		return nil, err
	}

	view, err := h.deps.Profiles.Create(
		ctx, h.deps.ProjectID, request.Body.Provider, request.Body.Name, secretID,
	)
	if err != nil {
		return nil, &profileError{"create LLM profile", wrongField(err), err}
	}

	profile := view.Record.Profile

	return CreateLLMProfile201JSONResponse{
		Body: body(view),
		Headers: CreateLLMProfile201ResponseHeaders{
			ETag: entityTag(profile), Location: path + profile.Ref.String(),
		},
	}, nil
}

// GetLLMProfile returns one profile, and loads its secret, which can wait for a person.
func (h *Handler) GetLLMProfile(
	ctx context.Context, request GetLLMProfileRequestObject,
) (GetLLMProfileResponseObject, error) {
	key, err := models.ParseLookup(request.Ref)
	if err != nil {
		return nil, err
	}

	view, err := h.deps.Profiles.Get(ctx, h.deps.ProjectID, key)
	// The profile has another secret by now.
	if errors.Is(err, secrets.ErrNotFound) || errors.Is(err, secrets.ErrUnusable) {
		view, err = h.deps.Profiles.Get(ctx, h.deps.ProjectID, key)
	}

	if err != nil {
		return nil, &profileError{"view LLM profile", "", err}
	}

	return GetLLMProfile200JSONResponse{
		Body:    body(view),
		Headers: GetLLMProfile200ResponseHeaders{ETag: entityTag(view.Record.Profile)},
	}, nil
}

// UpdateLLMProfile points a profile to another secret, whose value it doesn't read.
func (h *Handler) UpdateLLMProfile(
	ctx context.Context, request UpdateLLMProfileRequestObject,
) (UpdateLLMProfileResponseObject, error) {
	key, seen, err := named(request.Ref, request.Params.IfMatch)
	if err != nil {
		return nil, err
	}

	secretID, err := parseSecretID((*request.Body)[0].Value)
	if err != nil {
		return nil, err
	}

	view, err := h.deps.Profiles.Update(
		ctx, h.deps.ProjectID, key, seen.ID, seen.Revision, secretID,
	)
	if err != nil {
		return nil, &profileError{"change LLM profile", wrongField(err), err}
	}

	return UpdateLLMProfile200JSONResponse{
		Body:    body(view),
		Headers: UpdateLLMProfile200ResponseHeaders{ETag: entityTag(view.Record.Profile)},
	}, nil
}

// DeleteLLMProfile removes a profile. Its secret stays.
func (h *Handler) DeleteLLMProfile(
	ctx context.Context, request DeleteLLMProfileRequestObject,
) (DeleteLLMProfileResponseObject, error) {
	key, seen, err := named(request.Ref, request.Params.IfMatch)
	if err != nil {
		return nil, err
	}

	err = h.deps.Profiles.Delete(ctx, h.deps.ProjectID, key, seen.ID, seen.Revision)
	if err != nil {
		return nil, &profileError{"delete LLM profile", "", err}
	}

	return DeleteLLMProfile204Response{}, nil
}

// named returns the profile of a ref, and the ID and revision of a tag.
func named(ref, tag string) (models.Lookup, models.Profile, error) {
	key, err := models.ParseLookup(ref)
	if err != nil {
		return key, models.Profile{}, err
	}

	seen, err := parseTag(tag)

	return key, seen, err
}

func body(view models.View) sdk.LLMProfile {
	profile := view.Record.Profile
	answer := sdk.LLMProfile{
		Id: profile.ID, Provider: string(profile.Ref.Provider), Name: profile.Ref.Name,
		Ref: profile.Ref.String(), SecretID: profile.SecretID, SecretName: view.Record.SecretName,
		Revision:    apiroute.Count(profile.Revision),
		State:       sdk.LLMProfileState(apiroute.Code(string(view.State))),
		StateReason: nil,
		CreatedAt:   apiroute.Time(profile.CreatedAt),
		UpdatedAt:   apiroute.Time(profile.UpdatedAt),
	}

	if view.Reason != "" {
		answer.StateReason = new(sdk.LLMProfileStateReason(apiroute.Code(string(view.Reason))))
	}

	return answer
}
