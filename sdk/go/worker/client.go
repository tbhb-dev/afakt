// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package worker provides the generated types and client for the worker API.
//
//nolint:godoclint // gen.go carries a generated package comment.
package worker

import (
	"fmt"

	sdk "go.tbhb.dev/afakt/sdk/go"
)

// NewFromConfig returns a client for the worker API on link.sock or another address,
// using [sdk.New].
// Report requests stay open longer than the client's default time limit, so the caller sets
// their limit through the context.
func NewFromConfig(config sdk.Config) (*ClientWithResponses, error) {
	transport, err := sdk.New(config)
	if err != nil {
		return nil, fmt.Errorf("create worker API transport: %w", err)
	}

	client, err := NewClientWithResponses(transport.URL(), WithHTTPClient(transport))
	if err != nil {
		return nil, fmt.Errorf("create worker API client: %w", err)
	}

	return client, nil
}
