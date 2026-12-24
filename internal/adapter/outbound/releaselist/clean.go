// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releaselist

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/theupdateframework/go-tuf/v2/metadata"
)

var (
	errUnknown     = errors.New("not a file of the list")
	errVersion     = errors.New("its version is not the one in its name")
	descriptorForm = regexp.MustCompile(`^[0-9a-f]{64}\.([1-9][0-9]*|latest)\.json$`)
)

// signing is what the role files of one version say.
type signing struct {
	at          time.Time
	files       []string
	descriptors []string // The names of those that its dev role lists.
}

// clean removes the files that no reader can still need, once timestamp.json
// names the version current. It returns one error for each file that it couldn't
// remove, which the next run tries again, or that it doesn't know.
//
// A reader accepts a timestamp for a day, and then fetches the version that it
// names. So a version stays until a day after the next one was signed, however
// old it is itself. No timestamp named a version between before, which the last
// timestamp named, and current: a run that stopped left it.
func clean(dir string, before, current int64, now time.Time) []error {
	versions, left, err := signings(filepath.Join(dir, "metadata"))
	if err != nil {
		return append(left, err)
	}

	named, replaced := map[string]bool{}, now

	for _, number := range slices.Backward(slices.Sorted(maps.Keys(versions))) {
		version := versions[number]

		if number != current && (number > before || now.Sub(replaced) > day) {
			for _, path := range version.files {
				left = append(left, os.Remove(path))
			}

			continue
		}

		replaced = version.at
		for _, name := range version.descriptors {
			named[name] = true
		}
	}

	left = append(left, cleanDescriptors(filepath.Join(dir, "targets", channel), named)...)

	return slices.DeleteFunc(left, func(err error) bool { return err == nil })
}

// signings reads the role files in folder, by version, and says which files it
// doesn't know. It doesn't check who signed them: after the online key was
// replaced, the root distrusts the old ones.
func signings(folder string) (map[int64]signing, []error, error) {
	found, err := os.ReadDir(folder)
	if err != nil {
		return nil, nil, fmt.Errorf("list metadata: %w", err)
	}

	var unknown []error

	versions := map[int64]signing{}

	for _, file := range found {
		name, path := file.Name(), filepath.Join(folder, file.Name())
		if name == "timestamp.json" || strings.HasSuffix(name, ".root.json") {
			continue
		}

		number := fileVersion(name)
		if number <= 0 || !file.Type().IsRegular() {
			unknown = append(unknown, stays(path, nil))

			continue
		}

		// Without this file, a descriptor that it names would seem unused.
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return nil, unknown, fmt.Errorf("read metadata: %w", err)
		}

		version := versions[number]

		err = version.add(name, number, data)
		if err != nil {
			unknown = append(unknown, stays(path, err))

			continue
		}

		version.files = append(version.files, path)
		versions[number] = version
	}

	return versions, unknown, nil
}

// add takes what a role file says. It was signed at its expiry less its life.
func (s *signing) add(name string, number int64, data []byte) error {
	var version int64

	if strings.HasSuffix(name, ".snapshot.json") {
		file, err := metadata.Snapshot().FromBytes(data)
		if err != nil {
			return fmt.Errorf("%w: %w", errUnknown, err)
		}

		version, s.at = file.Signed.Version, file.Signed.Expires.Add(-snapshotLife)
	} else {
		file, err := metadata.Targets().FromBytes(data)
		if err != nil {
			return fmt.Errorf("%w: %w", errUnknown, err)
		}

		version, s.at = file.Signed.Version, file.Signed.Expires.Add(-devLife)
		for target, listed := range file.Signed.Targets {
			s.descriptors = append(s.descriptors, filepath.Base(descriptor("", target, listed)))
		}
	}

	if version != number {
		return errVersion
	}

	return nil
}

// cleanDescriptors removes the descriptors in folder that aren't named, and
// returns why others stayed.
func cleanDescriptors(folder string, named map[string]bool) []error {
	found, err := os.ReadDir(folder)
	left := []error{err}

	for _, file := range found {
		name, path := file.Name(), filepath.Join(folder, file.Name())
		if named[name] {
			continue
		}

		data, err := os.ReadFile(filepath.Clean(path))
		sum := sha256.Sum256(data)

		if err != nil || !descriptorForm.MatchString(name) ||
			!strings.HasPrefix(name, hex.EncodeToString(sum[:])) {
			left = append(left, stays(path, err))

			continue
		}

		left = append(left, os.Remove(path))
	}

	return left
}

func stays(path string, reason error) error {
	return fmt.Errorf("kept %s: %w", path, cmp.Or(reason, errUnknown))
}
