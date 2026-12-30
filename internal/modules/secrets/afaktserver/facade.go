// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import "go.tbhb.dev/afakt/internal/modules/secrets/internal/wiring"

// Facade returns what the server's API gets.
func (m *Module) Facade() *wiring.Manager { return wiring.NewManager(&m.services) }
