// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/store"
)

// shortly is how long a save gets to show that it doesn't wait.
const shortly = 200 * time.Millisecond

// checkLock removes an installation while an add has it, so that no add can get
// a repository through an installation that was removed before it committed.
func checkLock(t *testing.T, env world) {
	t.Helper()

	_, installation := env.first.installed(t, forgeAddress, "1", forge.InstallationActive)
	installation.ID, installation.State = "", forge.InstallationRemoved
	records := store.New(env.first.handle)

	var (
		saved   = make(chan error, 1)
		tooSoon bool
	)

	// The save's context isn't that of the transaction, which it would join.
	remove := func() {
		_, failure := env.second.installations.Save(t.Context(), installation)
		saved <- failure
	}

	must(t, records.InTx(t.Context(), func(ctx context.Context) error {
		_, err := records.LockInstallation(ctx, forgeAddress, "1")

		go remove()

		select {
		case failure := <-saved:
			tooSoon = true

			saved <- failure
		case <-time.After(shortly):
		}

		return err
	}))
	must(t, <-saved)

	if tooSoon {
		t.Error("a save didn't wait for the transaction that locked the installation")
	}
}
