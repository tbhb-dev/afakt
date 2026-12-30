// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package integration has a project's repositories, with the forge that each
// one comes from, and the rules for what names them.
package integration

import "go.tbhb.dev/afakt/internal/domain/history"

// The kinds of record, as in the history and the events.
const (
	ConnectionKind   history.Kind = "forge-connection"
	InstallationKind history.Kind = "forge-installation"
	IntegrationKind  history.Kind = "integration"
)

// Forge is a forge at one address.
type Forge struct{ Kind, Address string }

// Installation is what gives afakt access to the repositories of one account at
// a forge.
type Installation struct {
	ID, ConnectionID    string
	Forge               Forge
	ExternalID, Account string // The account that owns it at the forge.
}
