// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"context"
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

// GatewayGrants is what the LLM gateway gets from secrets.
type GatewayGrants interface {
	// ReadSecret returns a secret's record, also a deleted one, and no value.
	ReadSecret(ctx context.Context, id string) (Secret, error)
	// GetSecretsByIDs returns the records, also deleted ones, for the IDs that exist.
	GetSecretsByIDs(ctx context.Context, ids []string) (map[string]Secret, error)
	// GrantForProfile grants the value of the secret that an LLM profile names.
	GrantForProfile(ctx context.Context, secretID string) (Grant, error)
	// Refresh renews the secret's sign-in if this version is still current and due.
	Refresh(ctx context.Context, secretID string, version uint64) error
}

// WorkloadGrants is what the part of the server that runs workloads gets from secrets, for
// the proxy that adds a secret to a workload's requests.
type WorkloadGrants interface {
	// GrantWorkload returns the data of the secrets that one workload's credentials name,
	// by their names in the project, under those names. Only secrets of type [GitHubToken]
	// are allowed, and the value of one goes only to the hosts of [Type.Hosts]. The call
	// hands out all of them or none. It fails with [ErrNotFound] for a name that the project
	// doesn't have, [ErrNotAllowed] for another type, and [ErrUnusable] for a secret whose
	// state rules out its value.
	GrantWorkload(ctx context.Context, projectID string, names []string) (map[string]Data, error)
	// GrantImagePull grants one pull of afakt's private image with the project's packages
	// token, with an audit entry before it returns. It fails with [ErrNoImageToken] without a
	// token that can read the image.
	GrantImagePull(ctx context.Context, projectID string) (Grant, error)
	// CheckWorkloadPlaceholder checks the named secret's type and provider without opening it.
	CheckWorkloadPlaceholder(ctx context.Context, projectID, name string) error
	// WorkloadPlaceholder generates a substitute for the type. It returns empty
	// when the type's provider cannot generate one.
	WorkloadPlaceholder(kind Type) string
}
