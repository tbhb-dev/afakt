// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote/auth"
	"pgregory.net/rapid"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
)

const (
	imageArch = "arm64"
	imageRepo = "test/alpine"
	imageWait = time.Second
)

var errRefused = errors.New("nobody signed it")

type intercept = func(http.ResponseWriter, *http.Request, []byte) bool

type imageFixture struct {
	registry        *vmimagetest.Registry
	fetcher         vmimage.Fetcher
	reference       string
	manifest, layer ocispec.Descriptor
}

func newImageFixture(t *testing.T) *imageFixture {
	t.Helper()

	var fix imageFixture

	fix.registry = vmimagetest.New(t)
	fix.manifest, fix.layer = fix.registry.Image(t, imageRepo, imageArch)
	fix.reference = fix.registry.Host() + "/" + imageRepo + ":latest"
	fix.fetcher.Cache, fix.fetcher.Transport = t.TempDir(), fix.registry.Transport()

	return &fix
}

// image fetches into a new layout, and checks what a success puts there.
func (fix *imageFixture) image(ctx context.Context, t *testing.T) error {
	t.Helper()

	layout := t.TempDir()

	digest, err := fix.fetcher.Image(ctx, fix.reference, imageArch, layout)
	if err != nil {
		return errors.Join(err)
	}

	data, err := os.ReadFile( //nolint:gosec // Inside the test directory.
		filepath.Join(layout, "blobs/sha256", fix.layer.Digest.Encoded()),
	)
	if digest != fix.manifest.Digest.String() || string(data) != "the layer of "+imageRepo {
		t.Errorf("image %s, layer %q, %v", digest, data, err)
	}

	return nil
}

func (fix *imageFixture) downloads(desc ocispec.Descriptor) int {
	ids := fix.registry.Downloads()

	return len(slices.DeleteFunc(ids, func(id string) bool { return id != desc.Digest.String() }))
}

// slowly sends the layer in parts with a pause before each.
func slowly(layer ocispec.Descriptor, parts int, pause time.Duration) intercept {
	return func(writer http.ResponseWriter, req *http.Request, content []byte) bool {
		if !strings.HasSuffix(req.URL.Path, layer.Digest.String()) {
			return false
		}

		writer.Header().Set("Content-Length", strconv.Itoa(len(content)))

		for part := range slices.Chunk(content, len(content)/parts+1) {
			time.Sleep(pause)

			_, _ = writer.Write(part)
			_ = http.NewResponseController(writer).Flush()
		}

		return true
	}
}

// halfway sends half of the layer and then nothing.
func halfway(layer ocispec.Descriptor) intercept {
	return func(writer http.ResponseWriter, req *http.Request, content []byte) bool {
		if !strings.HasSuffix(req.URL.Path, layer.Digest.String()) {
			return false
		}

		writer.Header().Set("Content-Length", strconv.Itoa(len(content)))
		writer.Header().Set("Accept-Ranges", "bytes")

		_, _ = writer.Write(content[:len(content)/2])
		_ = http.NewResponseController(writer).Flush()

		<-req.Context().Done()

		return true
	}
}

func TestImageSecondFetchDownloadsNothing(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)

	var progress bytes.Buffer

	for attempt := range 2 {
		progress.Reset()

		fix.fetcher.Progress = new(vmimage.Progress)
		fix.fetcher.Progress.Out = &progress

		err := fix.image(t.Context(), t)
		drawn := strings.Contains(progress.String(), "Fetching images")

		if err != nil || drawn != (attempt == 0) {
			t.Fatalf("attempt %d: %q, %v", attempt, progress.String(), err)
		}
	}

	if fix.downloads(fix.manifest) != 1 || fix.downloads(fix.layer) != 1 {
		t.Fatalf("downloads: %v", fix.registry.Downloads())
	}
}

