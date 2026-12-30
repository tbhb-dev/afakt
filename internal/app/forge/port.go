// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package forge is the port to a forge, such as GitHub: the calls that afakt makes there.
package forge

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/forge"
)

// Port makes calls of a forge as an App. It keeps no App and no key. Every error is a *forge.Error, unless the
// caller's context has ended. A call sets its own limits, so it can't run inside faults.Call or faults.Retry.
type Port interface {
	// OpenPull returns the open pull of the source branch into the target branch that the App itself opened, and
	// opens one if there's none. A pull that it finds can have another head commit than the one that the caller
	// pushed, so the caller compares Head. The same call is safe to make again, also after a lost answer, as long
	// as nobody has closed or merged the pull.
	OpenPull(
		ctx context.Context, app forge.App, repo forge.Repository, pull forge.NewPull,
	) (forge.Pull, error)
}
