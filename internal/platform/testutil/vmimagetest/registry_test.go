// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimagetest_test

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"go.tbhb.dev/afakt/internal/platform/testutil/vmimagetest"
)

func TestRegistryAndArchive(t *testing.T) {
	t.Parallel()

	reg := vmimagetest.New(t)
	defer reg.Close()

	if reg.Host() == "" {
		t.Fatal("expected registry host")
	}

	archive := vmimagetest.Tar(t, vmimagetest.VMFiles("amd64"))
	manifest, layer := reg.Archive(t, "repo/vm", archive)

	got := reg.Tagged("repo/vm", "latest")
	if got.Digest != manifest.Digest {
		t.Fatalf("got digest %s, want %s", got.Digest, manifest.Digest)
	}

	var client http.Client

	client.Transport = reg.Transport()

	checkStatus(t, &client, "https://"+reg.Host()+"/v2/repo/vm/manifests/latest", http.StatusOK)
	checkStatus(
		t, &client, "https://"+reg.Host()+"/v2/repo/vm/blobs/"+layer.Digest.String(), http.StatusOK,
	)
	checkStatus(
		t, &client, "https://"+reg.Host()+"/v2/repo/vm/blobs/sha256:missing", http.StatusNotFound,
	)

	if len(reg.Downloads()) != 2 {
		t.Fatalf("got downloads %v, want 2", reg.Downloads())
	}

	reg.SetIntercept(func(w http.ResponseWriter, _ *http.Request, _ []byte) bool {
		w.WriteHeader(http.StatusTeapot)

		return true
	})

	checkStatus(t, &client, "https://"+reg.Host()+"/v2/repo/vm/manifests/latest", http.StatusTeapot)
	reg.SetIntercept(nil)
}

func TestImageReferrersAndPrivateSite(t *testing.T) {
	t.Parallel()

	site := vmimagetest.PrivateSite(t, "amd64")
	manifest := site.Registry.Tagged(vmimagetest.PrivateRepo, "latest")
	image, _ := site.Registry.Image(t, "repo/img", "amd64")

	for range 12 {
		site.Registry.Sign(t, image, []byte("bundle"), func(m *ocispec.Manifest) {
			m.Annotations = map[string]string{"k": "v"}
		})
	}

	var client http.Client

	client.Transport = site

	base := "https://" + site.Host

	checkStatus(
		t,
		&client,
		base+"/v2/"+vmimagetest.PrivateRepo+"/manifests/latest",
		http.StatusUnauthorized,
	)

	basic := base64.StdEncoding.EncodeToString([]byte(site.SignIn))
	checkAuthStatus(t, &client, base+"/token", "Basic "+basic, http.StatusOK)
	checkAuthStatus(
		t, &client, base+"/v2/"+vmimagetest.PrivateRepo+"/manifests/latest",
		"Bearer session", http.StatusOK,
	)

	checkRedirect(
		t, site, base+"/v2/"+vmimagetest.PrivateRepo+"/blobs/"+manifest.Digest.String(),
		"Bearer session", vmimagetest.Storage,
	)

	checkReferrers(
		t, &client, "https://"+vmimagetest.Storage+"/v2/repo/img/referrers/"+image.Digest.String(),
	)
	checkStatus(
		t, &client, "https://"+vmimagetest.Storage+"/v2/repo/img/referrers/sha256:none",
		http.StatusNotFound,
	)

	site.Fail = func(*http.Request) int { return http.StatusForbidden }

	checkStatus(t, &client, base+"/v2/repo/img/manifests/latest", http.StatusForbidden)

	site.Fail = nil
}

func checkStatus(t *testing.T, client *http.Client, url string, want int) {
	t.Helper()

	checkAuthStatus(t, client, url, "", want)
}

func checkAuthStatus(t *testing.T, client *http.Client, url, auth string, want int) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)

		return
	}

	if auth != "" {
		req.Header.Set("Authorization", auth)
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)

		return
	}

	_ = resp.Body.Close()

	if resp.StatusCode != want {
		t.Fatalf("GET %s status = %d, want %d", url, resp.StatusCode, want)
	}
}

func checkRedirect(t *testing.T, transport http.RoundTripper, url, auth, host string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)

		return
	}

	req.Header.Set("Authorization", auth)

	resp, err := transport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)

		return
	}

	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusTemporaryRedirect ||
		!strings.Contains(resp.Header.Get("Location"), host) {
		t.Fatalf(
			"redirect = %d %q, want 307 to %s",
			resp.StatusCode,
			resp.Header.Get("Location"),
			host,
		)
	}
}

func checkReferrers(t *testing.T, client *http.Client, url string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)

		return
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)

		return
	}

	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK || resp.Header.Get("Link") == "" {
		t.Fatalf("referrers status = %d link = %q", resp.StatusCode, resp.Header.Get("Link"))
	}
}