func TestImageDigestCachedOffline(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	fix.reference = fix.registry.Host() + "/" + imageRepo + "@" + fix.manifest.Digest.String()

	err := fix.image(t.Context(), t)
	if err != nil {
		t.Fatal(err)
	}

	// Shut down the registry: a cached digest image must need no network at all.
	fix.registry.Close()

	err = fix.image(t.Context(), t)
	if err != nil {
		t.Fatalf("cached digest fetch hit the network: %v", err)
	}
}

func TestImageSlowRegistry(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	// The whole takes several silence limits, and each pause is well under one.
	fix.fetcher.Silence = imageWait
	fix.registry.Intercept = slowly(fix.layer, 8, imageWait/5)

	err := fix.image(t.Context(), t)
	if err != nil {
		t.Fatal(err)
	}
}

func TestImageStoppedRegistry(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	fix.fetcher.Silence = imageWait
	fix.registry.Intercept = halfway(fix.layer)

	start := time.Now()

	err := fix.image(t.Context(), t)
	if err == nil || !strings.Contains(err.Error(), "no data arrived") ||
		!strings.Contains(err.Error(), fix.reference) || time.Since(start) > 10*time.Second {
		t.Fatalf("stalled fetch: %v", err)
	}

	_, err = os.Stat(filepath.Join(fix.fetcher.Cache, "blobs", fix.layer.Digest.Encoded()))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial entry is visible: %v", err)
	}

	// The next fetch resumes where this one stopped.
	var asked string

	fix.registry.Intercept = func(_ http.ResponseWriter, req *http.Request, _ []byte) bool {
		asked += req.Header.Get("Range")

		return false
	}

	err = fix.image(t.Context(), t)
	want := "bytes=" + strconv.FormatInt(fix.layer.Size/2, 10) + "-"

	if err != nil || !strings.HasPrefix(asked, want) {
		t.Fatalf("range %q, want %q: %v", asked, want, err)
	}
}

// A damaged partial file doesn't block later fetches.
func TestImageDamagedPartialFile(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	partial := filepath.Join(fix.fetcher.Cache, "partial", fix.layer.Digest.Encoded())

	err := errors.Join(os.MkdirAll(filepath.Dir(partial), 0o700),
		os.WriteFile(partial, []byte("damaged"), 0o600),
		fix.image(t.Context(), t))
	if err != nil {
		t.Fatal(err)
	}
}

func TestImageCallerContextEndsFetch(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	fix.registry.Intercept = halfway(fix.layer)

	ctx, cancel := context.WithTimeout(t.Context(), imageWait)
	defer cancel()

	err := fix.image(ctx, t)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancelled fetch: %v", err)
	}
}

func TestImageConcurrentFetches(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	fix.registry.Intercept = slowly(fix.layer, 4, 50*time.Millisecond)

	results := make(chan error)

	for range 2 {
		layout := t.TempDir()

		go func() {
			_, err := fix.fetcher.Image(t.Context(), fix.reference, imageArch, layout)
			results <- err
		}()
	}

	err := errors.Join(<-results, <-results)
	if err != nil || fix.downloads(fix.layer) != 1 {
		t.Fatalf("layer downloaded %d times: %v", fix.downloads(fix.layer), err)
	}
}

func TestImageWrongDigest(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)

	// The manifest comes first: once it's cached, it isn't asked for again.
	for _, wrong := range []ocispec.Descriptor{fix.manifest, fix.layer} {
		fix.registry.Intercept = func(writer http.ResponseWriter, req *http.Request, content []byte) bool {
			if !strings.HasSuffix(req.URL.Path, wrong.Digest.String()) {
				return false
			}

			_, _ = writer.Write(bytes.Repeat([]byte("x"), len(content)))

			return true
		}

		err := fix.image(t.Context(), t)
		if err == nil || !strings.Contains(err.Error(), wrong.Digest.String()) ||
			!strings.Contains(err.Error(), "doesn't match its digest") {
			t.Fatalf("wrong content: %v", err)
		}

		entries, err := filepath.Glob(filepath.Join(fix.fetcher.Cache, "*", wrong.Digest.Encoded()))
		if err != nil || len(entries) != 0 {
			t.Fatalf("kept wrong content: %v, %v", entries, err)
		}
	}
}

