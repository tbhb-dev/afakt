// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"fmt"

	"go.tbhb.dev/afakt/internal/platform/egress"
)

// agy is the provider whose program asks a second host for its tokens.
const agy = "agy"

// Models is what workloads ask of the module of LLM profiles.
type Models interface {
	// Provider returns the provider of a PROVIDER:NAME profile reference.
	Provider(profile string) (string, error)
}

// Model returns the provider of an LLM profile, and the hosts whose token requests
// the workload's model proxy answers itself.
func Model(models Models, profile string) (string, []string, error) {
	provider, err := models.Provider(profile)
	if err != nil {
		return "", nil, fmt.Errorf("parse model profile: %w", err)
	}

	if provider == agy {
		return provider, []string{egress.AgyOAuthHost}, nil
	}

	return provider, nil, nil
}
