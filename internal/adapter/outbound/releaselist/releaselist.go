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
	"slices"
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
)

// Platform locates one platform's bundle.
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

// Publish adds a release to the list in dir as the newest one of the channel
// dev. It does nothing when the list holds it with the same digests.
func Publish(
	dir string, rootData []byte, key ed25519.PrivateKey, release Release, now time.Time,
) error {
	now = now.UTC().Truncate(time.Second)

	root, ids, err := trust(rootData, now)
	if err != nil {
		return err
	}

	entries, version, err := listed(dir, root)
	if err != nil {
		return err
	}

	slices.SortFunc(entries, newestFirst)

	if slices.ContainsFunc(entries, func(old entry) bool { return release.same(old.Release) }) {
		return nil
	}

	if len(entries) > 0 && release.Sequence <= entries[0].sequence() {
		return errSequence
	}

	entries = slices.Insert(entries, 0, entry{Release: release, Published: now})

	files := map[string]*metadata.TargetFiles{}
	recent := min(keep, len(entries))
	expired := func(e entry) bool { return now.Sub(e.Published) > maxAge }
	older := slices.DeleteFunc(entries[recent:], expired)

	files[latest], err = target(dir, latest, entries[0])
	if err != nil {
		return err
	}

	for _, old := range entries[:recent+len(older)] {
		name := fmt.Sprintf("%s/%d.json", channel, old.Release.Sequence)

		files[name], err = target(dir, name, old)
		if err != nil {
			return err
		}
	}

	// All roles of one publish share a version. The clock keeps it new even
	// after a run that stopped before it wrote its timestamp.
	return commit(dir, root, ids, key, files, max(version+1, now.Unix()), now)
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

// listed reads the releases that the published list holds, and the version of
// its timestamp. A directory without a timestamp holds no list yet.
func listed(dir string, root *metadata.Metadata[metadata.RootType]) ([]entry, int64, error) {
	folder := filepath.Join(dir, "metadata")

	timestamp, err := metadata.Timestamp().FromFile(filepath.Join(folder, "timestamp.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}

	if err == nil {
		err = root.VerifyDelegate(metadata.TIMESTAMP, timestamp)
	}

	if err != nil || timestamp.Signed.Meta["snapshot.json"] == nil {
		return nil, 0, errors.Join(errList, err)
	}

	name := fmt.Sprintf("%d.%s.json", timestamp.Signed.Meta["snapshot.json"].Version, channel)

	dev, err := metadata.Targets().FromFile(filepath.Join(folder, name))
	if err == nil {
		// The online key signs dev too, so the root's targets role verifies it.
		err = root.VerifyDelegate(metadata.TARGETS, dev)
	}

	if err != nil {
		return nil, 0, errors.Join(errList, err)
	}

	var entries []entry

	delete(dev.Signed.Targets, latest) // It repeats the newest release.

	for path, file := range dev.Signed.Targets {
		var old entry

		if file.Custom == nil || json.Unmarshal(*file.Custom, &old) != nil {
			return nil, 0, fmt.Errorf("%w: no release for %s", errList, path)
		}

		entries = append(entries, old)
	}

	return entries, timestamp.Signed.Version, nil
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

	base := file.Hashes["sha256"].String() + "." + filepath.Base(name)
	path := filepath.Join(dir, "targets", channel, base)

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
	flag           int // Only the timestamp may replace a file.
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
	timestamp := metadata.Timestamp(now.Add(timestampLife))
	timestamp.Signed.Meta["snapshot.json"] = metadata.MetaFile(version)
	targets.Signed.Version, dev.Signed.Version = version, version
	snapshot.Signed.Version, timestamp.Signed.Version = version, version

	return []role{
		{fmt.Sprintf("%d.%s.json", version, channel), metadata.TARGETS, dev, os.O_EXCL},
		{fmt.Sprintf("%d.targets.json", version), metadata.TARGETS, targets, os.O_EXCL},
		{fmt.Sprintf("%d.snapshot.json", version), metadata.SNAPSHOT, snapshot, os.O_EXCL},
		{"timestamp.json", metadata.TIMESTAMP, timestamp, os.O_TRUNC},
	}
}

// commit signs every role. It writes no metadata until all of them verify
// against the root, and writes the timestamp last.
func commit(
	dir string, root *metadata.Metadata[metadata.RootType], ids []string, key ed25519.PrivateKey,
	files map[string]*metadata.TargetFiles, version int64, now time.Time,
) error {
	signer, err := signature.LoadSigner(key, crypto.Hash(0))
	if err != nil {
		return fmt.Errorf("load key: %w", err)
	}

	all := roles(root, ids, files, version, now)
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
