// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/opencontainers/go-digest"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
)

type (
	layout   string
	config   = ocispec.Image
	manifest = ocispec.Manifest
)

// put stores a blob, or with a name a file of the layout, and describes it.
func (l layout) put(t *testing.T, mediaType string, value any, name ...string) ocispec.Descriptor {
	t.Helper()

	data, err := json.Marshal(value)
	if raw, ok := value.([]byte); ok {
		data = raw
	}

	var desc ocispec.Descriptor

	desc.MediaType, desc.Digest, desc.Size = mediaType, digest.FromBytes(data), int64(len(data))
	file := filepath.Join(append([]string{string(l)}, name...)...)

	if len(name) == 0 {
		file = filepath.Join(string(l), "blobs", "sha256", desc.Digest.Encoded())
	}

	//nolint:gosec // A test folder.
	err = errors.Join(err, os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, data, 0o600))
	if err != nil {
		t.Fatal(err)
	}

	return desc
}

// image stores an image of one layer per name, after change has had its say.
func (l layout) image(
	t *testing.T, arch string, change func(*config, *manifest), names ...string,
) ocispec.Descriptor {
	t.Helper()

	var (
		cfg config
		man manifest
	)

	cfg.OS, cfg.Architecture = "linux", arch
	cfg.Config.Entrypoint, cfg.Config.Cmd = []string{"/bin/" + arch}, []string{"-v"}
	cfg.Config.Env = []string{"PATH=/bin"}
	cfg.Config.User, cfg.Config.WorkingDir = "1000:1000", "/workspace"

	for _, name := range names {
		path, desc, diffID := blob(t, gzipped, []entry{file(name, arch)})

		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			t.Fatal(err)
		}

		man.Layers = append(man.Layers, l.put(t, desc.MediaType, data))
		cfg.RootFS.DiffIDs = append(cfg.RootFS.DiffIDs, digest.Digest(diffID))
	}

	change(&cfg, &man)
	man.Config = l.put(t, ocispec.MediaTypeImageConfig, cfg)
	desc := l.put(t, ocispec.MediaTypeImageManifest, man)
	desc.Platform = new(ocispec.Platform)
	desc.Platform.OS, desc.Platform.Architecture = "linux", arch

	return desc
}

func (l layout) index(t *testing.T, manifests ...ocispec.Descriptor) {
	t.Helper()

	var index ocispec.Index

	index.Manifests = manifests
	l.put(t, ocispec.MediaTypeImageIndex, index, "index.json")
}

func asIs(*config, *manifest) {}

func open(t *testing.T, dir string) imagedisk.Cache {
	t.Helper()

	cache, err := imagedisk.Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	return cache
}

//nolint:cyclop // One story: choose, then reuse.
func TestImageChoosesAndReusesADisk(t *testing.T) {
	t.Parallel()

	source, dir := layout(t.TempDir()), t.TempDir()
	amd := source.image(t, "amd64", asIs, "a", "b")
	arm := source.image(t, "arm64", asIs, "a")
	arm.Platform = nil // Then the configuration says what the image is for.

	// One image in the top index, and one in an index inside it.
	var inner ocispec.Index

	inner.Manifests = []ocispec.Descriptor{amd}
	source.index(t, source.put(t, ocispec.MediaTypeImageIndex, inner), arm)

	cache := open(t, dir)

	var (
		runs   sync.WaitGroup
		images [2]imagedisk.Image
		errs   [2]error
	)

	for i := range images {
		runs.Go(func() {
			images[i], errs[i] = cache.Image(t.Context(), string(source), "amd64", "")
		})
	}

	runs.Wait()

	other, err := cache.Image(t.Context(), string(source), "arm64", "")
	if errors.Join(err, errs[0], errs[1]) != nil {
		t.Fatal(err, errs)
	}

	got := images[0]
	if got.Disk != images[1].Disk || got.Disk == other.Disk ||
		!strings.HasSuffix(got.Disk, "-amd64.erofs") ||
		!slices.Equal(got.Entrypoint, []string{"/bin/amd64"}) ||
		!slices.Equal(got.Cmd, []string{"-v"}) ||
		!slices.Equal(got.Env, []string{"PATH=/bin"}) ||
		got.User != "1000:1000" || got.WorkingDir != "/workspace" {
		t.Errorf("%+v %+v %+v", got, images[1], other)
	}

	// Without the layers, only a disk that's there can answer.
	source.index(t, source.image(t, "amd64", func(_ *config, _ *manifest) {
		err = os.RemoveAll(filepath.Join(string(source), "blobs"))
	}, "a", "b"))

	// A digest that the index doesn't list takes no other entry instead.
	_, unlisted := cache.Image(t.Context(), string(source), "amd64", digest.FromString("x"))
	if unlisted == nil || !strings.Contains(unlisted.Error(), "doesn't list") {
		t.Error(unlisted)
	}

	again, againErr := cache.Image(t.Context(), string(source), "amd64", "")
	_, missing := cache.Image(t.Context(), string(source), "riscv64", "")

	if errors.Join(err, againErr) != nil || again.Disk != got.Disk || missing == nil ||
		!strings.Contains(missing.Error(), "no image for linux/riscv64") {
		t.Error(err, againErr, again.Disk, missing)
	}
}

func TestImageRefusesALyingLayout(t *testing.T) {
	t.Parallel()

	for name, lie := range map[string]func(*config, *manifest){
		"manifest size": asIs,
		"architecture":  func(c *config, _ *manifest) { c.Architecture = "arm64" },
		"a missing ID":  func(c *config, _ *manifest) { c.RootFS.DiffIDs = nil },
		"another ID":    func(c *config, _ *manifest) { c.RootFS.DiffIDs[0] = digest.FromString("x") },
		"a path as ID":  func(c *config, _ *manifest) { c.RootFS.DiffIDs[0] = "sha256:../../x" },
		"a path":        func(_ *config, m *manifest) { m.Layers[0].Digest = "sha256:../../x" },
		"zero byte":     func(c *config, _ *manifest) { c.Config.User = "a\x00" },
		"variable":      func(c *config, _ *manifest) { c.Config.Env = []string{"=x"} },
		"many words":    func(c *config, _ *manifest) { c.Config.Cmd = make([]string, 200) },
		"folder":        func(c *config, _ *manifest) { c.Config.WorkingDir = "here" },
	} {
		source, dir := layout(t.TempDir()), t.TempDir()
		desc := source.image(t, "amd64", lie, "a")

		if name == "manifest size" {
			desc.Size++
		}

		source.index(t, desc)

		_, err := open(t, dir).Image(t.Context(), string(source), "amd64", "")

		left, readErr := os.ReadDir(dir)
		if err == nil || !strings.Contains(err.Error(), "can't be applied") ||
			readErr != nil || len(left) != 0 {
			t.Errorf("%s: %v, %d files, %v", name, err, len(left), readErr)
		}
	}
}

func TestOpenRemovesOnlyStalePartialFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	stale := filepath.Join(dir, "1.partial")

	var kept error

	open(t, dir)

	// Another run opens the cache while this one writes a disk.
	err := imagedisk.Publish(filepath.Join(dir, "disk"), func() (io.ReadCloser, error) {
		err := os.WriteFile(stale, nil, 0o600)

		open(t, dir)

		_, kept = os.Stat(stale)

		return io.NopCloser(bytes.NewReader(pack(t, nil))), err
	})

	open(t, dir)

	_, gone := os.Stat(stale)
	if errors.Join(err, kept) != nil || !os.IsNotExist(gone) {
		t.Error("kept while written, then removed:", err, kept, gone)
	}
}
