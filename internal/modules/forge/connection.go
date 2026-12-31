// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package forge

import "go.tbhb.dev/afakt/internal/platform/history"

// ConnectionKind is the kind of a connection in the history and the events.
const ConnectionKind history.Kind = "forge-connection"

// ConnectionState says whether a connection still gives access.
type ConnectionState string

// The states of a connection. A removed one stays, because integrations and
// repositories point to it.
const (
	ConnectionActive  ConnectionState = "active"
	ConnectionRemoved ConnectionState = "removed"
)

// Connection is what gives afakt access to the repositories of one account at
// a forge.
type Connection struct {
	ID         string
	ProviderID string
	ExternalID string // The provider's ID for the access, such as a GitHub App installation ID.
	Account    string // The name of the account at the forge.
	State      ConnectionState
}
