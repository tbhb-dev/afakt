// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workload provides the generated types and client for the workload supervisor API.
//
//nolint:godoclint // gen.go carries a generated package comment.
package workload

import (
	"fmt"

	sdk "go.tbhb.dev/afakt/sdk/go"
)

// NewFromConfig returns a client for the workload API on link.sock or another address, using
// [sdk.New]. It isn't named New, because the server's code imports this package with a dot.
func NewFromConfig(config sdk.Config) (*ClientWithResponses, error) {
	transport, err := sdk.New(config)
	if err != nil {
		return nil, fmt.Errorf("create workload API transport: %w", err)
	}

	client, err := NewClientWithResponses(transport.URL(), WithHTTPClient(transport))
	if err != nil {
		return nil, fmt.Errorf("create workload API client: %w", err)
	}

	return client, nil
}
