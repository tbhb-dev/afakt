// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package vmimagetest is a registry inside a test.
package vmimagetest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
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

const schema = 2

// Registry serves what a test puts in it, over TLS.
type Registry struct {
	server *httptest.Server

	mu        sync.Mutex
	intercept func(http.ResponseWriter, *http.Request, []byte) bool
	content   map[string][]byte               // By digest.
	types     map[string]string               // By digest.
	tags      map[string]string               // Repository and tag to digest.
	refer     map[string][]ocispec.Descriptor // By the digest that they refer to.
	requests  []string
}

// New starts a registry that lives as long as the test.
func New(tb testing.TB) *Registry {
	tb.Helper()

	var reg Registry

	reg.content, reg.types, reg.tags = map[string][]byte{}, map[string]string{}, map[string]string{}
	reg.refer = map[string][]ocispec.Descriptor{}
	reg.server = httptest.NewUnstartedServer(&reg)
	reg.server.Config.ConnContext = smallBuffer
	reg.server.StartTLS()
	tb.Cleanup(reg.server.Close)

	return &reg
}

// smallBuffer keeps a large file from taking megabytes of the system's network
// buffers. A Mac in CI ran out of them, and refused a write on another connection:
// "no buffer space available".
func smallBuffer(ctx context.Context, conn net.Conn) context.Context {
	const size = 64 << 10

	if secure, ok := conn.(*tls.Conn); ok {
		if plain, ok := secure.NetConn().(*net.TCPConn); ok {
			_ = plain.SetWriteBuffer(size)
		}
	}

	return ctx
}

// Host is the registry part of a reference.
func (r *Registry) Host() string { return strings.TrimPrefix(r.server.URL, "https://") }

// Transport trusts the registry's certificate.
func (r *Registry) Transport() http.RoundTripper { return r.server.Client().Transport }

// Close stops the registry, so that no one can reach it.
func (r *Registry) Close() { r.server.Close() }

// SetIntercept sets a callback that returns true when it answers a request.
// A nil callback restores the usual response. In-flight requests may still use
// the previous callback.
func (r *Registry) SetIntercept(intercept func(http.ResponseWriter, *http.Request, []byte) bool) {
	r.mu.Lock()
	r.intercept = intercept
	r.mu.Unlock()
}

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
	intercept := r.intercept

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

	if intercept != nil && intercept(writer, req, content) {
		return
	}

	// ServeContent answers range requests.
	http.ServeContent(writer, req, "", time.Time{}, bytes.NewReader(content))
}

// referrers answers one page of the referrers of subject. Without any, it answers
// as GitHub's registry always does, which doesn't know the request.
func (r *Registry) referrers(writer http.ResponseWriter, req *http.Request, subject string) {
	const pageSize = 10

	r.mu.Lock()
	left := r.refer[subject]
	r.mu.Unlock()

	start, _ := strconv.Atoi(req.URL.Query().Get("start"))
	left = left[min(start, len(left)):]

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

// Storage is the host that a Private registry redirects the download of a blob to.
const Storage = "storage.example"

// Private is a registry that wants a sign-in, as GitHub's does. Used as a
// transport, it stands for every host, so nothing leaves the test.
type Private struct {
	Registry *Registry
	Host     string                  // Its public name.
	SignIn   string                  // The one user and password that it takes, with a colon between.
	Realm    string                  // Where it sends a client for the sign-in.
	Fail     func(*http.Request) int // The status to answer with instead, or 0. It can be nil.

	mu    sync.Mutex
	asked map[string]bool
}

// Asked returns the hosts that got a request, and whether one had credentials.
func (p *Private) Asked() map[string]bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	return maps.Clone(p.asked)
}

// RoundTrip answers for the registry, its storage, and any other host.
func (p *Private) RoundTrip(req *http.Request) (*http.Response, error) {
	err := req.Context().Err()
	if err != nil {
		return nil, errors.Join(err)
	}

	credentials := req.Header.Get("Authorization")

	p.mu.Lock()
	if p.asked == nil {
		p.asked = map[string]bool{}
	}

	p.asked[req.URL.Host] = p.asked[req.URL.Host] || credentials != ""
	p.mu.Unlock()

	answer := httptest.NewRecorder()

	status := 0
	if p.Fail != nil {
		status = p.Fail(req)
	}

	switch {
	case status != 0:
		answer.Code = status
		// As careless as a registry can be.
		fmt.Fprintf(answer.Body, `{"errors":[{"code":"DENIED","message":%q}]}`,
			credentials+" at "+req.URL.String())
	case strings.TrimSuffix(req.URL.Host, ":443") == p.Host:
		p.home(answer, req, credentials)
	default:
		p.Registry.ServeHTTP(answer, req)
	}

	result := answer.Result()
	result.Request = req

	return result, nil
}

// home answers at the registry's own address.
func (p *Private) home(answer *httptest.ResponseRecorder, req *http.Request, credentials string) {
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte(p.SignIn))

	switch {
	case req.URL.Path == "/token" && credentials == basic:
		_, _ = answer.WriteString(`{"token":"session"}`)
	case credentials != "Bearer session":
		answer.Header().Set("WWW-Authenticate", `Bearer realm="`+p.Realm+`",service="registry"`)
		answer.WriteHeader(http.StatusUnauthorized)
	case strings.Contains(req.URL.Path, "/blobs/"):
		answer.Header().Set("Location", "https://"+Storage+req.URL.Path+"?signature=hunter2")
		answer.WriteHeader(http.StatusTemporaryRedirect)
	default:
		p.Registry.ServeHTTP(answer, req)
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
