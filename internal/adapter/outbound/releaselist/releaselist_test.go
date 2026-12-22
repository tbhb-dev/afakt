// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releaselist_test

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"errors"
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

// fixture is one list, served over HTTP to a client that remembers what it saw.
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

	root := metadata.Root(time.Now().Add(365 * 24 * time.Hour))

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

func TestClientFindsTheNewestReleaseAndRejectsAnOlderList(t *testing.T) {
	t.Parallel()

	list, now, older := newFixture(t), time.Now(), t.TempDir()
	check(t, list.publish(now, 1, "a"))
	list.want("dev/latest.json", `"sequence":1`)
	check(t, os.CopyFS(older, os.DirFS(list.dir)))
	check(t, list.publish(now, 2, "b"))
	list.want("dev/latest.json", `"sequence":2`)

	stamp := filepath.Join(list.dir, "metadata/timestamp.json")
	before, beforeErr := os.ReadFile(filepath.Clean(stamp))

	check(t, errors.Join(list.publish(now, 2, "b"), list.publish(now, 1, "a")))

	older1, older2 := list.publish(now, 1, "c"), list.publish(now, 2, "c")
	online := list.key
	list.key = newFixture(t).key
	otherKey := list.publish(now, 3, "a")
	after, afterErr := os.ReadFile(filepath.Clean(stamp))
	check(t, errors.Join(beforeErr, afterErr))

	if older1 == nil || older2 == nil || otherKey == nil || !bytes.Equal(before, after) {
		t.Fatal("a refused or repeated release changed the list, or another key signed it")
	}

	list.key, list.dir = online, older
	list.want("dev/latest.json", "version")
}

func TestClientRejectsAnExpiredListAndAChangedDescriptor(t *testing.T) {
	t.Parallel()

	list := newFixture(t)
	check(t, list.publish(time.Now().Add(-25*time.Hour), 1, "a"))
	list.want("dev/latest.json", "expired")
	check(t, list.publish(time.Now(), 2, "a"))

	names, err := filepath.Glob(filepath.Join(list.dir, "targets/dev/*.2.json"))
	check(t, err)

	for _, name := range names {
		check(t, os.WriteFile(name, []byte("changed"), 0o600))
	}

	list.want("dev/2.json", "mismatch")
}

func TestOldReleasesLeaveTheListExceptTheNewestTen(t *testing.T) {
	t.Parallel()

	list := newFixture(t)
	for sequence := range int64(12) {
		check(t, list.publish(time.Now().Add(-15*24*time.Hour), sequence+1, "a"))
	}

	check(t, list.publish(time.Now(), 13, "a"))
	list.want("dev/3.json", "not found")
	list.want("dev/4.json", `"sequence":4`)
}
