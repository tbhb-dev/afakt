// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package forge

import "go.tbhb.dev/afakt/internal/platform/history"

// ProviderKind is the kind of a forge provider in the history and the events.
const ProviderKind history.Kind = "forge-provider"

// Provider is a forge at one address.
type Provider struct {
	ID      string
	Kind    string // Which forge, such as "github".
	Address string
}
