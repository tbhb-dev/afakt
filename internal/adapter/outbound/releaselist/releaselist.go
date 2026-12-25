// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releaselist signs the list of releases as TUF metadata.
package releaselist

import (
	"cmp"
	"crypto"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/trustedmetadata"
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

// Platform locates one platform's bundle. Its Address is the registry artifact
// that holds every bundle and .sigstore.json file, as registry/repository@sha256:…,
// and its Digest is the bundle's own. So from one fixed reference, a host reads
// the artifact's manifest, and finds the bundle and its signature by file name.
type Platform struct {
	Address string `json:"address"`
	Digest  string `json:"digest"`
	Size    int64  `json:"size"`
}

// Release is the descriptor that clients download.
type Release struct {
	Version   string              `json:"version"`
	Commit    string              `json:"commit"`
	Sequence  int64               `json:"sequence"`
	Identity  string              `json:"identity"`
	Platforms map[string]Platform `json:"platforms"`
}

// entry is what the signed dev role records about each release.
type entry struct {
	Release   Release   `json:"release"`
	Published time.Time `json:"published"`
}

// check refuses a release that hosts must not trust.
func (r Release) check() error {
	wrong := func(field string) error { return fmt.Errorf("%w: %s", errRelease, field) }
	// The platforms that .github/release/bundle.py packs.
	names := []string{"linux_amd64", "linux_arm64", "darwin_arm64", "windows_amd64"}

	for field, missing := range map[string]bool{
		"version": r.Version == "", "commit": !commitForm.MatchString(r.Commit),
		"sequence": r.Sequence <= 0, "identity": r.Identity == "",
		"platforms": len(r.Platforms) != len(names),
	} {
		if missing {
			return wrong(field)
		}
	}

	for _, name := range names {
		platform := r.Platforms[name] // A missing one has no digest.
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
func Publish(
	dir string, rootData []byte, key ed25519.PrivateKey, release Release, now time.Time,
) (bool, []error, error) {
	now = now.UTC().Truncate(time.Second)

	err := release.check()
	if err != nil {
		return false, nil, err
	}

	root, ids, err := trust(rootData, now)
	if err != nil {
		return false, nil, err
	}

	old, err := listed(dir, root, now)
	if err != nil {
		return false, nil, err
	}

	entries := old.entries

	if slices.ContainsFunc(entries, func(old entry) bool { return release.same(old.Release) }) {
		return false, nil, nil
	}

	if len(entries) > 0 && release.Sequence <= entries[0].sequence() {
		return false, nil, errSequence
	}

	if clockBehind(entries, now) {
		return false, nil, errClock
	}

	entries = slices.Insert(entries, 0, entry{Release: release, Published: now})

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
func Renew(
	dir string, rootData, previousData []byte, key ed25519.PrivateKey, now time.Time,
) (bool, []error, error) {
	now = now.UTC().Truncate(time.Second)

	root, ids, err := trust(rootData, now)
	if err != nil {
		return false, nil, err
	}

	old, signedBy, err := renewable(dir, root, rootData, previousData, now)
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

// renewable reads the list that Renew signs again, and returns the root whose
// keys signed it.
func renewable(
	dir string, root *metadata.Metadata[metadata.RootType], rootData, previousData []byte,
	now time.Time,
) (published, *metadata.Metadata[metadata.RootType], error) {
	var err error

	signedBy := root
	if previousData != nil {
		signedBy, err = preceding(previousData, rootData)
		if err != nil {
			return published{}, nil, err
		}
	}

	old, err := listed(dir, signedBy, now)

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

func (r Release) same(other Release) bool {
	return r.Version == other.Version && r.Commit == other.Commit && r.Sequence == other.Sequence &&
		maps.EqualFunc(r.Platforms, other.Platforms, sameDigest)
}

func sameDigest(a, b Platform) bool { return a.Digest == b.Digest }

// published is what the signed files of a list hold.
type published struct {
	entries  []entry // Newest first.
	version  int64   // The highest of its files.
	current  int64   // The one that the timestamp names.
	snapshot *metadata.Metadata[metadata.SnapshotType]
	dev      *metadata.Metadata[metadata.TargetsType]
}

// listed reads the published list. A directory without metadata holds no list
// yet.
func listed(
	dir string, root *metadata.Metadata[metadata.RootType], now time.Time,
) (published, error) {
	var (
		list  published
		empty published
	)

	folder := filepath.Join(dir, "metadata")

	found, err := os.ReadDir(folder)
	// The root versions, which clients follow, are there before a list is.
	found = slices.DeleteFunc(found, func(file fs.DirEntry) bool {
		return strings.HasSuffix(file.Name(), ".root.json")
	})

	if errors.Is(err, fs.ErrNotExist) || (err == nil && len(found) == 0) {
		return empty, nil
	}

	stamp, devErr := list.read(folder, root)
	if err != nil || devErr != nil {
		return empty, errors.Join(errList, err, devErr)
	}

	list.version, err = highest(found, stamp, now)
	if err != nil {
		return empty, err
	}

	releases := maps.Clone(list.dev.Signed.Targets)
	delete(releases, latest) // It repeats the newest release.

	for path, file := range releases {
		var old entry

		if file.Custom == nil || json.Unmarshal(*file.Custom, &old) != nil {
			return empty, fmt.Errorf("%w: no release for %s", errList, path)
		}

		list.entries = append(list.entries, old)
	}

	slices.SortFunc(list.entries, newestFirst)

	return list, nil
}

// highest is the version that the next publish has to pass: the signed one, or
// that of a role file, which is at most a day ahead of the clock or signed.
func highest(found []fs.DirEntry, signed int64, now time.Time) (int64, error) {
	version, limit := signed, max(signed, now.Add(day).Unix())

	for _, file := range found {
		number := fileVersion(file.Name())
		if number > limit {
			return 0, fmt.Errorf("%w: %s is ahead of the clock", errList, file.Name())
		}

		version = max(version, number)
	}

	return version, nil
}

// fileVersion is the version in the name of a role file, or zero for any other.
func fileVersion(name string) int64 {
	prefix, rest, _ := strings.Cut(name, ".")
	suffixes := []string{channel + ".json", "targets.json", "snapshot.json"}

	number, err := strconv.ParseInt(prefix, 10, 64)
	if err != nil || !slices.Contains(suffixes, rest) {
		return 0
	}

	return number
}

// read takes the snapshot and dev role that are published, and returns the
// timestamp's version. Like a client, it takes each file's version from the
// signed file before it.
func (p *published) read(folder string, root *metadata.Metadata[metadata.RootType]) (int64, error) {
	timestamp, err := open[metadata.TimestampType](root, metadata.TIMESTAMP,
		filepath.Join(folder, "timestamp.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, errStopped
	}

	if err != nil || timestamp.Signed.Meta["snapshot.json"] == nil {
		return 0, errors.Join(errList, err)
	}

	want := timestamp.Signed.Meta["snapshot.json"].Version
	p.current = want

	p.snapshot, err = open[metadata.SnapshotType](root, metadata.SNAPSHOT,
		filepath.Join(folder, fmt.Sprintf("%d.snapshot.json", want)))
	if err != nil || p.snapshot.Signed.Version != want ||
		p.snapshot.Signed.Meta[channel+".json"] == nil {
		return 0, errors.Join(errList, err)
	}

	want = p.snapshot.Signed.Meta[channel+".json"].Version

	// The online key signs dev too, so the root's targets role verifies it.
	p.dev, err = open[metadata.TargetsType](root, metadata.TARGETS,
		filepath.Join(folder, fmt.Sprintf("%d.%s.json", want, channel)))
	if err != nil || p.dev.Signed.Version != want {
		return 0, errors.Join(errList, err)
	}

	return timestamp.Signed.Version, nil
}

// topTargets reads the top-level targets role that snapshot names.
func topTargets(
	dir string, root *metadata.Metadata[metadata.RootType],
	snapshot *metadata.Metadata[metadata.SnapshotType],
) (*metadata.Metadata[metadata.TargetsType], error) {
	named := snapshot.Signed.Meta["targets.json"]
	if named == nil {
		return nil, errList
	}

	targets, err := open[metadata.TargetsType](root, metadata.TARGETS,
		filepath.Join(dir, "metadata", fmt.Sprintf("%d.targets.json", named.Version)))
	if err != nil || targets.Signed.Version != named.Version {
		return nil, errors.Join(errList, err)
	}

	return targets, nil
}

// intact checks that each descriptor is still the one that dev describes.
func intact(dir string, files map[string]*metadata.TargetFiles) error {
	for name, file := range files {
		data, err := os.ReadFile(descriptor(dir, name, file))
		if err == nil {
			err = file.VerifyLengthHashes(data)
		}

		if err != nil {
			return errors.Join(errList, err)
		}
	}

	return nil
}

// descriptor is where the file of a target is, under a name with its digest.
func descriptor(dir, name string, file *metadata.TargetFiles) string {
	base := file.Hashes["sha256"].String() + "." + filepath.Base(name)

	return filepath.Join(dir, "targets", channel, base)
}

// open reads a published file and checks that role signed it.
func open[T metadata.Roles](
	root *metadata.Metadata[metadata.RootType], role, path string,
) (*metadata.Metadata[T], error) {
	file, err := new(metadata.Metadata[T]).FromFile(path)
	if err != nil {
		return nil, fmt.Errorf("read metadata: %w", err)
	}

	return file, errors.Join(root.VerifyDelegate(role, file))
}

// target writes a descriptor under the name that starts with its digest.
func target(dir, name string, listed entry) (*metadata.TargetFiles, error) {
	data, dataErr := json.Marshal(listed.Release)
	custom, customErr := json.Marshal(listed)

	file, err := metadata.TargetFile().FromBytes(name, data, "sha256")
	if err != nil {
		return nil, fmt.Errorf("describe %s: %w", name, err)
	}

	file.Custom = (*json.RawMessage)(&custom)

	path := descriptor(dir, name, file)

	err = errors.Join(dataErr, customErr,
		os.MkdirAll(filepath.Dir(path), dirMode), os.WriteFile(path, data, fileMode))
	if err != nil {
		return nil, fmt.Errorf("write %s: %w", name, err)
	}

	return file, nil
}

type signable interface {
	Sign(key signature.Signer) (*metadata.Signature, error)
	ToBytes(pretty bool) ([]byte, error)
}

type role struct {
	name, signedBy string
	data           signable
	flag           int // A rename puts the timestamp in place, whole.
}

// roles builds the next version of every role, with the timestamp last.
func roles(
	root *metadata.Metadata[metadata.RootType], ids []string,
	files map[string]*metadata.TargetFiles, version int64, now time.Time,
) []role {
	keys := map[string]*metadata.Key{}
	for _, id := range ids {
		keys[id] = root.Signed.Keys[id]
	}

	delegations := new(metadata.Delegations)
	delegations.Keys, delegations.Roles = keys, []metadata.DelegatedRole{{
		Name: channel, KeyIDs: ids, Threshold: 1, Terminating: true, Paths: []string{"dev/*"},
		PathHashPrefixes: nil, UnrecognizedFields: nil,
	}}
	targets := metadata.Targets(now.Add(devLife))
	targets.Signed.Delegations = delegations
	dev := metadata.Targets(now.Add(devLife))
	dev.Signed.Targets = files
	snapshot := metadata.Snapshot(now.Add(snapshotLife))
	snapshot.Signed.Meta = map[string]*metadata.MetaFiles{
		"targets.json": metadata.MetaFile(version), channel + ".json": metadata.MetaFile(version),
	}
	targets.Signed.Version, dev.Signed.Version = version, version
	snapshot.Signed.Version = version

	return []role{
		{fmt.Sprintf("%d.%s.json", version, channel), metadata.TARGETS, dev, os.O_EXCL},
		{fmt.Sprintf("%d.targets.json", version), metadata.TARGETS, targets, os.O_EXCL},
		{fmt.Sprintf("%d.snapshot.json", version), metadata.SNAPSHOT, snapshot, os.O_EXCL},
		timestampRole(version, version, now),
	}
}

func timestampRole(version, snapshot int64, now time.Time) role {
	timestamp := metadata.Timestamp(now.Add(timestampLife))
	timestamp.Signed.Meta["snapshot.json"] = metadata.MetaFile(snapshot)
	timestamp.Signed.Version = version

	return role{"timestamp.json.tmp", metadata.TIMESTAMP, timestamp, os.O_TRUNC}
}

// commit signs the roles, of which the timestamp is the last. It writes no
// metadata until all of them verify against the root.
func commit(
	dir string, root *metadata.Metadata[metadata.RootType], key ed25519.PrivateKey, all []role,
) error {
	signer, err := signature.LoadSigner(key, crypto.Hash(0))
	if err != nil {
		return fmt.Errorf("load key: %w", err)
	}

	encoded := make([][]byte, len(all))

	for index, next := range all {
		_, err = next.data.Sign(signer)
		if err == nil {
			// This fails when clients don't trust the key for the role.
			err = root.VerifyDelegate(next.signedBy, next.data)
		}

		if err == nil {
			encoded[index], err = next.data.ToBytes(false)
		}

		if err != nil {
			return fmt.Errorf("sign %s: %w", next.name, err)
		}
	}

	folder := filepath.Join(dir, "metadata")

	err = os.MkdirAll(folder, dirMode)
	for index := 0; err == nil && index < len(all); index++ {
		err = write(filepath.Join(folder, all[index].name), encoded[index], all[index].flag)
	}

	if err == nil {
		stamp := filepath.Join(folder, "timestamp.json")
		err = os.Rename(stamp+".tmp", stamp)
	}

	if err != nil {
		return fmt.Errorf("write metadata: %w", err)
	}

	return nil
}

// write creates a file, and with os.O_EXCL fails rather than reuse its name.
func write(path string, data []byte, flag int) error {
	file, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY|os.O_CREATE|flag, fileMode)
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}

	_, err = file.Write(data)

	return errors.Join(err, file.Close())
}
