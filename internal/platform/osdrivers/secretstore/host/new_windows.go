// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package host

import "go.tbhb.dev/afakt/internal/platform/osdrivers/secretstore/windows"

// New returns a store in the Credential Manager of the user that the process runs
// as.
func New() Store {
	return Store{Driver: windows.NewCredentialManager()}
}

// ForbidPrompts does nothing, because no call of Credential Manager opens a window.
func (Store) ForbidPrompts() error { return nil }
