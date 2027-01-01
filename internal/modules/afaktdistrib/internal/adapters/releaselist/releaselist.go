// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releaselist signs the list of releases as TUF metadata.
package releaselist

import (
	"cmp"
	"crypto/ed25519"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/trustedmetadata"

	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
)

const (
	channel = "dev"
	latest  = channel + "/latest.json"
	day     = 24 * time.Hour
	// Releases older than maxAge leave the list, except for the newest keep.
	maxAge, keep      = 14 * day, 10
	dirMode, fileMode = 0o750, 0o600
	// The top-level targets role only delegates, and lasts as long as dev.
	devLife, snapshotLife, timestampLife = 14 * day, 7 * day, day
)

var (
	errSequence = errors.New("sequence is not higher than the newest release")
	errList     = errors.New("published list is incomplete")
	errRoot     = errors.New("root is expired or unsuitable")
	errClock    = errors.New("clock is behind the newest release")
	errRelease  = errors.New("release is invalid")
	errPlatform = errors.New("invalid --platform value")
	errNoList   = errors.New("no list to renew: publish a release first")
	errStopped  = errors.New("no timestamp.json: restore the directory from its history, " +
		"and discard it only if nothing was ever published")
	errForged = errors.New("the list's version is far ahead of the clock: restore " +
		"the directory from its history to before the key leaked")
)

var (
	commitForm = regexp.MustCompile(`^[0-9a-f]{40}$`)
	digestForm = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	// A registry host and a repository, without a tag, digest or scheme.
	repositoryForm = regexp.MustCompile(`^[a-z0-9.-]+(:[0-9]+)?(/[a-z0-9]+([._-]+[a-z0-9]+)*)+$`)
)

// entry is what the signed dev role records about each release.
type entry struct {
	Release   release.Release `json:"release"`
	Published time.Time       `json:"published"`
}

func checkPlatformSet(listed release.Release, names []string) error {
	if len(listed.Platforms) != len(names) {
		return fmt.Errorf("%w: platforms", errRelease)
	}

	for _, name := range names {
		if _, found := listed.Platforms[name]; !found {
			return fmt.Errorf("%w: %s digest", errRelease, name)
		}
	}

	return nil
}

// check refuses a release that hosts must not trust.
func check(listed release.Release, names []string) error {
	wrong := func(field string) error { return fmt.Errorf("%w: %s", errRelease, field) }
	for field, missing := range map[string]bool{
		"version": listed.Version == "", "commit": !commitForm.MatchString(listed.Commit),
		"sequence": listed.Sequence <= 0, "identity": listed.Identity == "",
	} {
		if missing {
			return wrong(field)
		}
	}

	err := checkPlatformSet(listed, names)
	if err != nil {
		return err
	}

	for _, name := range names {
		platform := listed.Platforms[name]
		repository, artifact, _ := strings.Cut(platform.Address, "@")

		switch {
		case !digestForm.MatchString(platform.Digest):
			return wrong(name + " digest")
		case platform.Size <= 0:
			return wrong(name + " size")
		// An artifact's digest is never that of a file in it.
		case !repositoryForm.MatchString(repository) || !digestForm.MatchString(artifact) ||
			artifact == platform.Digest:
			return wrong(name + " address")
		}
	}

	return nil
}

// Signer signs the list and its root file at the time that Now returns.
type Signer struct {
	Now   func() time.Time
	names []string
}

// WithPlatforms returns a signer for releases with the given platform names.
func (s Signer) WithPlatforms(names []string) Signer {
	s.names = names

	return s
}

// Publish adds a release to the list in dir as the newest one of the channel
// dev, and reports whether it did. It does nothing when the list holds it with
// the same bundle digests. It refuses an invalid release before it signs anything.
//
// Like Renew, it then removes the files that no reader can still need. The new
// list is in place by then, so it only returns why any other file stayed.
//
// It can't tell that all of dir, or only its signed timestamp.json, was put back
// to an older state, which rewinds the list. So dir must come from the protected
// repository's history, never from a download of the website.
func (s Signer) Publish(
	dir string, rootData []byte, key ed25519.PrivateKey, next release.Release,
) (bool, []error, error) {
	now := s.Now().UTC().Truncate(time.Second)

	names, err := s.platforms()
	if err != nil {
		return false, nil, err
	}

	err = check(next, names)
	if err != nil {
		return false, nil, err
	}

	root, ids, err := trust(rootData, now)
	if err != nil {
		return false, nil, err
	}

	old, err := listed(dir, root, names, now)
	if err != nil {
		return false, nil, err
	}

	entries := old.entries

	if slices.ContainsFunc(entries, func(old entry) bool { return same(next, old.Release) }) {
		return false, nil, nil
	}

	if len(entries) > 0 && next.Sequence <= entries[0].sequence() {
		return false, nil, errSequence
	}

	if clockBehind(entries, now) {
		return false, nil, errClock
	}

	entries = slices.Insert(entries, 0, entry{Release: next, Published: now})

	recent := min(keep, len(entries))
	expired := func(e entry) bool { return now.Sub(e.Published) > maxAge }
	older := slices.DeleteFunc(entries[recent:], expired)

	left, err := signAll(dir, root, ids, key, entries[:recent+len(older)], old, now)

	return err == nil, left, err
}

