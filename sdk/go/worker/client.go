// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package worker provides the generated types and client for the worker API.
package worker

import (
	"fmt"

	sdk "go.tbhb.dev/afakt/sdk/go"
)

// New returns a client for the worker API on link.sock or another address, using [sdk.New].
// The server can wait 10 seconds for a report response, which is also the client's
// default timeout. Give ReportWorker a context deadline 20 seconds away.
func New(config sdk.Config) (*ClientWithResponses, error) {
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
