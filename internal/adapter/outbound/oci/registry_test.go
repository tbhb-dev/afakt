// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package oci_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/distribution/distribution/v3/configuration"
	"github.com/distribution/distribution/v3/registry/storage/driver/factory"
	"oras.land/oras-go/v2"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/content/memory"
	"oras.land/oras-go/v2/registry"
	"oras.land/oras-go/v2/registry/remote"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/oci"
)

const kind = "application/vnd.afakt.hello.v1"

func startRegistry(t *testing.T) *remote.Repository {
	t.Helper()
	ctx := t.Context()

	addr, stop, err := oci.Start(ctx, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		err := stop()
		if err != nil {
			t.Error(err)
		}
	})

	repo, err := remote.NewRepository(addr + "/hello")
	if err == nil && repo != nil {
		repo.PlainHTTP = true
	} else {
		t.Fatalf("create repository: %v", err)
	}

	return repo
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	repo := startRegistry(t)

	src := memory.New()

	layer, err := oras.PushBytes(ctx, src, "text/plain", []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}

	var opts oras.PackManifestOptions

	opts.Layers = []ocispec.Descriptor{layer}

	manifest, err := oras.PackManifest(ctx, src, oras.PackManifestVersion1_1, kind, opts)
	if err != nil {
		t.Fatal(err)
	}

	err = src.Tag(ctx, manifest, "latest")
	if err != nil {
		t.Fatal(err)
	}

	_, err = oras.Copy(ctx, src, "latest", repo, "latest", oras.DefaultCopyOptions)
	if err != nil {
		t.Fatal(err)
	}

	dst := memory.New()

	got, err := oras.Copy(ctx, repo, "latest", dst, "latest", oras.DefaultCopyOptions)
	if err != nil {
		t.Fatal(err)
	}

	data, err := content.FetchAll(ctx, dst, layer)
	if err != nil {
		t.Fatal(err)
	}

	if got.Digest != manifest.Digest || string(data) != "hello" {
		t.Fatalf("pulled %s with payload %q", got.Digest, data)
	}

	checkReferrers(t, repo, manifest, opts)
}

func checkReferrers(
	t *testing.T,
	repo *remote.Repository,
	manifest ocispec.Descriptor,
	opts oras.PackManifestOptions,
) {
	t.Helper()
	ctx := t.Context()
	opts.Subject = &manifest

	ref, err := oras.PackManifest(ctx, repo, oras.PackManifestVersion1_1, kind, opts)
	if err != nil {
		t.Fatal(err)
	}

	refs, err := registry.Referrers(ctx, repo, manifest, kind)
	if err != nil {
		t.Fatal(err)
	}

	if len(refs) != 1 || refs[0].Digest != ref.Digest {
		t.Fatalf("unexpected referrers %v", refs)
	}
}

func TestS3Storage(t *testing.T) {
	t.Parallel()

	cfg, err := configuration.Parse(strings.NewReader(`version: 0.1
storage:
  s3:
    bucket: artifacts
    region: us-east-1
    regionendpoint: http://127.0.0.1:9000
    forcepathstyle: true
`))
	if err != nil || cfg == nil {
		t.Errorf("parse S3 config: %v", err)

		return
	}

	if cfg.Storage.Type() != "s3" {
		t.Fatalf("unexpected storage %q", cfg.Storage.Type())
	}

	_, err = factory.Create(t.Context(), cfg.Storage.Type(), cfg.Storage.Parameters())
	if err != nil {
		t.Fatal(err)
	}
}
