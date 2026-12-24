// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/opencontainers/go-digest"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const (
	// The largest index, manifest or configuration, and the most of them that one choice reads.
	maxDocument, maxDocuments = 4 << 20, 100
	maxUser                   = 255

	// Docker's names for an index and a manifest.
	dockerList     = "application/vnd.docker.distribution.manifest.list.v2+json"
	dockerManifest = "application/vnd.docker.distribution.manifest.v2+json"
)

var errUnfit = errors.New("the guest can't take it")

// Image is a workload image as a disk, with what its configuration says to run.
type Image struct {
	Disk       string   `json:"disk"`       // the disk's file
	Entrypoint []string `json:"entrypoint"` // the image's entrypoint
	Cmd        []string `json:"cmd"`        // the image's default command
	Env        []string `json:"env"`
	User       string   `json:"user"`       // Empty when the image names none.
	WorkingDir string   `json:"workingDir"` // Empty when the image names none.
}

// Image returns the Linux image for arch from the OCI layout in the folder layout. A sum names the
// one entry of the layout's index to take it from, and an empty one lets every entry count. It
// writes the image's disk unless the cache has it. The disk's name is the chain digest of the layers
// and arch.
//
//nolint:cyclop,funlen // The steps in order, each with its refusal.
func (c Cache) Image(
	ctx context.Context, layout, arch string, sum digest.Digest,
) (Image, error) {
	var index ocispec.Index

	data, err := readDocument(filepath.Join(layout, ocispec.ImageIndexFile))
	if err == nil {
		err = json.Unmarshal(data, &index)
	}

	if err != nil {
		return Image{}, fmt.Errorf("image layout %s: %w", layout, err)
	}

	list, err := named(index.Manifests, sum)
	if err != nil {
		return Image{}, err
	}

	left := maxDocuments
	manifest, config, err := choose(layout, arch, list, &left)

	switch {
	case err != nil:
		return Image{}, err
	case manifest == nil:
		return Image{}, fmt.Errorf("%w: it has no image for linux/%s", errRefused, arch)
	case len(manifest.Layers) == 0 || len(manifest.Layers) != len(config.RootFS.DiffIDs):
		return Image{}, fmt.Errorf("%w: its layers and diff IDs don't pair up", errRefused)
	}

	var chain digest.Digest

	layers := make([]Layer, 0, len(manifest.Layers))

	for number, desc := range manifest.Layers {
		name, err := blobFile(layout, desc.Digest)
		if err != nil {
			return Image{}, err
		}

		diffID := config.RootFS.DiffIDs[number]
		layers = append(layers, Blob(ctx, name, desc, diffID.String()))

		// The OCI image specification's chain ID.
		if number == 0 {
			chain = diffID
		} else {
			chain = digest.FromString(chain.String() + " " + diffID.String())
		}
	}

	image, err := runs(config.Config)
	// The first diff ID is the whole chain of one layer, and it names a file.
	if chain.Validate() != nil {
		err = fmt.Errorf("%w: a diff ID isn't a digest", errRefused)
	}

	if err != nil {
		return Image{}, err
	}

	image.Disk = filepath.Join(c.dir, chain.Encoded()+"-"+arch+".erofs")

	// Only a whole disk has the name, so one that's there is ready.
	_, err = os.Stat(image.Disk)
	if errors.Is(err, fs.ErrNotExist) {
		err = Publish(image.Disk, layers...)
	}

	if err != nil {
		return Image{}, fmt.Errorf("image disk %s: %w", image.Disk, err)
	}

	// The cache's cleanup takes the oldest first. A failure only makes the disk go sooner.
	_ = os.Chtimes(image.Disk, time.Time{}, time.Now())

	return image, nil
}

// named keeps the entries with the digest sum, or all of them if sum is empty.
func named(list []ocispec.Descriptor, sum digest.Digest) ([]ocispec.Descriptor, error) {
	if sum == "" {
		return list, nil
	}

	list = slices.DeleteFunc(list, func(desc ocispec.Descriptor) bool { return desc.Digest != sum })
	if len(list) == 0 {
		return nil, fmt.Errorf("%w: its index doesn't list %.80q", errRefused, sum)
	}

	return list, nil
}

