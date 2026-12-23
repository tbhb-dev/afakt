// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releaselist_test

import (
	"crypto"
	"crypto/ed25519"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/config"
	"github.com/theupdateframework/go-tuf/v2/metadata/updater"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
)

const day = 24 * time.Hour

// fixture is one list, served over HTTP to a client.
type fixture struct {
	t              *testing.T
	dir, url, seen string
	root           []byte
	key            ed25519.PrivateKey
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	_, rootKey, rootErr := ed25519.GenerateKey(nil)
	_, online, onlineErr := ed25519.GenerateKey(nil)
	signer, signerErr := signature.LoadSigner(rootKey, crypto.Hash(0))
	check(t, errors.Join(rootErr, onlineErr, signerErr))

	root := metadata.Root(time.Now().Add(365 * day))

	for role, key := range map[string]ed25519.PrivateKey{
		"root": rootKey, "targets": online, "snapshot": online, "timestamp": online,
	} {
		public, err := metadata.KeyFromPublicKey(key.Public())
		check(t, errors.Join(err, root.Signed.AddKey(public, role)))
	}

	_, signErr := root.Sign(signer)
	data, dataErr := root.ToBytes(false)
	check(t, errors.Join(signErr, dataErr))

	list := &fixture{t: t, dir: t.TempDir(), url: "", seen: t.TempDir(), root: data, key: online}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.FileServer(http.Dir(list.dir)).ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	list.url = server.URL

	return list
}

func (f *fixture) publish(now time.Time, sequence int64, digest string) error {
	return errors.Join(releaselist.Publish(f.dir, f.root, f.key, releaselist.Release{
		Version: "v0.1.0-dev", Commit: "abc1234", Sequence: sequence,
		Identity: "https://example.test/release",
		Platforms: map[string]releaselist.Platform{"linux_amd64": {
			Address: "r.test/bundle", Digest: "sha256:" + strings.Repeat(digest, 64), Size: 1,
		}},
	}, now))
}

// want downloads a descriptor the way a host does, starting from the root
// file, and looks for contains in it or in the reason for its refusal.
func (f *fixture) want(path, contains string) {
	f.t.Helper()

	cfg, err := config.New(f.url+"/metadata", f.root)
	if err != nil || cfg == nil {
		f.t.Fatal("no client configuration:", err)

		return
	}

	cfg.LocalMetadataDir, cfg.LocalTargetsDir = f.seen, f.t.TempDir()
	cfg.RemoteTargetsURL = f.url + "/targets"
	client, err := updater.New(cfg)
	check(f.t, err)

	var (
		info *metadata.TargetFiles
		data []byte
	)

	err = client.Refresh()
	if err == nil {
		info, err = client.GetTargetInfo(path)
	}

	if err == nil {
		_, data, err = client.DownloadTarget(info, "", "")
	}

	got := string(data)
	if err != nil {
		got = err.Error()
	}

	if !strings.Contains(got, contains) {
		f.t.Fatalf("%s: got %q, want %q", path, got, contains)
	}
}

func TestClientFindsThePublishedRelease(t *testing.T) {
	t.Parallel()

	list := newFixture(t)
	check(t, list.publish(time.Now(), 1, "a"))
	list.want("dev/latest.json", `"sequence":1`)
	list.want("dev/1.json", `"sequence":1`)
}

func TestClientRejectsAnExpiredListAndAChangedDescriptor(t *testing.T) {
	t.Parallel()

	expired := newFixture(t)
	check(t, expired.publish(time.Now().Add(-25*time.Hour), 1, "a"))
	expired.want("dev/latest.json", "expired")

	list := newFixture(t)
	check(t, list.publish(time.Now(), 1, "a"))

	names, err := filepath.Glob(filepath.Join(list.dir, "targets/dev/*.1.json"))
	check(t, err)

	for _, name := range names {
		check(t, os.WriteFile(name, []byte("changed"), 0o600))
	}

	list.want("dev/1.json", "mismatch")
}

// files reads the metadata and the descriptors of the published list.
func (f *fixture) files() map[string]string {
	f.t.Helper()

	files, dir := map[string]string{}, os.DirFS(f.dir)

	for _, pattern := range []string{"metadata/*", "targets/*/*"} {
		names, globErr := fs.Glob(dir, pattern)
		check(f.t, globErr)

		for _, path := range names {
			data, err := fs.ReadFile(dir, path)
			check(f.t, err)

			files[path] = string(data)
		}
	}

	return files
}

func TestPublishRefusesADirectoryThatHasMetadata(t *testing.T) {
	t.Parallel()

	list, now := newFixture(t), time.Now()
	check(t, list.publish(now, 1, "a"))

	before := list.files()

	err := list.publish(now.Add(time.Second), 2, "b")
	if err == nil || !strings.Contains(err.Error(), "already has metadata") {
		t.Fatal("unexpected result:", err)
	}

	if !maps.Equal(before, list.files()) {
		t.Fatal("the refused publish changed the files")
	}
}

func TestPublishRefusesTheWrongKeyAndAnExpiredRoot(t *testing.T) {
	t.Parallel()

	wrongKey := newFixture(t)
	wrongKey.key = newFixture(t).key

	for reason, refused := range map[string]struct {
		list  *fixture
		later time.Duration
	}{
		"sign ":           {wrongKey, 0},
		"root is expired": {newFixture(t), 366 * day},
	} {
		err := refused.list.publish(time.Now().Add(refused.later), 1, "a")
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("got %v, want %q", err, reason)
		}

		_, err = os.Stat(filepath.Join(refused.list.dir, "metadata"))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s: the refused publish wrote metadata: %v", reason, err)
		}
	}
}
