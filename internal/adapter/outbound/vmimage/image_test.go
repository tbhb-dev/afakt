// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote/auth"
	"pgregory.net/rapid"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
	"go.tbhb.dev/afakt/internal/support/faults"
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
	fix.registry.SetIntercept(slowly(fix.layer, 8, imageWait/5))

	err := fix.image(t.Context(), t)
	if err != nil {
		t.Fatal(err)
	}
}

func TestImageStoppedRegistry(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	fix.fetcher.Silence = imageWait
	fix.registry.SetIntercept(halfway(fix.layer))

	start := time.Now()

	err := fix.image(t.Context(), t)

	slow := "image-download-slow: " + fix.registry.Host() + ": no data arrived"
	if err == nil || !strings.Contains(err.Error(), slow) ||
		!strings.Contains(err.Error(), fix.reference) || time.Since(start) > 10*time.Second {
		t.Fatalf("stalled fetch: %v", err)
	}

	_, err = os.Stat(filepath.Join(fix.fetcher.Cache, "blobs", fix.layer.Digest.Encoded()))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial entry is visible: %v", err)
	}

	// The next fetch resumes where this one stopped.
	var asked string

	fix.registry.SetIntercept(func(_ http.ResponseWriter, req *http.Request, _ []byte) bool {
		asked += req.Header.Get("Range")

		return false
	})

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
	fix.registry.SetIntercept(halfway(fix.layer))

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
	fix.registry.SetIntercept(slowly(fix.layer, 4, 50*time.Millisecond))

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
		intercept := func(writer http.ResponseWriter, req *http.Request, content []byte) bool {
			if !strings.HasSuffix(req.URL.Path, wrong.Digest.String()) {
				return false
			}

			_, _ = writer.Write(bytes.Repeat([]byte("x"), len(content)))

			return true
		}
		fix.registry.SetIntercept(intercept)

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

	fix.registry.SetIntercept(func(writer http.ResponseWriter, _ *http.Request, _ []byte) bool {
		writer.Header().Set("Content-Length", strconv.Itoa(1<<30))

		return true
	})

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

		ctx, cancel := context.WithCancel(t.Context())
		got, refuse := fix.checked(errRefused), fix.fetcher.Verify
		// The cancel comes during the check, and the refusal still counts.
		fix.fetcher.Verify = func(ctx context.Context, digest string, bundles [][]byte) error {
			cancel()

			return refuse(ctx, digest, bundles)
		}

		err = fix.image(ctx, t)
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

			var reports recorder

			fix.fetcher.Reporter = &reports

			err := fix.image(t.Context(), t)
			// Only a registry that can't answer gets more tries, and so reports.
			busy := test.status == http.StatusInternalServerError
			news := map[bool]int{true: 2}[busy]

			if err == nil || !strings.Contains(err.Error(), test.want) || len(reports) != news ||
				strings.Contains(err.Error(), "image-registry-unreachable: ") != busy ||
				errors.Is(err, errdef.ErrNotFound) || len(*got) != 0 || len(fix.parts(t)) != 0 {
				t.Errorf("%s: %v, checked %q, reports %q", test.failing, err, *got, reports)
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
		fix.fetcher.Credential = credential
		fix.checked(nil)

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

// A sign-in needs Verify, takes only a user name and a password, and isn't for
// Archive. Nothing leaves before a refusal.
func TestSignInGuards(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	site := &vmimagetest.Private{
		Registry: fix.registry, Host: publicHost, SignIn: ":hunter2",
		Realm: home + "/token", Fail: nil,
	}

	var cred, refresh, access auth.Credential

	cred.Password, refresh.RefreshToken, access.AccessToken = "hunter2", "secret-r", "secret-a"
	fix.reference, fix.fetcher.Transport = publicHost+"/"+imageRepo+":latest", site
	fix.fetcher.Credential = cred

	unchecked := fix.image(t.Context(), t)

	fix.checked(nil)

	_, _, archive := fix.fetcher.Archive(t.Context(), fix.reference, imageArch, t.TempDir())

	for _, test := range []struct {
		cred      auth.Credential
		got, want error
	}{
		{cred, unchecked, vmimage.ErrNoVerify},
		{cred, archive, vmimage.ErrNoVerify},
		{refresh, nil, vmimage.ErrCredential},
		{access, nil, vmimage.ErrCredential},
		{cred, nil, nil}, // Last, because only this one asks the registry.
	} {
		fix.fetcher.Credential = test.cred
		if test.got == nil {
			test.got = fix.image(t.Context(), t)
		}

		if !errors.Is(test.got, test.want) || (len(site.Asked()) == 0) != (test.want != nil) ||
			strings.Contains(fmt.Sprint(test.got), "secret-") {
			t.Errorf("%v, want %v, asked %v", test.got, test.want, site.Asked())
		}
	}
}

const home, elsewhere = "https://" + publicHost, "https://" + publicHost + ":8443"

// A turn is how the registry deals with one request. Zero is the usual way.
type turn struct {
	status int    // Below 0, the connection breaks.
	to     string // Where a 401 asks for the sign-in, or where a 307 leads.
}

// astray takes one of turns for each request to site, and notes who else got
// credentials. Its errors repeat all that it knows.
type astray struct {
	site  vmimagetest.Private
	turns []turn
	leaks []string
}

func (a *astray) RoundTrip(req *http.Request) (*http.Response, error) {
	now := a.turns[0]
	a.turns = a.turns[1:]

	credentials := req.Header.Get("Authorization")
	if credentials != "" && req.URL.Scheme+"://"+req.URL.Host != home {
		a.leaks = append(a.leaks, req.URL.String())
	}

	if now.status < 0 {
		return nil, fmt.Errorf("%w after %s", net.ErrClosed, credentials)
	}

	a.site.Fail = func(*http.Request) int { return now.status }

	response, err := a.site.RoundTrip(req)
	if err == nil && now.to != "" {
		response.Header.Set("WWW-Authenticate", `Bearer realm="`+now.to+`/token"`)
		response.Header.Set("Location", now.to+req.URL.Path+"?signature=hunter2")
	}

	return response, errors.Join(err)
}

// However often the fetcher tries again, and wherever the registry sends it then,
// the credentials stay at the registry, and no error or report has them.
func TestSignInTriesAgain(t *testing.T) {
	t.Parallel()

	usual, busy, lost := turn{0, ""}, turn{http.StatusServiceUnavailable, ""}, turn{-1, ""}
	turns := rapid.SampledFrom([]turn{
		usual, busy, lost,
		{http.StatusForbidden, ""},
		{http.StatusUnauthorized, home}, // The session is over.
		{http.StatusUnauthorized, elsewhere},
		{http.StatusTemporaryRedirect, elsewhere},
		{http.StatusTemporaryRedirect, "http://" + publicHost},
		{http.StatusTemporaryRedirect, "https://203.0.113.7"},
	})

	var credential auth.Credential

	credential.Username, credential.Password = "someone", "hunter2"
	fix := newImageFixture(t)
	fix.registry.Sign(t, fix.registry.Tagged(imageRepo, "latest"), []byte("bundle"))
	fix.checked(nil)
	fix.reference = publicHost + "/" + imageRepo + ":latest"
	fix.fetcher.Credential = credential

	rapid.Check(t, func(run *rapid.T) {
		var err error

		site, logs := new(astray), new(bytes.Buffer)

		// The first try fails right after the sign-in, so all of drawn comes later.
		drawn := rapid.SliceOfN(turns, 0, 8).Draw(run, "turns")
		site.turns = slices.Concat([]turn{usual, usual, busy}, drawn, make([]turn, 99))
		site.site.Registry, site.site.Host = fix.registry, publicHost
		site.site.SignIn, site.site.Realm = "someone:hunter2", home+"/token"
		fix.fetcher.Reporter = faults.LogReporter{Log: slog.New(slog.NewTextHandler(logs, nil))}

		synctest.Test(t, func(t *testing.T) {
			fix.fetcher.Cache, fix.fetcher.Transport = t.TempDir(), site
			err = fix.image(t.Context(), t)
		})

		// Three tries are enough for two failures that end by themselves.
		rest := slices.DeleteFunc(drawn, func(t turn) bool { return t == usual })
		works := len(rest) == 0 || len(rest) == 1 && (rest[0] == busy || rest[0] == lost)
		text := fmt.Sprint(err, logs.String())

		if len(site.leaks) != 0 || works && err != nil || !strings.Contains(text, "handling") ||
			regexp.MustCompile("hunter2|c29tZW9uZTpodW50ZXIy|Bearer").MatchString(text) {
			run.Errorf("credentials at %q, %s", site.leaks, text)
		}
	})
}

// An answer is what a registry does with one request. A number is a status.
const (
	good   = "good"
	silent = "silent"
	broken = "broken" // The connection breaks before an answer.
	cut    = "cut"    // It breaks after some bytes.
	short  = "short"  // It ends after some bytes, without an error.
	denied = "403"
	busy   = "503"

	someBytes = 3
)

// recorder keeps the state, fault, subject, and tries of each report.
type recorder []string

func (r *recorder) Report(_ context.Context, report faults.Report) {
	line := fmt.Sprintf("%s %s %s %d", report.State, report.Fault, report.Subject, report.Tries)
	*r = append(*r, line)
}

// scripted answers without a network, so it also works in virtual time.
type scripted struct {
	registry http.Handler
	next     func(*http.Request) string
}

func (s scripted) RoundTrip(req *http.Request) (*http.Response, error) {
	answer, out := s.next(req), httptest.NewRecorder()

	switch answer {
	case silent:
		<-req.Context().Done()

		return nil, req.Context().Err() //nolint:wrapcheck // As a transport does.
	case broken:
		return nil, io.ErrUnexpectedEOF
	case good, cut, short:
		s.registry.ServeHTTP(out, req)
	default:
		status, _ := strconv.Atoi(answer)
		out.WriteHeader(status)
	}

	response := out.Result()
	response.Request = req

	end := map[string]error{cut: io.ErrUnexpectedEOF, short: io.EOF}[answer]
	if end != nil {
		some := io.LimitReader(response.Body, someBytes)
		response.Body = io.NopCloser(io.MultiReader(some, iotest.ErrReader(end)))
	}

	return response, nil
}

// Only what can end by itself gets more tries, a fault, and reports. The limits
// are the ones that a person has.
func TestRegistryFails(t *testing.T) {
	t.Parallel()

	for answer, tries := range map[string]int{busy: 3, "429": 3, silent: 3, denied: 1, "404": 1} {
		fix := newImageFixture(t)
		subject := "image-registry-unreachable " + fix.registry.Host()

		synctest.Test(t, func(t *testing.T) {
			var reports recorder

			asked, start := 0, time.Now()
			fix.fetcher.Reporter = &reports
			fix.fetcher.Transport = scripted{fix.registry, func(*http.Request) string {
				asked++

				return answer
			}}

			err := fix.image(t.Context(), t)
			_, named := faults.Of(err)
			took := time.Since(start)

			// One try has no reports, and three have both.
			want := recorder{"handling " + subject + " 1", "unresolved " + subject + " 3"}[:tries-1]

			if err == nil || named != (tries > 1) || asked != tries ||
				!slices.Equal(reports, want) ||
				answer == silent && (took < 90*time.Second || took > 100*time.Second) {
				t.Errorf("%s: %d tries in %s, reports %q, %v", answer, asked, took, reports, err)
			}
		})
	}
}

// layerScript gives the requests for a layer one of answers each, and then good
// ones. It notes a request that finds fewer bytes than came, or one too many.
type layerScript struct {
	partial, layer  string // The file that keeps the bytes, and the digest.
	answers, served []string
	came, failed    int
	wrong           string
	reports         recorder
	err             error
}

// check looks at what the request found.
func (l *layerScript) check(asked string) {
	kept, _ := os.ReadFile(l.partial)
	if len(kept) != l.came || asked != "" && asked != fmt.Sprintf("bytes=%d-23", l.came) ||
		slices.Contains(l.served, denied) || l.failed == 3 {
		l.wrong = fmt.Sprintf("%d of %d bytes are there, range %q", len(kept), l.came, asked)
	}
}

func (l *layerScript) next(req *http.Request) string {
	if !strings.HasSuffix(req.URL.Path, l.layer) {
		return good
	}

	asked, answer := req.Header.Get("Range"), l.answers[0]
	l.answers = l.answers[1:]
	partway := slices.Contains([]string{cut, short}, answer)

	l.check(asked)

	switch {
	case partway && asked == "" && l.came > 0:
		answer = good // It only shows that there are ranges.
	case partway:
		l.came += someBytes
	case asked != "" && (answer == denied || answer == busy):
		answer = broken // After a status, the download may start again.
	}

	l.served = append(l.served, answer)
	l.failed += map[string]int{silent: 1, broken: 1, cut: 1, short: 1, busy: 1}[answer]

	return answer
}

// download fetches an image into an empty cache.
func (fix *imageFixture) download(t *testing.T, answers []string) *layerScript {
	t.Helper()

	script := new(layerScript)
	script.layer = fix.layer.Digest.Encoded()
	script.answers = slices.Concat(answers, slices.Repeat([]string{good}, 9))

	synctest.Test(t, func(t *testing.T) {
		own := *fix
		own.fetcher.Cache, own.fetcher.Reporter = t.TempDir(), &script.reports
		script.partial = filepath.Join(own.fetcher.Cache, "partial", script.layer)
		own.fetcher.Transport = scripted{fix.registry, script.next}
		script.err = own.image(t.Context(), t)
	})

	return script
}

// A download goes on where the last try stopped, also if the registry was silent
// when it was asked for the rest.
func TestDownloadGoesOn(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	slow := " image-download-slow " + fix.registry.Host()

	for answers, want := range map[string]recorder{
		"short,good,good":          {"handling" + slow + " 1", "ended" + slow + " 2"},
		"cut,good,silent,good,cut": {"handling" + slow + " 1", "unresolved" + slow + " 3"},
	} {
		got := fix.download(t, strings.Split(answers, ","))
		if got.wrong != "" || strings.Join(got.served, ",") != answers ||
			!slices.Equal(got.reports, want) {
			t.Errorf("%s: %+v", answers, got)
		}
	}
}

// Whatever the registry does, a download fails with a fault after three tries
// and not before, ends at a refusal without one, and never loses a byte.
func TestDownloadAnySequence(t *testing.T) {
	t.Parallel()

	fix := newImageFixture(t)
	answers := rapid.SampledFrom([]string{good, silent, broken, cut, short, busy, denied})

	rapid.Check(t, func(run *rapid.T) {
		got := fix.download(t, rapid.SliceOfN(answers, 0, 8).Draw(run, "answers"))
		_, named := faults.Of(got.err)
		worked := got.failed < 3 && !slices.Contains(got.served, denied)

		if got.wrong != "" || named != (got.failed == 3) || (got.err == nil) != worked {
			run.Fatalf("answers %v, wrong %q, error %v", got.served, got.wrong, got.err)
		}
	})
}

// Only a damaged part in the cache counts as damage, and it has ended only once
// a new download worked.
func TestSavedDamage(t *testing.T) {
	t.Parallel()

	for answer, last := range map[string]string{denied: "unresolved", good: "ended"} {
		var reports recorder

		fix := newImageFixture(t)
		entry := filepath.Join(fix.fetcher.Cache, "blobs", fix.layer.Digest.Encoded())

		err := errors.Join(fix.image(t.Context(), t), os.Remove(entry),
			os.WriteFile(entry, []byte("damaged"), 0o600))
		if err != nil {
			t.Fatal(err)
		}

		// By digest, afakt asks the registry only for the damaged part.
		fix.reference = fix.registry.Host() + "/" + imageRepo + "@" + fix.manifest.Digest.String()
		fix.fetcher.Reporter = &reports
		fix.fetcher.Transport = scripted{fix.registry, func(*http.Request) string { return answer }}
		err = fix.image(t.Context(), t)
		_, named := faults.Of(err)

		subject := " cached-image-damaged " + fix.layer.Digest.String() + " 1"
		if named || (err == nil) != (answer == good) ||
			!slices.Equal(reports, recorder{"handling" + subject, last + subject}) {
			t.Errorf("%s: reports %q, %v", answer, reports, err)
		}
	}
}

// A folder in the way of a good part is neither damage nor a fault.
func TestDestinationInTheWay(t *testing.T) {
	t.Parallel()

	var reports recorder

	fix, layout := newImageFixture(t), t.TempDir()
	fix.fetcher.Reporter = &reports

	err := errors.Join(fix.image(t.Context(), t),
		os.MkdirAll(filepath.Join(layout, "blobs/sha256", fix.layer.Digest.Encoded(), "x"), 0o700))
	if err != nil {
		t.Fatal(err)
	}

	_, err = fix.fetcher.Image(t.Context(), fix.reference, imageArch, layout)
	if _, named := faults.Of(err); err == nil || named || len(reports) != 0 {
		t.Errorf("reports %q, %v", reports, err)
	}
}

// A cache-only fetch sends no request. It succeeds only by a digest, without a check
// of signatures, and with each part that the digest leads to whole. A disk that fails
// and an ended context keep their own errors.
func TestImageCacheOnly(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		fix := newImageFixture(t)
		index := fix.registry.Tagged(imageRepo, "latest").Digest
		err := fix.image(t.Context(), t)

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		const byTag = ":latest"

		byIndex := "@" + index.String()
		asked := rapid.SampledFrom([]string{byIndex, "@" + fix.manifest.Digest.String(), byTag}).
			Draw(draw, "asked")
		fix.reference = fix.registry.Host() + "/" + imageRepo + asked
		fix.fetcher.CacheOnly = true
		fix.registry.Close() // A request would fail, with another error than these.

		harms := map[string]struct {
			do   func(part string) error
			want error
		}{
			"none": {func(string) error { return nil }, nil},
			"gone": {os.Remove, vmimage.ErrNotCached},
			"emptied": {func(part string) error {
				return errors.Join(os.Chmod(part, 0o600), os.WriteFile(part, nil, 0o600))
			}, vmimage.ErrNotCached},
			"unreadable": {func(part string) error {
				return errors.Join(os.Chmod(part, 0))
			}, fs.ErrPermission},
			"verified": {func(string) error {
				fix.checked(nil)

				return nil
			}, vmimage.ErrNotCached},
		}
		// The lock files of past downloads aren't parts of the image.
		parts := slices.DeleteFunc(fix.parts(t), func(part string) bool {
			return strings.HasSuffix(part, ".lock")
		})
		part := rapid.SampledFrom(parts).Draw(draw, "part")
		harm := rapid.SampledFrom(slices.Sorted(maps.Keys(harms))).Draw(draw, "harm")
		err = errors.Join(err, harms[harm].do(part))

		want := harms[harm].want
		if harm == "unreadable" && os.Geteuid() == 0 {
			want = nil // Root can read it anyway.
		}

		if asked != byIndex && filepath.Base(part) == index.Encoded() {
			want = nil // The manifest doesn't lead to the index.
		}

		if asked == byTag || harm == "verified" {
			want = vmimage.ErrNotCached
		}

		// A tag never comes from the cache, so only a digest notices the end.
		if rapid.Bool().Draw(draw, "canceled") && asked != byTag {
			cancel()

			want = context.Canceled
		}

		got := fix.image(ctx, t)
		if err != nil || !errors.Is(got, want) {
			draw.Fatalf("%s, %s %s: %v, want %v (%v)", asked, harm, part, got, want, err)
		}
	})
}
