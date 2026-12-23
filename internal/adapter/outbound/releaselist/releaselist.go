// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releaselist signs the list of releases as TUF metadata.
package releaselist

import (
	"crypto"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/trustedmetadata"
)

const (
	channel           = "dev"
	latest            = channel + "/latest.json"
	day               = 24 * time.Hour
	dirMode, fileMode = 0o750, 0o600
	// The top-level targets role only delegates, and lasts as long as dev.
	devLife, snapshotLife, timestampLife = 14 * day, 7 * day, day
)

var (
	errRoot   = errors.New("root is expired or unsuitable")
	errExists = errors.New("directory already has metadata: adding to a list isn't supported yet")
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

// Publish writes the first list into dir, with release as the newest one of the
// channel dev. It refuses a directory that already has metadata.
func Publish(
	dir string, rootData []byte, key ed25519.PrivateKey, release Release, now time.Time,
) error {
	now = now.UTC().Truncate(time.Second)

	root, ids, err := trust(rootData, now)
	if err != nil {
		return err
	}

	found, err := os.ReadDir(filepath.Join(dir, "metadata"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read metadata: %w", err)
	}

	if len(found) > 0 {
		return errExists
	}

	first := entry{Release: release, Published: now}
	files := map[string]*metadata.TargetFiles{}

	for _, name := range []string{latest, fmt.Sprintf("%s/%d.json", channel, release.Sequence)} {
		files[name], err = target(dir, name, first)
		if err != nil {
			return err
		}
	}

	// All roles of one publish share a version.
	return commit(dir, root, ids, key, files, now.Unix(), now)
}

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
	timestamp := metadata.Timestamp(now.Add(timestampLife))
	timestamp.Signed.Meta["snapshot.json"] = metadata.MetaFile(version)
	targets.Signed.Version, dev.Signed.Version = version, version
	snapshot.Signed.Version, timestamp.Signed.Version = version, version

	return []role{
		{fmt.Sprintf("%d.%s.json", version, channel), metadata.TARGETS, dev, os.O_EXCL},
		{fmt.Sprintf("%d.targets.json", version), metadata.TARGETS, targets, os.O_EXCL},
		{fmt.Sprintf("%d.snapshot.json", version), metadata.SNAPSHOT, snapshot, os.O_EXCL},
		{"timestamp.json.tmp", metadata.TIMESTAMP, timestamp, os.O_TRUNC},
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
