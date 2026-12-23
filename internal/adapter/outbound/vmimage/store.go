// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/vmimage"
)

var (
	archiveName = regexp.MustCompile(`^([a-z0-9]+)-([0-9a-f]{64})\.tar$`)
	validDigest = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

	errArchive = errors.New("not a file with an image in it")
	errRecord  = errors.New("not an image digest")
)

// Store reads the VM images in the folder that holds local workloads. Each is an
// archive named by its architecture and digest. A workload folder names its
// image in a "vm-image" file.
type Store struct{ Folder func() (string, error) }

// VMImages lists the images, and the digest of each workload's image. What it
// can't read, it skips and reports.
func (s Store) VMImages(ctx context.Context) (vmimage.Inventory, error) {
	var found vmimage.Inventory

	root, err := s.Folder()
	if err != nil {
		return found, err
	}

	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return found, errors.Join(err)
	}

	for _, entry := range entries {
		readArchive(root, entry, &found)
	}

	workloadImages(root, &found)

	return found, errors.Join(ctx.Err())
}

// readArchive adds the entry to the images, if it's an image's archive.
func readArchive(root string, entry fs.DirEntry, found *vmimage.Inventory) {
	name := archiveName.FindStringSubmatch(entry.Name())
	if name == nil {
		return
	}

	info, err := entry.Info()
	// The file went away, so it's no longer an image.
	if errors.Is(err, fs.ErrNotExist) {
		return
	}

	// An empty file is what a full disk or a crash can leave.
	if err == nil && (!info.Mode().IsRegular() || info.Size() == 0) {
		err = errArchive
	}

	if err != nil {
		path := filepath.Join(root, entry.Name())
		found.Skipped = append(found.Skipped, fmt.Errorf("%s isn't listed: %w", path, err))

		return
	}

	var image vmimage.Image

	image.Digest, image.Architecture = "sha256:"+name[2], name[1]
	image.Size, image.Added = info.Size(), info.ModTime().UTC()
	found.Images = append(found.Images, image)
}

// workloadImages reads each workload's image, in the folders of the command
// line's workloads and of a server's.
func workloadImages(root string, found *vmimage.Inventory) {
	unknown := func(err error) {
		found.Uses = append(found.Uses, "")
		found.Skipped = append(found.Skipped, fmt.Errorf("workload counts are unknown: %w", err))
	}

	for _, state := range []string{"local", "run"} {
		folders, err := os.ReadDir(filepath.Join(root, state))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			unknown(err)
		}

		for _, folder := range folders {
			// Finder, for one, leaves files among the folders.
			if !folder.IsDir() {
				continue
			}

			digest, err := readRecord(filepath.Join(root, state, folder.Name(), "vm-image"))
			if err != nil {
				unknown(err)

				continue
			}

			found.Uses = append(found.Uses, digest)
		}
	}
}

func readRecord(path string) (string, error) {
	//nolint:gosec // Written by the image script in a private folder.
	data, err := os.ReadFile(path)
	if err != nil {
		return "", errors.Join(err)
	}

	digest := strings.TrimSpace(string(data))
	if !validDigest.MatchString(digest) {
		return "", fmt.Errorf("%s: %w", path, errRecord)
	}

	return digest, nil
}