// Each bad image is refused, and so is a length that the registry overstates.
func TestImageRefused(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	other := fix.registry.Put(ocispec.MediaTypeImageConfig,
		[]byte(`{"os":"linux","architecture":"amd64"}`))
	huge, large, config := fix.layer, fix.layer, other
	huge.Size, large.Size, config.Size = 1<<40, 2<<30, 4<<20+1

	for want, manifest := range map[string]ocispec.Descriptor{
		"isn't built for linux/arm64": fix.registry.Manifest(t, other, fix.layer),
		"and the limit is":            fix.registry.Manifest(t, other, huge),
		"more than 128 layers": fix.registry.Manifest(t, other,
			slices.Repeat([]ocispec.Descriptor{fix.layer}, 129)...),
		"more than 4294967296 bytes": fix.registry.Manifest(t, other, large, large),
		"is no image manifest":       other,
		"has 4194305 bytes":          fix.registry.Manifest(t, config, fix.layer),
		"has 4194306 bytes": fix.registry.Put(ocispec.MediaTypeImageIndex, []byte(`{"manifests":[{"size":4194306,`+
			`"platform":{"os":"linux","architecture":"arm64"},"digest":"`+fix.layer.Digest.String()+`"}]}`)),
	} {
		fix.registry.Tag(imageRepo, "latest", manifest)

		err := fix.image(t.Context(), t)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}

	fix.registry.Image(t, imageRepo, "amd64")

	err := fix.image(t.Context(), t)
	if err == nil || !strings.Contains(err.Error(), "no image for linux/arm64") {
		t.Errorf("other architecture: %v", err)
	}

	fix.registry.Intercept = func(writer http.ResponseWriter, _ *http.Request, _ []byte) bool {
		writer.Header().Set("Content-Length", strconv.Itoa(1<<30))

		return true
	}

	err = fix.image(t.Context(), t)
	if err == nil || !strings.Contains(err.Error(), "and the limit is") {
		t.Errorf("overstated length: %v", err)
	}

	fix.reference = "user:hunter2@example.invalid/x:latest"

	err = fix.image(t.Context(), t)
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("bad reference: %v", err)
	}
}

// checked sets a check of signatures that returns result, and returns what it got:
// the digest, and then each bundle.
func (fix *imageFixture) checked(result error) *[]string {
	got := new([]string)

	fix.fetcher.Verify = func(_ context.Context, digest string, bundles [][]byte) error {
		*got = append(*got, digest)
		for _, bundle := range bundles {
			*got = append(*got, string(bundle))
		}

		return result
	}

	return got
}

// parts lists what the cache has of any image, finished or not.
func (fix *imageFixture) parts(t *testing.T) []string {
	t.Helper()

	paths, err := filepath.Glob(filepath.Join(fix.fetcher.Cache, "[bp]*", "*")) // blobs, partial
	if err != nil {
		t.Fatal(err)
	}

	return paths
}

func TestImageSignatureOfCachedDigest(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)

	for _, desc := range []ocispec.Descriptor{
		fix.registry.Tagged(imageRepo, "latest"), fix.manifest,
	} {
		fix.reference = fix.registry.Host() + "/" + imageRepo + "@" + desc.Digest.String()
		fix.fetcher.Verify = nil

		err := fix.image(t.Context(), t)
		if err != nil {
			t.Fatal(err)
		}

		got := fix.checked(errRefused)

		err = fix.image(t.Context(), t)
		if !errors.Is(err, errRefused) || !slices.Equal(*got, []string{desc.Digest.String()}) {
			t.Errorf("cached %s: %v, checked %q", desc.MediaType, err, *got)
		}
	}
}

