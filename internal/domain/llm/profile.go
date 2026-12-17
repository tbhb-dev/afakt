// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llm

import "time"

// CredentialProfile references a credential without containing its secret.
type CredentialProfile struct {
	ID, Project, Provider, Account, CredentialRef string
	Capacity                                      []CapacityWindow
	BlockedUntil                                  time.Time
}

// CapacityWindow records a provider usage observation.
type CapacityWindow struct {
	Name, Source        string
	Utilization         float64
	ResetAt, ObservedAt time.Time
}
