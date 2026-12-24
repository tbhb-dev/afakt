// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package vmimagetest is a registry inside a test.
package vmimagetest

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/opencontainers/go-digest"

	specs "github.com/opencontainers/image-spec/specs-go"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

const (
	schema   = 2
	pageSize = 10 // Referrers in one answer.
)

// Registry serves what a test puts in it, over TLS.
type Registry struct {
	// Intercept answers a request in place of the registry and returns true.
	Intercept func(w http.ResponseWriter, r *http.Request, content []byte) bool

	server *httptest.Server

	mu       sync.Mutex
	content  map[string][]byte               // By digest.
	types    map[string]string               // By digest.
	tags     map[string]string               // Repository and tag to digest.
	refer    map[string][]ocispec.Descriptor // By the digest that they refer to.
	requests []string
}

// New starts a registry that lives as long as the test.
func New(tb testing.TB) *Registry {
	tb.Helper()

	var reg Registry

	reg.content, reg.types, reg.tags = map[string][]byte{}, map[string]string{}, map[string]string{}
	reg.refer = map[string][]ocispec.Descriptor{}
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

// Tagged describes the manifest that a tag names.
func (r *Registry) Tagged(repository, tag string) ocispec.Descriptor {
	r.mu.Lock()
	id := r.tags[repository+":"+tag]
	mediaType, content := r.types[id], r.content[id]
	r.mu.Unlock()

	return r.Put(mediaType, content)
}

// Refer lists desc as a referrer of the content with the digest subject.
func (r *Registry) Refer(subject digest.Digest, desc ocispec.Descriptor) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.refer[subject.String()] = append(r.refer[subject.String()], desc)
}

// ServeHTTP answers the read half of the registry protocol.
func (r *Registry) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	repository, reference := path.Split(req.URL.Path)
	repository = strings.TrimPrefix(repository, "/v2/")

	if strings.HasSuffix(repository, "/referrers/") {
		r.referrers(writer, req, reference)

		return
	}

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

	if r.Intercept != nil && r.Intercept(writer, req, content) {
		return
	}

	// ServeContent answers range requests.
	http.ServeContent(writer, req, "", time.Time{}, bytes.NewReader(content))
}

// referrers answers one page of the referrers of subject. Without any, it answers
// as GitHub's registry always does, which doesn't know the request.
func (r *Registry) referrers(writer http.ResponseWriter, req *http.Request, subject string) {
	r.mu.Lock()
	left := r.refer[subject]
	r.mu.Unlock()

	start, _ := strconv.Atoi(req.URL.Query().Get("start"))
	left = left[min(start, len(left)):]

	if r.Intercept != nil && r.Intercept(writer, req, nil) {
		return
	}

	if len(left) == 0 {
		http.NotFound(writer, req)

		return
	}

	if len(left) > pageSize {
		left = left[:pageSize]
		next := fmt.Sprintf("<%s?start=%d>; rel=\"next\"", req.URL.Path, start+pageSize)
		writer.Header().Set("Link", next)
	}

	var index ocispec.Index

	index.SchemaVersion, index.MediaType, index.Manifests = schema, ocispec.MediaTypeImageIndex, left

	writer.Header().Set("Content-Type", ocispec.MediaTypeImageIndex)

	data, err := json.Marshal(index)
	if err == nil {
		_, _ = writer.Write(data)
	}
}

func encode(tb testing.TB, value any) []byte {
	tb.Helper()

	data, err := json.Marshal(value)
	if err != nil {
		tb.Fatal(err)
	}

	return data
}
