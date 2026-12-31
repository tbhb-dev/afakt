// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
)

// sign gives the machine an initramfs with new certificates for this boot, and
// returns the host's identity for them.
func sign(spec *workloads.Machine) (guestclient.Identity, error) {
	identity, credentials, err := bootfiles.New()
	if err != nil {
		return guestclient.Identity{}, errors.Join(err)
	}

	// An offline workload has no folder yet.
	target := filepath.Join(bootDir, signedInitrd)

	err = os.MkdirAll(bootDir, privateDir)
	if err == nil {
		err = errors.Join(credentials.WriteInitrd(spec.Initrd, target))
	}

	spec.Initrd = target

	return identity, errors.Join(err)
}

// discardSigned empties and deletes the initramfs that has the guest's key.
func discardSigned() {
	err := bootfiles.DiscardInitrd(filepath.Join(bootDir, signedInitrd))
	// ast-grep-ignore: fault-handling-002 -- The key works for one sign-in only, and later cleanup tries again.
	if err != nil {
		slog.Error("the guest's key wasn't deleted", "reason", err)
	}
}
