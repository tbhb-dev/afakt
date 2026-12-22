// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

const (
	archiveType   = "application/vnd.afakt.vm.v1.tar"
	archFile      = "architecture"
	sumsFile      = "SHA256SUMS"
	smallLimit    = 4096 // The architecture and checksum files.
	rootFSFile    = "base"
	kernelFile    = "kernel"
	initrdFile    = "initrd"
	manifestLocal = "manifest.json"
)

// summed are the files that SHA256SUMS covers, in the order that build.sh uses.
func summed() []string { return []string{archFile, rootFSFile, kernelFile, initrdFile} }

// Archive fetches the VM archive that reference names, verifies it for arch and
// unpacks its files into dir, a private folder of the caller.
func (f Fetcher) Archive(ctx context.Context, reference, arch, dir string) error {
	puller, err := f.open(reference)
	// Don't name a reference that didn't parse: it may hold a password.
	if err != nil {
		return err
	}

	defer puller.finish()

	err = puller.archive(ctx, arch, dir)
	if err != nil {
		return fmt.Errorf("fetch %s: %w", reference, err)
	}

	return nil
}

func (p *pull) archive(ctx context.Context, arch, dir string) error {
	desc, err := p.resolve(ctx)
	if err != nil {
		return err
	}

	var manifest ocispec.Manifest

	err = p.document(ctx, desc, filepath.Join(dir, manifestLocal), &manifest)
	if err != nil {
		return err
	}

	err = os.Remove(filepath.Join(dir, manifestLocal))
	if err != nil {
		return errors.Join(err)
	}

	if len(manifest.Layers) != 1 || manifest.Layers[0].MediaType != archiveType {
		return fmt.Errorf("invalid VM archive layer for %s: %w", desc.Digest, os.ErrInvalid)
	}

	layer := manifest.Layers[0]

	err = check(layer, archiveLimit)
	if err != nil {
		return err
	}

	p.total, p.done = layer.Size, 0
	archive := filepath.Join(dir, arch+".tar")

	err = p.place(ctx, layer, false, archive)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(archive) }()

	err = unpack(archive, arch, dir)
	if err != nil {
		// A bad publication stays out of the cache.
		_ = os.Remove(Cache{Dir: p.Cache}.entry(layer.Digest.String()))

		return fmt.Errorf("VM archive failed verification for %s (layer %s): %w",
			desc.Digest, layer.Digest, err)
	}

	return nil
}

// document fetches a manifest or an index to dest and decodes it.
func (p *pull) document(ctx context.Context, desc ocispec.Descriptor, dest string, into any) error {
	err := p.place(ctx, desc, true, dest)
	if err != nil {
		return err
	}

	return decode(dest, desc, into)
}

func decode(path string, desc ocispec.Descriptor, into any) error {
	//nolint:gosec // Verified content in a private folder.
	data, err := os.ReadFile(path)
	if err != nil {
		return errors.Join(err)
	}

	// The decoder's error can repeat the registry's words.
	if json.Unmarshal(data, into) != nil {
		return fmt.Errorf("%s isn't valid JSON: %w", desc.Digest, os.ErrInvalid)
	}

	return nil
}

// unpack writes the named files of the archive into dir and verifies them
// against its checksums and against arch.
func unpack(archive, arch, dir string) error {
	//nolint:gosec // Verified content in a private folder.
	file, err := os.Open(archive)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = file.Close() }()

	sums, err := extractNamed(file, dir)
	if err != nil {
		return err
	}

	return verifyFiles(sums, arch, dir)
}

// extractNamed writes the named files of an archive into dir and returns their
// checksums. Every other entry stays packed.
func extractNamed(archive io.Reader, dir string) (map[string]string, error) {
	sums := make(map[string]string)

	for reader := tar.NewReader(archive); ; {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return sums, nil
		}

		if err != nil {
			return nil, fmt.Errorf("read the archive: %w", err)
		}

		name := header.Name
		if name != sumsFile && !slices.Contains(summed(), name) {
			continue
		}

		// A sparse file declares more than the archive holds.
		if _, twice := sums[name]; twice || header.Typeflag != tar.TypeReg ||
			header.Size > limit(name) {
			return nil, fmt.Errorf("the entry %s isn't one plain file within its limit: %w",
				name, os.ErrInvalid)
		}

		//nolint:gosec // The name is one of the fixed names.
		sums[name], err = extract(reader, filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
	}
}

// limit is the largest size of the named file.
func limit(name string) int64 {
	if name == sumsFile || name == archFile {
		return smallLimit
	}

	return archiveLimit
}

func verifyFiles(sums map[string]string, arch, dir string) error {
	var want strings.Builder

	for _, name := range summed() {
		if sums[name] == "" {
			return fmt.Errorf("%s is missing: %w", name, os.ErrNotExist)
		}

		fmt.Fprintf(&want, "%s  %s\n", sums[name], name)
	}

	// Compare the whole list: checking only its own entries would allow gaps.
	//nolint:gosec // Just written to the private folder.
	got, err := os.ReadFile(filepath.Join(dir, sumsFile))
	if err != nil || string(got) != want.String() {
		return errors.Join(fmt.Errorf("the checksums don't match: %w", os.ErrInvalid), err)
	}

	//nolint:gosec // Just written to the private folder.
	built, err := os.ReadFile(filepath.Join(dir, archFile))
	if err != nil || strings.TrimRight(string(built), "\n") != arch {
		return errors.Join(fmt.Errorf("the architecture isn't %s: %w", arch, os.ErrInvalid), err)
	}

	return nil
}

// extract writes one entry to a new file and returns its checksum.
func extract(from io.Reader, path string) (string, error) {
	//nolint:gosec // A fixed name in a private folder.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, privateFile)
	if err != nil {
		return "", errors.Join(err)
	}

	sum := sha256.New()
	_, err = io.Copy(io.MultiWriter(file, sum), from)

	return hex.EncodeToString(sum.Sum(nil)), errors.Join(err, file.Close())
}
