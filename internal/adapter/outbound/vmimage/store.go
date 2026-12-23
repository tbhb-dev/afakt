// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage

import (
	"context"
	"errors"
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
)

// Store reads the VM images in the folder that holds local workloads. Each is an
// archive named by its architecture and digest. A workload folder names its
// image in a "vm-image" file.
type Store struct{ Folder func() (string, error) }

// VMImages lists the images, and the digest of each workload's image.
func (s Store) VMImages(ctx context.Context) ([]vmimage.Image, []string, error) {
	root, err := s.Folder()
	if err != nil {
		return nil, nil, err
	}

	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, errors.Join(err)
	}

	var images []vmimage.Image

	for _, entry := range entries {
		name := archiveName.FindStringSubmatch(entry.Name())
		if name == nil {
			continue
		}

		// An error means that the file went away, so it's no longer an image.
		info, err := entry.Info()
		if err == nil && info.Mode().IsRegular() {
			var image vmimage.Image

			image.Digest, image.Architecture = "sha256:"+name[2], name[1]
			image.Size, image.Added = info.Size(), info.ModTime().UTC()
			images = append(images, image)
		}
	}

	uses, err := workloadImages(ctx, root)

	return images, uses, err
}

// workloadImages reads each workload's image.
func workloadImages(ctx context.Context, root string) ([]string, error) {
	dirs, err := workloadFolders(root)
	if err != nil {
		return nil, err
	}

	var uses []string

	for _, dir := range dirs {
		//nolint:gosec // Written by the image script in a private folder.
		data, err := os.ReadFile(filepath.Join(dir, "vm-image"))
		digest := strings.TrimSpace(string(data))

		if errors.Is(err, fs.ErrNotExist) || err == nil && !validDigest.MatchString(digest) {
			continue
		}

		if err != nil {
			return nil, errors.Join(err)
		}

		uses = append(uses, digest)
	}

	return uses, errors.Join(ctx.Err())
}

// workloadFolders lists the folders of the command line's workloads and of a
// server's.
func workloadFolders(root string) ([]string, error) {
	var dirs []string

	for _, state := range []string{"local", "run"} {
		folders, err := os.ReadDir(filepath.Join(root, state))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, errors.Join(err)
		}

		for _, folder := range folders {
			// Finder, for one, leaves files among the folders.
			if folder.IsDir() {
				dirs = append(dirs, filepath.Join(root, state, folder.Name()))
			}
		}
	}

	return dirs, nil
}
