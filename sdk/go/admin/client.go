// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package admin

import (
	"fmt"

	sdk "go.tbhb.dev/afakt/sdk/go"
)

// New returns a client for the administration API on a program's Unix socket, using
// [sdk.New]. A join can take as long as its token lives, so give JoinServer a context
// with a deadline.
func New(config sdk.Config) (*ClientWithResponses, error) {
	transport, err := sdk.New(config)
	if err != nil {
		return nil, fmt.Errorf("create administration API transport: %w", err)
	}

	client, err := NewClientWithResponses(transport.URL(), WithHTTPClient(transport))
	if err != nil {
		return nil, fmt.Errorf("create administration API client: %w", err)
	}

	return client, nil
}