// Nothing of an image arrives unless Verify got each of its signatures and agreed.
// The registry lists ten at a time. What's malformed or too large still counts, and
// another type of referrer doesn't.
func TestImageSignatures(t *testing.T) {
	t.Parallel()

	large := map[string]string{"x": strings.Repeat("x", 4<<20)}
	kinds := map[string]func(*ocispec.Manifest){
		"signed":         func(*ocispec.Manifest) {},
		"other type":     func(m *ocispec.Manifest) { m.ArtifactType = "application/spdx+json" },
		"other subject":  func(m *ocispec.Manifest) { m.Subject = &m.Config },
		"no subject":     func(m *ocispec.Manifest) { m.Subject = nil },
		"two layers":     func(m *ocispec.Manifest) { m.Layers = append(m.Layers, m.Config) },
		"other layer":    func(m *ocispec.Manifest) { m.Layers[0].MediaType = "text/plain" },
		"large bundle":   func(m *ocispec.Manifest) { m.Layers[0].Size = 1<<20 + 1 },
		"large manifest": func(m *ocispec.Manifest) { m.Annotations = large },
	}

	rapid.Check(t, func(draw *rapid.T) {
		fix := newImageFixture(t)
		index := fix.registry.Tagged(imageRepo, "latest")
		want := []string{index.Digest.String()}
		count := rapid.SampledFrom([]int{0, 1, 10, 16, 17, 30}).Draw(draw, "count")

		for counted := 0; counted < count; {
			kind := rapid.SampledFrom(slices.Sorted(maps.Keys(kinds))).Draw(draw, "kind")
			bundle := strconv.Itoa(counted)

			fix.registry.Sign(t, index, []byte(bundle), kinds[kind])

			if kind == "signed" {
				want = append(want, bundle)
			}

			if kind != "other type" {
				counted++
			}
		}

		wantErr := rapid.SampledFrom([]error{nil, errRefused}).Draw(draw, "answer")
		got := fix.checked(wantErr)

		if count > 16 {
			want, wantErr = nil, vmimage.ErrTooManySignatures
		}

		err := fix.image(t.Context(), t)
		if !errors.Is(err, wantErr) || !slices.Equal(*got, want) ||
			(len(fix.parts(t)) == 0) != (wantErr != nil) {
			draw.Fatalf("%v, want %v, checked %q, want %q", err, wantErr, *got, want)
		}
	})
}

type direct func(*http.Request) *http.Response

func (d direct) RoundTrip(req *http.Request) (*http.Response, error) { return d(req), nil }

const publicHost = "ghcr.io"

// Credentials go to the registry's own address, and requests without them anywhere.
func TestSignInStaysHome(t *testing.T) {
	t.Parallel()

	own := []string{publicHost, "GHCR.io:443"}
	hosts := append([]string{
		"ghcr.io:8443", "ghcr.io:80", "ghcr.io.example", "example.com", "",
	}, own...)

	rapid.Check(t, func(draw *rapid.T) {
		target := new(url.URL)
		target.Scheme = rapid.SampledFrom([]string{"https", "http"}).Draw(draw, "scheme")
		target.Host = rapid.SampledFrom(hosts).Draw(draw, "host")
		signed := rapid.Bool().Draw(draw, "signed")
		sent := false

		req := new(http.Request)
		req.URL, req.Header = target, http.Header{}

		if signed {
			req.Header.Set("Authorization", "Basic hunter2")
		}

		base := direct(func(*http.Request) *http.Response {
			sent = true

			return new(http.Response)
		})

		//nolint:bodyclose // It has no body.
		_, err := (&registryhttp.SignIn{Base: base, Host: publicHost}).RoundTrip(req)

		want := !signed || target.Scheme == "https" && slices.Contains(own, target.Host)
		if sent != want || errors.Is(err, registryhttp.ErrOrigin) == want {
			draw.Fatalf("sent %t, %v", sent, err)
		}
	})
}