// choose returns the first image for arch that the descriptors list, also through other indexes. It
// returns no manifest when there's none. left counts down the documents that it may still read.
//
//nolint:cyclop,gocognit // One loop, with a case for each kind of descriptor and each way to lie.
func choose(layout, arch string, list []ocispec.Descriptor, left *int) (
	*ocispec.Manifest, ocispec.Image, error,
) {
	var config ocispec.Image

	for _, desc := range list {
		nested := desc.MediaType == ocispec.MediaTypeImageIndex || desc.MediaType == dockerList
		single := desc.MediaType == ocispec.MediaTypeImageManifest ||
			desc.MediaType == dockerManifest
		said := desc.Platform

		if !nested && !single || said != nil && (said.OS != "linux" || said.Architecture != arch) {
			continue
		}

		var document struct {
			ocispec.Manifest

			Manifests []ocispec.Descriptor `json:"manifests"`
		}

		if *left--; *left < 0 {
			return nil, config, fmt.Errorf("%w: it has too many indexes and manifests", errRefused)
		}

		err := decode(layout, desc, &document)
		if err == nil && single {
			err = decode(layout, document.Config, &config)
		}

		if err != nil {
			return nil, config, err
		}

		switch {
		case nested:
			manifest, found, err := choose(layout, arch, document.Manifests, left)
			if manifest != nil || err != nil {
				return manifest, found, err
			}
		case config.OS == "linux" && config.Architecture == arch:
			return &document.Manifest, config, nil
		case said != nil:
			return nil, config, fmt.Errorf(
				"%w: the index says linux/%s for an image of %.20q/%.20q",
				errRefused,
				arch,
				config.OS,
				config.Architecture,
			)
		}
	}

	return nil, config, nil
}

// runs takes from a configuration what the guest needs, and refuses what the guest can't take.
func runs(config ocispec.ImageConfig) (Image, error) {
	args := slices.Concat(config.Entrypoint, config.Cmd)
	// The guest's own limits on a command's words, variables and folder.
	command := rpc.ContainerCreate{
		ID: "", Image: "", Args: args, Env: config.Env, Dir: config.WorkingDir,
		TTY: false, Security: rpc.ContainerSecurity{Root: false}, AddOns: nil,
	}
	words := strings.Join(slices.Concat(args, config.Env,
		[]string{config.User, config.WorkingDir}), "")

	_, err := command.MarshalBinary()

	switch {
	case err != nil:
	case strings.ContainsRune(words, 0) || len(config.User) > maxUser:
		err = fmt.Errorf("%w: a value holds a zero byte, or the user is too long", errUnfit)
	case len(args) > 0 && strings.HasPrefix(args[0], "-"):
		err = fmt.Errorf("%w: the command starts with -", errUnfit)
	case slices.ContainsFunc(config.Env, func(v string) bool { return strings.Index(v, "=") < 1 }):
		err = fmt.Errorf("%w: a variable isn't NAME=value", errUnfit)
	case config.WorkingDir != "" && !path.IsAbs(config.WorkingDir):
		err = fmt.Errorf("%w: the working folder isn't an absolute path", errUnfit)
	}

	if err != nil {
		return Image{}, fmt.Errorf("%w: its configuration: %w", errRefused, err)
	}

	return Image{"", config.Entrypoint, config.Cmd, config.Env, config.User, config.WorkingDir}, nil
}

// blobFile is the file of a digest in the layout. The digest is checked before it names a path.
func blobFile(layout string, sum digest.Digest) (string, error) {
	err := sum.Validate()
	if err != nil || sum.Algorithm() != digest.SHA256 {
		return "", fmt.Errorf("%w: %.80q isn't a sha256 digest", errRefused, sum)
	}

	return filepath.Join(layout, ocispec.ImageBlobsDir, "sha256", sum.Encoded()), nil
}

// decode reads the document that desc describes, once its size and digest are right.
func decode(layout string, desc ocispec.Descriptor, into any) error {
	name, err := blobFile(layout, desc.Digest)
	if err != nil {
		return err
	}

	data, err := readDocument(name)
	if err != nil {
		return err
	}

	if int64(len(data)) != desc.Size || digest.FromBytes(data) != desc.Digest {
		return fmt.Errorf("%w: %s doesn't match its digest or size", errRefused, desc.Digest)
	}

	err = json.Unmarshal(data, into)
	if err != nil {
		return fmt.Errorf("%w: %s: %w", errRefused, desc.Digest, err)
	}

	return nil
}

func readDocument(name string) ([]byte, error) {
	file, err := os.Open(name) //nolint:gosec // The caller's layout.
	if err != nil {
		return nil, errors.Join(err)
	}

	data, err := io.ReadAll(io.LimitReader(file, maxDocument+1))
	if len(data) > maxDocument {
		err = fmt.Errorf("%w: %s is larger than %d bytes", errRefused, name, maxDocument)
	}

	return data, errors.Join(err, file.Close())
}
