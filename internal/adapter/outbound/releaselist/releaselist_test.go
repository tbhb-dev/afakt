// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releaselist_test

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"errors"
	"fmt"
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

func TestClientFindsTheNewestReleaseAndRejectsAnOlderList(t *testing.T) {
	t.Parallel()

	list, now, older := newFixture(t), time.Now(), t.TempDir()
	check(t, list.publish(now, 1, "a"))
	list.want("dev/latest.json", `"sequence":1`)
	check(t, os.CopyFS(older, os.DirFS(list.dir)))
	check(t, list.publish(now, 2, "b"))
	list.want("dev/latest.json", `"sequence":2`)

	before := list.files()

	check(t, errors.Join(list.publish(now, 2, "b"), list.publish(now, 1, "a")))

	if !maps.Equal(before, list.files()) {
		t.Fatal("a repeated release changed the list")
	}

	online, stamp := list.key, "metadata/timestamp.json"
	list.key = newFixture(t).key

	if list.publish(now, 3, "a") == nil || list.files()[stamp] != before[stamp] {
		t.Fatal("another key signed the list")
	}

	list.key, list.dir = online, older
	list.want("dev/latest.json", "bad version number error: new timestamp version")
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

func TestOldReleasesLeaveTheListAfterFourteenDaysExceptTheNewestTen(t *testing.T) {
	t.Parallel()

	for age, third := range map[time.Duration]string{
		14 * day: `"sequence":3`, 14*day + time.Second: "not found",
	} {
		list, now := newFixture(t), time.Now()
		for sequence := range int64(12) {
			check(t, list.publish(now.Add(-age), sequence+1, "a"))
		}

		check(t, list.publish(now, 13, "a"))
		list.want("dev/3.json", third)
		list.want("dev/4.json", `"sequence":4`)
	}
}

// files reads everything in the published directory.
func (f *fixture) files() map[string]string {
	f.t.Helper()

	files, dir := map[string]string{}, os.DirFS(f.dir)
	check(f.t, fs.WalkDir(dir, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		data, err := fs.ReadFile(dir, path)
		files[path] = string(data)

		return err
	}))

	return files
}

// rewrite puts a changed copy of one file of role over its newest one.
func rewrite(role string, from int, old, changed string) func(*fixture) {
	return func(f *fixture) {
		names, err := filepath.Glob(filepath.Join(f.dir, "metadata/*."+role+".json"))
		if err != nil || len(names) != 2 {
			f.t.Fatal("unexpected files of", role, names, err)

			return
		}

		data, err := os.ReadFile(filepath.Clean(names[from]))
		data = bytes.ReplaceAll(data, []byte(old), []byte(changed))
		check(f.t, errors.Join(err, os.WriteFile(names[1], data, 0o600)))
	}
}

func TestPublishRefusesAndLeavesTheListAsItWas(t *testing.T) {
	t.Parallel()

	unstamp := func(f *fixture) {
		check(f.t, os.Remove(filepath.Join(f.dir, "metadata/timestamp.json")))
	}

	for name, refused := range map[string]struct {
		damage   func(*fixture)
		later    time.Duration
		sequence int64
		reason   string
	}{
		"lower sequence":    {nil, 0, 1, "sequence is not higher"},
		"other digest":      {nil, 0, 2, "sequence is not higher"},
		"changed release":   {rewrite("dev", 1, "abc1234", "def5678"), 0, 3, "Verifying targets failed"},
		"old dev file":      {rewrite("dev", 0, "", ""), 0, 3, "published list is incomplete"},
		"old snapshot file": {rewrite("snapshot", 0, "", ""), 0, 3, "published list is incomplete"},
		"no timestamp":      {unstamp, 0, 3, "published list is incomplete"},
		"clock behind":      {nil, -time.Second, 3, "clock is behind"},
		"expired root":      {nil, 366 * day, 3, "root is expired"},
	} {
		list, now := newFixture(t), time.Now()
		check(t, errors.Join(list.publish(now, 1, "a"), list.publish(now, 2, "a")))

		if refused.damage != nil {
			refused.damage(list)
		}

		before := list.files()

		err := list.publish(now.Add(refused.later), refused.sequence, "c")
		if err == nil || !strings.Contains(err.Error(), refused.reason) {
			t.Fatalf("%s: got %v, want %q", name, err, refused.reason)
		}

		if !maps.Equal(before, list.files()) {
			t.Fatalf("%s: the refused publish changed the files", name)
		}
	}
}

func TestPublishPassesWhatAStoppedRunLeft(t *testing.T) {
	t.Parallel()

	list, now := newFixture(t), time.Now()
	check(t, list.publish(now, 1, "a"))

	folder := filepath.Join(list.dir, "metadata")
	for _, name := range []string{fmt.Sprintf("%d.dev.json", now.Unix()+1), "timestamp.json.tmp"} {
		check(t, os.WriteFile(filepath.Join(folder, name), []byte("half"), 0o600))
	}

	// A second name for the old timestamp shows whether it is written in place.
	stamp := filepath.Join(folder, "timestamp.json")
	check(t, os.Link(stamp, stamp+".old"))
	before := list.files()["metadata/timestamp.json"]

	check(t, list.publish(now, 2, "a"))
	list.want("dev/latest.json", `"sequence":2`)

	if list.files()["metadata/timestamp.json.old"] != before {
		t.Fatal("the publish wrote into the old timestamp instead of replacing it")
	}
}
