// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package forge

import "go.tbhb.dev/afakt/internal/platform/history"

// InstallationKind is the kind of an installation in the history and the events.
const InstallationKind history.Kind = "forge-installation"

// InstallationState says whether an installation still gives access.
type InstallationState string

// The states of an installation. A removed one stays, because integrations and
// repositories point to it.
const (
	InstallationActive  InstallationState = "active"
	InstallationRemoved InstallationState = "removed"
)

// Installation is what gives afakt access to the repositories of one account at
// a forge.
type Installation struct {
	ID           string
	ConnectionID string
	ExternalID   string // The ID at the forge.
	Account      string // The name of the account at the forge.
	State        InstallationState
}
