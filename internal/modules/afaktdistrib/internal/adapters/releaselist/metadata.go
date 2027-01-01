// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releaselist

import (
	"crypto"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
)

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
	dir string, root *metadata.Metadata[metadata.RootType], platforms []string, now time.Time,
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
		old, err := readEntry(path, file, platforms)
		if err != nil {
			return empty, err
		}

		list.entries = append(list.entries, old)
	}

	slices.SortFunc(list.entries, newestFirst)

	return list, nil
}

func readEntry(path string, file *metadata.TargetFiles, platforms []string) (entry, error) {
	var old entry

	if file.Custom == nil || json.Unmarshal(*file.Custom, &old) != nil {
		return entry{}, fmt.Errorf("%w: no release for %s", errList, path)
	}

	err := checkPlatformSet(old.Release, platforms)
	if err != nil {
		return entry{}, fmt.Errorf("published release %q: %w", old.Release.Version, err)
	}

	return old, nil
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
