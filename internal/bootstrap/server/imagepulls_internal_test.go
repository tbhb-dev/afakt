// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/faults"
)

// serveImagePulls asks a server with this pull once for each reference. It returns a line with
// the status and the answer of each.
func serveImagePulls(
	t *testing.T, log *slog.Logger, addresses <-chan string,
	pull func(context.Context, string) (string, error), references ...string,
) string {
	t.Helper()

	cfg := listenerConfig("127.0.0.1", filepath.Join(t.TempDir(), "api.sock"))
	ctx, stop := context.WithCancel(context.WithoutCancel(t.Context()))
	done := make(chan error, 1)

	api := newAPI(cfg, serverfiles.New(nil))
	api.Webhook = webhook.Handler(ctx, log, nil)
	api.Pull = pull

	go func() { done <- api.Serve(ctx, log) }()

	finish := sync.OnceFunc(func() { stop(); requireOK(t, <-done) })
	t.Cleanup(finish)

	for range 2 {
		<-addresses
	}

	var answers strings.Builder

	send := caller(t, "unix", cfg.Server.Socket)

	for _, reference := range references {
		status, body := send("POST /api/v1/image-pulls", `{"reference":"`+reference+`"}`)
		fmt.Fprintf(&answers, "%d %s\n", status, strings.TrimSpace(body))
	}

	finish()

	return answers.String()
}

// imageTokenService has this packages token in the default project, and its value in values.
func imageTokenService(
	t *testing.T, log *slog.Logger, values *secretstoretest.Fake, token string,
) *secrets.Service {
	t.Helper()

	store, _, err := sqlite.Folder{State: "", Log: nil}.Open(t.Context())
	requireOK(t, err)
	t.Cleanup(func() { _ = store.Close() })

	var record secret.Secret

	record.ProjectID, record.Name = defaultProject, "images"
	record.Type, record.State = secret.GitHubPackagesToken, secret.Ready
	record.Expiry, record.ExpiresAt = secret.ExpiryExact, time.Now().Add(24*time.Hour)

	service := secrets.New(store, values, store, &fakeLock{nil}, log,
		deploymentOf(t, store))
	_, err = service.Create(t.Context(), "tester", record, []byte(token))
	requireOK(t, err)

	return service
}

// signedImages returns the pulls of a server that can pull.
func signedImages(pull secrets.Pull, service *secrets.Service, cache string) *secrets.SignedImages {
	signed := pull.Signed(service, defaultProject, cache)
	if signed == nil {
		panic("no pulls") // nilaway doesn't know that t.Fatal ends the test.
	}

	return signed
}

// Only the registry is a stand-in here. An image without a good signature fails, no part of it
// arrives, and neither an answer nor the log shows the token or an address with a signature.
func TestImagePull(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	token := "ghp_" + strings.Repeat("Z", 36)
	site := vmimagetest.PrivateSite(t, runtime.GOARCH)
	site.SignIn = "tbhb-agent:" + token

	var outage sync.Once

	site.Fail = func(*http.Request) int {
		status := 0

		outage.Do(func() { status = http.StatusBadGateway })

		return status
	}

	var (
		logs      bytes.Buffer
		fetcher   vmimage.Fetcher
		cache     = t.TempDir()
		addresses = make(chan string, 2)
		log       = slog.New(listenerLog{slog.NewTextHandler(&logs, nil), addresses})
		service   = imageTokenService(t, log, secretstoretest.NewFake(0), token)
	)

	fetcher.Transport = site
	pull := signedImages(privateImage(log, fetcher), service, cache).Fetch

	answers := serveImagePulls(t, log, addresses, pull, "latest", "v9")
	got := regexp.MustCompile(`(?m)^\d+|image-[a-z-]+`).FindAllString(answers, -1)

	if !slices.Equal(got, []string{"502", "image-not-signed", "404", "image-not-found"}) {
		t.Errorf("got %q in %s", got, answers)
	}

	if !strings.Contains(logs.String(), "fault="+faults.ImageRegistryUnreachable.String()) {
		t.Errorf("the log lacks the registry's fault: %s", &logs)
	}

	for _, needle := range []string{
		token, base64.StdEncoding.EncodeToString([]byte(token)),
		base64.StdEncoding.EncodeToString([]byte(site.SignIn)), "signature=", "session",
	} {
		if strings.Contains(answers+logs.String(), needle) {
			t.Errorf("%q is in %s %s", needle, answers, &logs)
		}
	}

	parts, err := filepath.Glob(filepath.Join(cache, "[bp]*", "*")) // blobs, partial
	if err != nil || len(parts) != 0 {
		t.Errorf("the cache has %v: %v", parts, err)
	}

	answers = serveImagePulls(t, log, addresses, nil, "latest")
	if !strings.HasPrefix(answers, "404 ") {
		t.Errorf("without a pull: %s", answers)
	}
}

