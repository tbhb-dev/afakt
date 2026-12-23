// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasefeed

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/trustedmetadata"
)

func parses[T metadata.Roles](data []byte) error {
	_, err := new(metadata.Metadata[T]).FromBytes(data)

	return err //nolint:wrapcheck // Only whether it failed counts.
}

// repair removes what go-tuf can't read, which would stop every later refresh.
func repair(dir string) error {
	var failed error

	for role, parse := range map[string]func([]byte) error{
		metadata.ROOT:      parses[metadata.RootType],
		metadata.TIMESTAMP: parses[metadata.TimestampType],
		metadata.SNAPSHOT:  parses[metadata.SnapshotType],
		metadata.TARGETS:   parses[metadata.TargetsType],
		channel:            parses[metadata.TargetsType],
	} {
		path := filepath.Clean(filepath.Join(dir, role+".json"))

		data, err := os.ReadFile(path)
		if err == nil {
			err = parse(data)
		}

		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = errors.Join(failed, os.RemoveAll(path))
		}
	}

	return failed
}

// newestRoot returns the stored root if it is newer than the built-in one, and
// the built-in root's key signed it. Else a list could go back to an older
// root, and to an online key that was since replaced.
func newestRoot(dir string, builtIn []byte) []byte {
	trusted, trustedErr := trustedmetadata.New(builtIn)
	data, readErr := os.ReadFile(filepath.Clean(dir + "/root.json"))
	stored, err := metadata.Root().FromBytes(data)

	if errors.Join(trustedErr, readErr, err) != nil || trusted == nil || stored == nil ||
		trusted.Root.VerifyDelegate(metadata.ROOT, stored) != nil ||
		stored.Signed.Version <= trusted.Root.Signed.Version {
		return builtIn
	}

	return data
}

// notOlder refuses a dev role below the one seen before, and puts that one back.
// go-tuf takes the version from the snapshot, so this counts when the snapshot
// and timestamp are lost.
func notOlder(now trustedmetadata.TrustedMetadata, path string, seen []byte) error {
	old, err := metadata.Targets().FromBytes(seen)
	dev := now.Targets[channel]

	// The online key signs dev too. One that the root distrusts proves nothing.
	if err != nil || dev == nil || now.Root.VerifyDelegate(metadata.TARGETS, old) != nil ||
		dev.Signed.Version >= old.Signed.Version {
		return nil //nolint:nilerr // Neither does a damaged one.
	}

	return errors.Join(&metadata.ErrBadVersionNumber{Msg: "older than the list seen before"},
		os.WriteFile(path, seen, 0o600)) //nolint:gosec,mnd // In stateDir.
}
