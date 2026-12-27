// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/network"
)

// Model returns the provider of an LLM profile, and the hosts whose token requests
// the workload's model proxy answers itself.
func Model(profile string) (llmprofile.Provider, []string, error) {
	ref, err := llmprofile.ParseRef(profile)
	if err != nil {
		return "", nil, fmt.Errorf("parse model profile: %w", err)
	}

	if ref.Provider == llmprofile.Agy {
		return ref.Provider, []string{network.AgyOAuthHost}, nil
	}

	return ref.Provider, nil, nil
}
