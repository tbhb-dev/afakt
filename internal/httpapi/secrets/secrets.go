// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"context"
	"strconv"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/apiroute"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	sdk "go.tbhb.dev/afakt/sdk/go/secrets"
)

// ListSecrets returns the records of the secrets that aren't deleted.
func (h *Handler) ListSecrets(
	ctx context.Context, _ ListSecretsRequestObject,
) (ListSecretsResponseObject, error) {
	records, err := h.deps.Secrets.List(ctx)
	if err != nil {
		return nil, err
	}

	list := sdk.SecretList{Secrets: make([]sdk.Secret, 0, len(records))}
	for _, record := range records {
		list.Secrets = append(list.Secrets, body(record))
	}

	return ListSecrets200JSONResponse(list), nil
}

// GetSecret returns the record of one secret.
func (h *Handler) GetSecret(
	ctx context.Context, request GetSecretRequestObject,
) (GetSecretResponseObject, error) {
	record, err := h.deps.Secrets.View(ctx, request.Id)
	if err != nil {
		return nil, err
	}

	return GetSecret200JSONResponse(body(record)), nil
}

// CreateSecret stores a new secret, or for a dry run only says whether it could.
func (h *Handler) CreateSecret(
	ctx context.Context, request CreateSecretRequestObject,
) (CreateSecretResponseObject, error) {
	var asked secrets.NewSecret

	asked.Record.ProjectID, asked.Record.Name = h.deps.ProjectID, request.Body.Name
	asked.Record.Type = secrets.Type(request.Body.Type)
	asked.SkipCheck = request.Body.SkipCheck != nil && *request.Body.SkipCheck

	if request.Params.DryRun != nil && *request.Params.DryRun {
		tool, err := h.deps.Secrets.Prepare(ctx, asked.Record, asked.SkipCheck)
		if err != nil {
			return nil, err
		}

		return CreateSecret200JSONResponse{Tool: tool}, nil
	}

	data, err := secrets.DecodeData(*request.Body.Data)
	if err != nil {
		return nil, err
	}

	// The route answers only a caller that the server knows.
	caller, _ := httpserver.CallerFrom(ctx)
	asked.Data, asked.Actor = data, "uid:"+strconv.Itoa(caller.UID)

	record, err := h.deps.Secrets.Create(ctx, asked)
	if err != nil {
		return nil, err
	}

	return CreateSecret201JSONResponse{
		Body:    body(record),
		Headers: CreateSecret201ResponseHeaders{Location: "/api/v1/secrets/" + record.ID},
	}, nil
}

// body is the record as the API has it, which has no field for a value.
func body(record secrets.Secret) sdk.Secret {
	optional := func(text string) *string {
		if text == "" {
			return nil
		}

		return &text
	}

	return sdk.Secret{
		Id: record.ID, Name: record.Name, Type: string(record.Type),
		State:       sdk.SecretState(apiroute.Code(string(record.State))),
		StateReason: optional(apiroute.Code(record.StateReason)),
		Version:     apiroute.Count(record.Version),
		Revision:    apiroute.Count(record.Revision),
		Expiry:      sdk.SecretExpiry(apiroute.Code(string(record.Expiry))),
		ExpiresAt:   optional(apiroute.Time(record.ExpiresAt)),
		CreatedAt:   apiroute.Time(record.CreatedAt),
		RotatedAt:   optional(apiroute.Time(record.RotatedAt)),
	}
}
