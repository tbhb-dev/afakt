// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package vmimagetest is a registry inside a test.
package vmimagetest

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/opencontainers/go-digest"

	specs "github.com/opencontainers/image-spec/specs-go"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

// ArchiveType is the media type of a VM archive.
const ArchiveType = "application/vnd.afakt.vm.v1.tar"

const schema = 2

// Registry serves what a test puts in it, over TLS.
type Registry struct {
	// Intercept answers a request in place of the registry and returns true.
	Intercept func(w http.ResponseWriter, r *http.Request, content []byte) bool

	server *httptest.Server

	mu       sync.Mutex
	content  map[string][]byte // By digest.
	types    map[string]string // By digest.
	tags     map[string]string // Repository and tag to digest.
	requests []string
}

// New starts a registry that lives as long as the test.
func New(tb testing.TB) *Registry {
	tb.Helper()

	var reg Registry

	reg.content, reg.types, reg.tags = map[string][]byte{}, map[string]string{}, map[string]string{}
	reg.server = httptest.NewTLSServer(&reg)
	tb.Cleanup(reg.server.Close)

	return &reg
}

// Host is the registry part of a reference.
func (r *Registry) Host() string { return strings.TrimPrefix(r.server.URL, "https://") }

// Transport trusts the registry's certificate.
func (r *Registry) Transport() http.RoundTripper { return r.server.Client().Transport }

// Close stops the registry, so that no one can reach it.
func (r *Registry) Close() { r.server.Close() }

// Downloads lists the digests whose content was asked for.
func (r *Registry) Downloads() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.requests...)
}

// Put stores content and describes it.
func (r *Registry) Put(mediaType string, content []byte) ocispec.Descriptor {
	r.mu.Lock()
	defer r.mu.Unlock()

	id := digest.Digest(fmt.Sprintf("sha256:%x", sha256.Sum256(content)))
	r.content[id.String()], r.types[id.String()] = content, mediaType

	var desc ocispec.Descriptor

	desc.MediaType, desc.Digest, desc.Size = mediaType, id, int64(len(content))

	return desc
}

// Tag names a manifest in a repository.
func (r *Registry) Tag(repository, tag string, desc ocispec.Descriptor) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.tags[repository+":"+tag] = desc.Digest.String()
}

// Manifest stores a manifest with the given layers.
func (r *Registry) Manifest(
	tb testing.TB,
	config ocispec.Descriptor,
	layers ...ocispec.Descriptor,
) ocispec.Descriptor {
	tb.Helper()

	var manifest ocispec.Manifest

	manifest.Versioned = specs.Versioned{SchemaVersion: schema}
	manifest.MediaType, manifest.Config, manifest.Layers = ocispec.MediaTypeImageManifest, config, layers

	return r.Put(ocispec.MediaTypeImageManifest, encode(tb, manifest))
}

// Image publishes a small linux image for arch under an index, and returns the
// descriptors of its manifest and its layer.
func (r *Registry) Image(
	tb testing.TB,
	repository, arch string,
) (ocispec.Descriptor, ocispec.Descriptor) {
	tb.Helper()

	var built ocispec.Image

	built.OS, built.Architecture = "linux", arch

	config := r.Put(ocispec.MediaTypeImageConfig, encode(tb, built))
	layer := r.Put(ocispec.MediaTypeImageLayer, []byte("the layer of "+repository))
	manifest := r.Manifest(tb, config, layer)

	var platform ocispec.Platform

	platform.OS, platform.Architecture = "linux", arch

	entry := manifest
	entry.Platform = &platform

	var index ocispec.Index

	index.Versioned = specs.Versioned{SchemaVersion: schema}
	index.MediaType, index.Manifests = ocispec.MediaTypeImageIndex, []ocispec.Descriptor{entry}
	r.Tag(repository, "latest", r.Put(ocispec.MediaTypeImageIndex, encode(tb, index)))

	return manifest, layer
}

// Archive publishes a VM archive and returns the descriptors of its manifest
// and its layer.
func (r *Registry) Archive(
	tb testing.TB,
	repository string,
	archive []byte,
) (ocispec.Descriptor, ocispec.Descriptor) {
	tb.Helper()

	layer := r.Put(ArchiveType, archive)
	manifest := r.Manifest(tb, r.Put(ocispec.MediaTypeEmptyJSON, []byte("{}")), layer)
	r.Tag(repository, "latest", manifest)

	return manifest, layer
}

// File is one entry of an archive.
type File struct{ Name, Data string }

// VMFiles are the files of a good VM archive for arch.
func VMFiles(arch string) []File {
	files := []File{
		{"architecture", arch + "\n"},
		{"base", "base image"},
		{"kernel", "kernel image"},
		{"initrd", "initial RAM disk"},
		{"SHA256SUMS", ""},
	}
	files[len(files)-1].Data = Sums(files[:len(files)-1])

	return files
}

// Sums is the checksum list of files.
func Sums(files []File) string {
	var sums strings.Builder

	for _, file := range files {
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256([]byte(file.Data)), file.Name)
	}

	return sums.String()
}

// Tar packs files.
func Tar(tb testing.TB, files []File) []byte {
	tb.Helper()

	var buf bytes.Buffer

	writer := tar.NewWriter(&buf)

	for _, file := range files {
		var header tar.Header

		header.Name, header.Size, header.Mode, header.Typeflag = file.Name, int64(
			len(file.Data),
		), 0o600, tar.TypeReg

		err := writer.WriteHeader(&header)
		if err == nil {
			_, err = io.WriteString(writer, file.Data)
		}

		if err != nil {
			tb.Fatal(err)
		}
	}

	err := writer.Close()
	if err != nil {
		tb.Fatal(err)
	}

	return buf.Bytes()
}

// ServeHTTP answers the read half of the registry protocol.
func (r *Registry) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	repository, reference := path.Split(req.URL.Path)
	repository = strings.TrimPrefix(repository, "/v2/")
	repository, manifests := strings.CutSuffix(repository, "/manifests/")
	repository = strings.TrimSuffix(repository, "/blobs/")

	r.mu.Lock()
	if id, tagged := r.tags[repository+":"+reference]; manifests && tagged {
		reference = id
	}

	content, found := r.content[reference]
	mediaType := r.types[reference]

	if found && req.Method == http.MethodGet {
		r.requests = append(r.requests, reference)
	}

	r.mu.Unlock()

	if !found {
		http.NotFound(writer, req)

		return
	}

	if !manifests {
		mediaType = "application/octet-stream"
	}

	writer.Header().Set("Content-Type", mediaType)
	writer.Header().Set("Docker-Content-Digest", reference)

	if req.Method == http.MethodGet && r.Intercept != nil && r.Intercept(writer, req, content) {
		return
	}

	// ServeContent answers range requests.
	http.ServeContent(writer, req, "", time.Time{}, bytes.NewReader(content))
}

func encode(tb testing.TB, value any) []byte {
	tb.Helper()

	data, err := json.Marshal(value)
	if err != nil {
		tb.Fatal(err)
	}

	return data
}
