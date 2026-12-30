// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver

import "go.tbhb.dev/afakt/internal/modules/models/internal/wiring"

// Facade returns what the server's API gets. It shares the gateway's profiles, so a deleted
// one also leaves the gateway's memory.
func (m *Module) Facade() *wiring.ProfileManager {
	return wiring.NewProfileManager(m.profiles)
}
