// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/http"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const recordsPath = "/api/v1/secrets"

// Secrets returns the records of all secrets, sorted by name.
func (c *Client) Secrets(ctx context.Context) ([]serverv1.Secret, error) {
	var list serverv1.SecretList

	err := c.do(ctx, call{http.MethodGet, recordsPath, nil, shortLimit, maxList, false}, &list)

	return list.Secrets, err
}

// PrepareSecret asks whether the server could check and store such a secret. It returns
// the path of the vendor's program for the sign-in, or "". It stores nothing.
func (c *Client) PrepareSecret(
	ctx context.Context, name, kind string, skipTool bool,
) (string, error) {
	var answer serverv1.NewSecretDryRun

	body, err := json.Marshal(serverv1.NewSecret{
		Name: name, Type: kind, SkipCheck: &skipTool, Data: nil,
	})
	if err != nil {
		return "", fmt.Errorf("encode request: %w", secret.ErrInvalidData)
	}

	ask := call{
		http.MethodPost, recordsPath + "?dryRun=true", body, prepareLimit, maxAnswer, false,
	}
	err = c.do(ctx, ask, &answer)

	return answer.Tool, err
}

// CreateSecret has the server check the data with its vendor, unless skipCheck is
// set, and store it.
func (c *Client) CreateSecret(
	ctx context.Context, name, kind string, data secret.Data, skipCheck bool,
) (serverv1.Secret, error) {
	var record serverv1.Secret

	// Unlike version 1 of the package, this one doesn't make data longer by escaping <.
	encoded := jsontext.Value(data.Encode())

	body, err := json.Marshal(serverv1.NewSecret{
		Name: name, Type: kind, SkipCheck: &skipCheck, Data: &encoded,
	})
	if err != nil {
		return record, fmt.Errorf("encode request: %w", secret.ErrInvalidData)
	}

	ask := call{http.MethodPost, recordsPath, body, createLimit, maxAnswer, true}
	err = c.do(ctx, ask, &record)

	return record, err
}
