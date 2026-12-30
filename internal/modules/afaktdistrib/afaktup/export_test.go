// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup

import app "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/app"

// ConnectForTest returns the updater prepared by New.
func (m *Module) ConnectForTest() (app.Updater, error) {
	return m.connect()
}
