// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"time"

	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// Grant lets one part of the server use one version of a secret for one purpose.
type Grant struct {
	ID, SecretID string
	Version      uint64
	value        func() []byte // A function, so that printing a grant shows no value.
}

// NewGrant returns a grant of the value. Only the secrets service has values to grant.
func NewGrant(id, secretID string, version uint64, value []byte) Grant {
	return Grant{id, secretID, version, func() []byte { return value }}
}

// Value returns the one field of the secret's data that a user of its type gets.
func (g Grant) Value() []byte { return g.value() }

// NewGrantID creates the TypeID of one grant of a secret.
func NewGrantID(now time.Time, random [10]byte) string { return typeid.New("grant", now, random) }

// The part of the server that gets a grant, and what it gets it for.
const (
	LLMGateway    = "llm-gateway"
	ModelRequests = "model-requests"
	ProfileLoad   = "profile-load" // Loading an LLM profile's secret, for no launch.
	ImageRegistry = "image-registry"
	ImagePull     = "image-pull" // One pull of afakt's private image, for no launch.
)
