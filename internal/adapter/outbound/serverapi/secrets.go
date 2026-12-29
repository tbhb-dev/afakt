// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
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

	//nolint:errchkjson // As below.
	body, _ := json.Marshal(serverv1.NewSecret{
		Name: name, Type: kind, SkipCheck: &skipTool, Value: nil,
	})
	ask := call{
		http.MethodPost, recordsPath + "?dry_run=true", body, prepareLimit, maxAnswer, false,
	}
	err := c.do(ctx, ask, &answer)

	return answer.Tool, err
}

// CreateSecret has the server check the value with its vendor, unless skipCheck is
// set, and store it.
func (c *Client) CreateSecret(
	ctx context.Context, name, kind string, value secret.Bytes, skipCheck bool,
) (serverv1.Secret, error) {
	var record serverv1.Secret

	encoded := base64.StdEncoding.EncodeToString(value.Reveal())
	//nolint:errchkjson // Text and booleans always encode.
	body, _ := json.Marshal(serverv1.NewSecret{
		Name: name, Type: kind, SkipCheck: &skipCheck, Value: &encoded,
	})
	ask := call{http.MethodPost, recordsPath, body, createLimit, maxAnswer, true}
	err := c.do(ctx, ask, &record)

	return record, err
}