// A registry that fails says nothing about who signed an image.
func TestImageSignatureUnavailable(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	index := fix.registry.Tagged(imageRepo, "latest")
	signature := fix.registry.Sign(t, index, []byte("bundle"))

	bundle := fix.registry.Put("", []byte("bundle"))
	got := fix.checked(nil)

	for _, test := range []struct {
		failing string
		status  int
		want    string
	}{
		{"/referrers/", http.StatusInternalServerError, "the registry answered 500"},
		{signature.Digest.String(), http.StatusInternalServerError, "the registry answered 500"},
		// The image is there, so this isn't "not found".
		{signature.Digest.String(), http.StatusNotFound, vmimage.ErrSignatureGone.Error()},
		{bundle.Digest.String(), http.StatusNotFound, vmimage.ErrSignatureGone.Error()},
	} {
		// The client's pauses between its attempts take no time in the bubble, and
		// a connection would stop its clock.
		synctest.Test(t, func(t *testing.T) {
			fix.fetcher.Transport = direct(func(req *http.Request) *http.Response {
				answer := httptest.NewRecorder()
				fix.registry.ServeHTTP(answer, req)

				result := answer.Result()
				result.Request = req

				if strings.Contains(req.URL.Path, test.failing) {
					result.StatusCode = test.status
				}

				return result
			})

			err := fix.image(t.Context(), t)
			if err == nil || !strings.Contains(err.Error(), test.want) ||
				errors.Is(err, errdef.ErrNotFound) || len(*got) != 0 || len(fix.parts(t)) != 0 {
				t.Errorf("%s: %v, checked %q", test.failing, err, *got)
			}
		})
	}
}

// The token goes to the registry and nowhere else, and into no error.
func TestImageSignIn(t *testing.T) {
	t.Parallel()

	const (
		user, password = "someone", "hunter2"
		realm          = "https://ghcr.io/token"
		nothing        = "nothing"
	)

	encoded := base64.StdEncoding.EncodeToString([]byte(user + ":" + password))

	for _, test := range []struct {
		realm, password string
		refuses         string // The part of an address that gets a 403.
		want            error
		asked           map[string]bool // The hosts, and whether they got credentials.
	}{
		{
			"https://ghcr.io:443/token", password, nothing, nil,
			map[string]bool{publicHost: true, "ghcr.io:443": true, vmimagetest.Storage: false},
		},
		{
			"https://ghcr.io:8443/token", password, nothing, registryhttp.ErrOrigin,
			map[string]bool{publicHost: false},
		},
		{realm, "else", nothing, registryhttp.ErrRefused, map[string]bool{publicHost: true}},
		{realm, password, "/token", registryhttp.ErrRefused, map[string]bool{publicHost: true}},
		{
			realm, password, vmimagetest.Storage, registryhttp.ErrRefused,
			map[string]bool{publicHost: true, vmimagetest.Storage: false},
		},
	} {
		fix := newImageFixture(t)
		site := &vmimagetest.Private{
			Registry: fix.registry, Host: publicHost, SignIn: user + ":" + test.password,
			Realm: test.realm, Fail: func(req *http.Request) int {
				if strings.Contains(req.URL.String(), test.refuses) {
					return http.StatusForbidden
				}

				return 0
			},
		}

		var credential auth.Credential

		credential.Username, credential.Password = user, password
		fix.reference, fix.fetcher.Transport = publicHost+"/"+imageRepo+":latest", site
		fix.fetcher.Credential = auth.StaticCredential(publicHost, credential)

		err := fix.image(t.Context(), t)
		if !errors.Is(err, test.want) || !maps.Equal(site.Asked(), test.asked) {
			t.Errorf("%s: %v, asked %v", test.realm, err, site.Asked())
		}

		if text := fmt.Sprint(err); strings.Contains(text, password) ||
			strings.Contains(text, encoded) {
			t.Errorf("%s: the error has the token: %s", test.realm, text)
		}
	}
}