// Renew signs the list in dir again before it expires, with the same releases,
// and reports whether it signed every role. Otherwise it signs only a new
// timestamp.json for the same snapshot. It never starts a list, and it has the
// same limit as Publish on where dir comes from.
//
// previousData is nil, except once after the online key was replaced. It then
// is the root version right before rootData, which has to have signed the files
// of the list, and Renew signs every role with the new key.
func (s Signer) Renew(
	dir string, rootData, previousData []byte, key ed25519.PrivateKey,
) (bool, []error, error) {
	now := s.Now().UTC().Truncate(time.Second)

	names, err := s.platforms()
	if err != nil {
		return false, nil, err
	}

	root, ids, err := trust(rootData, now)
	if err != nil {
		return false, nil, err
	}

	old, signedBy, err := renewable(dir, root, rootData, previousData, names, now)
	if err != nil {
		return false, nil, err
	}

	targets, err := topTargets(dir, signedBy, old.snapshot)
	if err == nil {
		err = intact(dir, old.dev.Signed.Targets)
	}

	if err != nil {
		return false, nil, err
	}

	if previousData != nil || due(old, targets, now) {
		left, err := signAll(dir, root, ids, key, old.entries, old, now)

		return err == nil, left, err
	}

	stamp := timestampRole(max(old.version+1, now.Unix()), old.snapshot.Signed.Version, now)

	err = commit(dir, root, key, []role{stamp})
	if err != nil {
		return false, nil, err
	}

	return false, clean(dir, old.current, old.current, now), nil
}

// platforms returns the platform names that each release must contain.
func (s Signer) platforms() ([]string, error) {
	if len(s.names) == 0 {
		// The platforms that ci/release/bundle.py packs.
		return []string{"linux_amd64", "linux_arm64", "darwin_arm64", "windows_amd64"}, nil
	}

	seen := make(map[string]bool, len(s.names))
	for _, name := range s.names {
		switch {
		case strings.TrimSpace(name) == "":
			return nil, fmt.Errorf("%w: platform name is empty", errPlatform)
		case seen[name]:
			return nil, fmt.Errorf("%w: platform %q was given more than once", errPlatform, name)
		}

		seen[name] = true
	}

	return s.names, nil
}

// renewable reads the list that Renew signs again, and returns the root whose
// keys signed it.
func renewable(
	dir string, root *metadata.Metadata[metadata.RootType], rootData, previousData []byte,
	names []string, now time.Time,
) (published, *metadata.Metadata[metadata.RootType], error) {
	var err error

	signedBy := root
	if previousData != nil {
		signedBy, err = preceding(previousData, rootData)
		if err != nil {
			return published{}, nil, err
		}
	}

	old, err := listed(dir, signedBy, names, now)

	switch {
	case err != nil:
	// Whoever has a replaced key can sign any version, so none far ahead is
	// carried on.
	case previousData != nil && old.version > now.Add(day).Unix():
		err = errForged
	case len(old.entries) == 0:
		err = errNoList
	case clockBehind(old.entries, now):
		err = errClock
	}

	return old, signedBy, err
}

// due reports whether any role that lasts past a timestamp is at half its life.
func due(old published, targets *metadata.Metadata[metadata.TargetsType], now time.Time) bool {
	half := func(expires time.Time, life time.Duration) bool { return expires.Sub(now) < life/2 }

	return half(old.snapshot.Signed.Expires, snapshotLife) ||
		half(old.dev.Signed.Expires, devLife) || half(targets.Signed.Expires, devLife)
}

// preceding returns the root in previousData, which may have expired, when
// rootData is its next version and its root key signed both.
func preceding(previousData, rootData []byte) (*metadata.Metadata[metadata.RootType], error) {
	trusted, err := trustedmetadata.New(previousData)
	if err != nil {
		return nil, fmt.Errorf("verify previous root: %w", err)
	}

	previous := trusted.Root

	_, err = trusted.UpdateRoot(rootData)
	if err != nil {
		return nil, fmt.Errorf("the root doesn't follow the previous one: %w", err)
	}

	return previous, nil
}

func clockBehind(entries []entry, now time.Time) bool {
	return slices.ContainsFunc(entries, func(old entry) bool { return now.Before(old.Published) })
}

// signAll writes the descriptor of each entry, newest first, signs every role,
// and then cleans dir.
func signAll(
	dir string, root *metadata.Metadata[metadata.RootType], ids []string, key ed25519.PrivateKey,
	entries []entry, old published, now time.Time,
) ([]error, error) {
	files := map[string]*metadata.TargetFiles{}

	var err error

	files[latest], err = target(dir, latest, entries[0])
	if err != nil {
		return nil, err
	}

	for _, next := range entries {
		name := fmt.Sprintf("%s/%d.json", channel, next.Release.Sequence)

		files[name], err = target(dir, name, next)
		if err != nil {
			return nil, err
		}
	}

	// All roles signed together share a version, above that of every file.
	version := max(old.version+1, now.Unix())

	err = commit(dir, root, key, roles(root, ids, files, version, now))
	if err != nil {
		return nil, err
	}

	return clean(dir, old.current, version, now), nil
}

func (e entry) sequence() int64 { return e.Release.Sequence }

func newestFirst(a, b entry) int { return cmp.Compare(b.sequence(), a.sequence()) }

// trust returns a root that can sign a list, and the online key's identifiers.
func trust(data []byte, now time.Time) (*metadata.Metadata[metadata.RootType], []string, error) {
	trusted, err := trustedmetadata.New(data)
	if err != nil {
		return nil, nil, fmt.Errorf("verify root: %w", err)
	}

	signed, online := &trusted.Root.Signed, trusted.Root.Signed.Roles[metadata.TARGETS]
	if online == nil || !signed.ConsistentSnapshot || signed.IsExpired(now) {
		return nil, nil, errRoot
	}

	return trusted.Root, online.KeyIDs, nil
}

func same(one, other release.Release) bool {
	return one.Version == other.Version && one.Commit == other.Commit &&
		one.Sequence == other.Sequence &&
		maps.EqualFunc(one.Platforms, other.Platforms, sameDigest)
}

func sameDigest(a, b release.Platform) bool { return a.Digest == b.Digest }
