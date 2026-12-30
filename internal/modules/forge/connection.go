// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package forge

import "go.tbhb.dev/afakt/internal/platform/history"

// ConnectionKind is the kind of a forge connection in the history and the events.
const ConnectionKind history.Kind = "forge-connection"

// Connection is a forge at one address.
type Connection struct {
	ID      string
	Kind    string // Which forge, such as "github".
	Address string
}
