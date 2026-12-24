// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
)

// Secrets returns the records of all secrets, sorted by name.
func (c *Client) Secrets(ctx context.Context) ([]serverv1.Secret, error) {
	var list serverv1.SecretList

	err := c.do(ctx, call{http.MethodGet, "/secrets", nil, listLimit, maxList}, &list)

	return list.Secrets, err
}

// CreateSecret has the server check the value with its vendor, unless skipCheck is
// set, and store it.
func (c *Client) CreateSecret(
	ctx context.Context, name, kind string, value []byte, skipCheck bool,
) (serverv1.Secret, error) {
	var record serverv1.Secret

	encoded := base64.StdEncoding.EncodeToString(value)
	//nolint:errchkjson // Text and booleans always encode.
	body, _ := json.Marshal(serverv1.NewSecret{
		Name: name, Type: kind, SkipCheck: &skipCheck, Value: &encoded,
	})
	err := c.do(ctx, call{http.MethodPost, "/secrets", body, createLimit, maxAnswer}, &record)

	return record, err
}