// The error of a store can quote a value. Neither the answer nor the log repeats it.
func TestImagePullStoreFails(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	token := "ghp_" + strings.Repeat("Z", 36)
	encoded := base64.StdEncoding.EncodeToString([]byte(token))

	var (
		logs      bytes.Buffer
		fetcher   vmimage.Fetcher
		addresses = make(chan string, 2)
		log       = slog.New(listenerLog{slog.NewTextHandler(&logs, nil), addresses})
		values    = secretstoretest.NewFake(0)
		service   = imageTokenService(t, log, values, token)
	)

	values.Fail(fmt.Errorf("%s %s from the vendor: %w", token, encoded, errors.ErrUnsupported))

	pull := signedImages(privateImage(log, fetcher), service, t.TempDir()).Fetch
	answers := serveImagePulls(t, log, addresses, pull, "latest")

	if !strings.HasPrefix(answers, "500 ") {
		t.Errorf("got %s", answers)
	}

	for _, needle := range []string{token, encoded, "vendor"} {
		if strings.Contains(answers+logs.String(), needle) {
			t.Errorf("%q is in %s %s", needle, answers, &logs)
		}
	}
}

// A file is where Sigstore's trusted root belongs, so nothing can check the signature. Nobody
// may call it a bad one then.
func TestImagePullWithoutTrustedRoot(t *testing.T) {
	t.Parallel()

	cache, site := t.TempDir(), vmimagetest.PrivateSite(t, runtime.GOARCH)
	index := site.Registry.Tagged(vmimagetest.PrivateRepo, "latest")
	site.Registry.Sign(t, index, []byte("unchecked"))
	requireOK(t, os.WriteFile(filepath.Join(cache, "sigstore"), nil, 0o600))

	var fetcher vmimage.Fetcher

	fetcher.Transport = site
	token := port.NewSecretValue([]byte(vmimagetest.PrivateToken))

	pull := privateImage(slog.New(slog.DiscardHandler), fetcher)

	_, err := pull.Images.Fetch(t.Context(), token, cache, "latest")
	if err == nil || err.Error() != "image-pull-failed: Sigstore's trusted root can't be loaded" {
		t.Errorf("without a trusted root: %v", err)
	}
}

// checkedBy has the check of the signature answer what verdict says at that moment.
func checkedBy(t *testing.T, pull secrets.Pull, verdict *error) secrets.Pull {
	t.Helper()

	private, ok := pull.Images.(vmimage.Private)
	if !ok {
		t.Fatalf("%T", pull.Images)
	}

	private.Verify = func(context.Context, string, [][]byte, string) error { return *verdict }
	pull.Images = private

	return pull
}

// openedPart says what a caller gets for part: the media type of the open file, or all that it
// can read of the error, which is the text and the image's error inside.
func openedPart(t *testing.T, signed *secrets.SignedImages, part string) string {
	t.Helper()

	file, err := signed.Open(part)
	if err != nil {
		var image interface{ Unwrap() error }
		if !errors.As(err, &image) {
			t.Errorf("%s: %v", part, err)
		}

		return fmt.Sprintf("%v: %#v", err, image)
	}

	requireOK(t, file.Close())

	return "open " + file.MediaType
}

// Only the files of the checked image open. A file on the list that's gone, one that isn't on
// the list though the cache has it, and each file of a refused image give the same error.
func TestUnlistedPartReadsAsMissing(t *testing.T) {
	t.Parallel()

	cache, site := t.TempDir(), vmimagetest.PrivateSite(t, runtime.GOARCH)
	manifest, layer := site.Registry.Image(t, vmimagetest.PrivateRepo, runtime.GOARCH)
	index := site.Registry.Tagged(vmimagetest.PrivateRepo, "latest")

	var (
		fetcher vmimage.Fetcher
		verdict error
		log     = slog.New(slog.DiscardHandler)
	)

	fetcher.Transport = site
	pull := checkedBy(t, privateImage(log, fetcher), &verdict)

	values := secretstoretest.NewFake(0)
	service := imageTokenService(t, log, values, vmimagetest.PrivateToken)
	signed := signedImages(pull, service, cache)

	digest, err := signed.Fetch(t.Context(), "latest")
	requireOK(t, err)

	open := func(part string) string { return openedPart(t, signed, part) }

	for part, want := range map[string]string{
		digest: "open " + index.MediaType, manifest.Digest.String(): "open " + manifest.MediaType,
		layer.Digest.String(): "open ",
	} {
		if got := open(part); got != want {
			t.Errorf("%s: %s, want %s", part, got, want)
		}
	}

	other := strings.Repeat("0", 64)
	requireOK(t, os.WriteFile(filepath.Join(cache, "blobs", other), []byte("another"), 0o400))
	unlisted := open("sha256:" + other)

	requireOK(t, os.Remove(filepath.Join(cache, "blobs", layer.Digest.Encoded())))
	gone := open(layer.Digest.String())

	if unlisted != gone || !strings.Contains(gone, "image-not-found") {
		t.Errorf("not on the list: %s, and gone: %s", unlisted, gone)
	}

	verdict = releasebundle.ErrSignature

	_, err = signed.Fetch(t.Context(), digest)
	if err == nil || err.Error() != "image-not-signed" {
		t.Errorf("refused: %v", err)
	}

	for _, part := range []string{digest, manifest.Digest.String()} {
		if got := open(part); got != unlisted {
			t.Errorf("after the refusal, %s: %s", part, got)
		}
	}
}
