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
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/config"
	"github.com/theupdateframework/go-tuf/v2/metadata/updater"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
)

const day, incomplete = 24 * time.Hour, "published list is incomplete"

// fixture is one list, served over HTTP to a client that remembers what it saw.
type fixture struct {
	t              *testing.T
	dir, url, seen string
	root           []byte
	rootKey, key   ed25519.PrivateKey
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
	check(t, errors.Join(rootErr, onlineErr))

	root := metadata.Root(time.Now().Add(365 * day))

	for role, key := range map[string]ed25519.PrivateKey{
		"root": rootKey, "targets": online, "snapshot": online, "timestamp": online,
	} {
		public, err := metadata.KeyFromPublicKey(key.Public())
		check(t, errors.Join(err, root.Signed.AddKey(public, role)))
	}

	list := &fixture{
		t: t, dir: t.TempDir(), url: "", seen: t.TempDir(),
		root: nil, rootKey: rootKey, key: online,
	}

	list.sign(root)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.FileServer(http.Dir(list.dir)).ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	list.url = server.URL

	return list
}

// sign makes root, signed with the root key, the root of the list.
func (f *fixture) sign(root *metadata.Metadata[metadata.RootType]) {
	f.t.Helper()
	root.ClearSignatures()

	signer, signerErr := signature.LoadSigner(f.rootKey, crypto.Hash(0))
	check(f.t, signerErr)

	_, signErr := root.Sign(signer)
	data, dataErr := root.ToBytes(false)
	check(f.t, errors.Join(signErr, dataErr))

	f.root = data
}

func (f *fixture) publish(now time.Time, sequence int64, digest string) error {
	release := releaselist.Release{
		Version: "v0.1.0-dev", Commit: "abc1234", Sequence: sequence,
		Identity: "https://example.test/release", Platforms: map[string]releaselist.Platform{},
	}
	// One artifact holds every platform's bundle.
	address := "r.test/bundle@sha256:" + strings.Repeat("f", 64)

	for index, name := range []string{"linux_amd64", "linux_arm64", "darwin_arm64", "windows_amd64"} {
		sum := "sha256:" + strings.Repeat(digest, 63) + strconv.Itoa(index)
		release.Platforms[name] = releaselist.Platform{Address: address, Digest: sum, Size: 1}
	}

	_, err := releaselist.Publish(f.dir, f.root, f.key, release, now)

	return err //nolint:wrapcheck // Tests read the refusal as it is.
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

	list.dir = older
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

	for third, age := range map[string]time.Duration{
		`"sequence":3`: 14 * day, "not found": 14*day + time.Second,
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

// files reads the signed files of the published list.
func (f *fixture) files() map[string]string {
	f.t.Helper()

	files, dir := map[string]string{}, os.DirFS(f.dir)
	names, globErr := fs.Glob(dir, "metadata/*")

	for _, path := range names {
		data, err := fs.ReadFile(dir, path)
		check(f.t, errors.Join(globErr, err))

		files[path] = string(data)
	}

	return files
}

// rewrite puts a changed copy of one file of role over its newest one.
func rewrite(role string, from int, old, changed string) func(*fixture) {
	return func(list *fixture) {
		dir, openErr := os.OpenRoot(list.dir)
		check(list.t, openErr)

		names, err := fs.Glob(dir.FS(), "metadata/*."+role+".json")
		if err != nil || len(names) != 2 {
			list.t.Fatal("unexpected files of", role, names, err)

			return
		}

		data, err := dir.ReadFile(names[from])
		data = bytes.ReplaceAll(data, []byte(old), []byte(changed))
		check(list.t, errors.Join(err, dir.WriteFile(names[1], data, 0o600), dir.Close()))
	}
}

// repoint edits the newest file that matches pattern, so that it names the
// older version of the file called name.
func repoint(pattern, name string) func(*fixture) {
	return func(list *fixture) {
		dir, openErr := os.OpenRoot(list.dir)
		check(list.t, openErr)

		named, namedErr := fs.Glob(dir.FS(), "metadata/*."+name)
		edited, editedErr := fs.Glob(dir.FS(), "metadata/"+pattern)
		check(list.t, errors.Join(namedErr, editedErr))

		if len(named) != 2 || len(edited) == 0 {
			list.t.Fatal("unexpected files:", named, edited)

			return
		}

		older, _, _ := strings.Cut(path.Base(named[0]), ".")
		newer, _, _ := strings.Cut(path.Base(named[1]), ".")
		last, meta := edited[len(edited)-1], `"`+name+`":{"version":`

		data, err := dir.ReadFile(last)
		data = bytes.ReplaceAll(data, []byte(meta+newer), []byte(meta+older))
		check(list.t, errors.Join(err, dir.WriteFile(last, data, 0o600), dir.Close()))
	}
}

func TestPublishRefusesAndLeavesTheListAsItWas(t *testing.T) {
	t.Parallel()

	none := func(*fixture) {}
	otherKey := func(f *fixture) { f.key = newFixture(f.t).key }
	unstamp := func(f *fixture) { check(f.t, os.Remove(f.dir+"/metadata/timestamp.json")) }

	inconsistent := func(f *fixture) {
		root, err := metadata.Root().FromBytes(f.root)
		check(f.t, err)

		root.Signed.ConsistentSnapshot = false
		f.sign(root)
	}

	future := func(f *fixture) {
		name := fmt.Sprintf("%s/metadata/%d.dev.json", f.dir, time.Now().Add(2*day).Unix())
		check(f.t, os.WriteFile(name, []byte("half"), 0o600))
	}

	for name, refused := range map[string]struct {
		damage   func(*fixture)
		later    time.Duration
		sequence int64
		reason   string
	}{
		"lower sequence":    {none, 0, 1, "sequence is not higher"},
		"other digest":      {none, 0, 2, "sequence is not higher"},
		"other key":         {otherKey, 0, 3, "sign "},
		"changed release":   {rewrite("dev", 1, "abc1234", "def5678"), 0, 3, "Verifying targets failed"},
		"old dev file":      {rewrite("dev", 0, "", ""), 0, 3, incomplete},
		"old snapshot file": {rewrite("snapshot", 0, "", ""), 0, 3, incomplete},
		"edited timestamp":  {repoint("timestamp.json", "snapshot.json"), 0, 3, incomplete},
		"edited snapshot":   {repoint("*.snapshot.json", "dev.json"), 0, 3, incomplete},
		"no timestamp":      {unstamp, 0, 3, "discard it only if nothing was ever published"},
		"future file":       {future, 0, 3, "ahead of the clock"},
		"clock behind":      {none, -time.Second, 3, "clock is behind"},
		"expired root":      {none, 366 * day, 3, "root is expired"},
		"inconsistent root": {inconsistent, 0, 3, "root is expired or unsuitable"},
	} {
		list, now := newFixture(t), time.Now()
		check(t, errors.Join(list.publish(now, 1, "a"), list.publish(now, 2, "a")))

		refused.damage(list)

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
	for _, name := range []string{
		fmt.Sprintf("%d.dev.json", now.Unix()+1), "timestamp.json.tmp",
		"9223372036854775806.x", // Not a role file, so its number doesn't count.
	} {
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

// version is the version of the signed timestamp.
func (f *fixture) version() int64 {
	f.t.Helper()

	stamp, err := metadata.Timestamp().FromFile(filepath.Join(f.dir, "metadata/timestamp.json"))
	if err != nil || stamp == nil {
		f.t.Fatal("no timestamp:", err)

		return 0
	}

	return stamp.Signed.Version
}

// leave writes what a stopped run could have left among the metadata.
func (f *fixture) leave(version int64, role string) {
	f.t.Helper()

	name := fmt.Sprintf("%s/metadata/%d.%s.json", f.dir, version, role)
	check(f.t, os.WriteFile(name, []byte("half"), 0o600))
}

func TestPublishAcceptsItsOwnFilesMoreThanADayAhead(t *testing.T) {
	t.Parallel()

	list, now := newFixture(t), time.Now()
	check(t, list.publish(now, 1, "a"))
	list.leave(now.Add(day).Unix(), "dev")
	// This signs a version one second more than a day ahead.
	check(t, list.publish(now, 2, "a"))
	check(t, list.publish(now, 3, "a"))
	list.want("dev/latest.json", `"sequence":3`)
}

func TestPublishPassesLeftoverTargetsAndSnapshotFiles(t *testing.T) {
	t.Parallel()

	for _, role := range []string{"targets", "snapshot"} {
		list, now := newFixture(t), time.Now()
		check(t, list.publish(now, 1, "a"))

		left := now.Unix() + 60
		list.leave(left, role)
		check(t, list.publish(now, 2, "a"))

		if got := list.version(); got != left+1 {
			t.Fatalf("%s: got version %d, want %d", role, got, left+1)
		}
	}
}

func TestVersionRisesWhenTheClockIsSetBack(t *testing.T) {
	t.Parallel()

	list, second := newFixture(t), time.Now().Truncate(time.Second)
	// The last publish is a second behind the version, but not behind a release.
	for index, later := range []time.Duration{900 * time.Millisecond, 100 * time.Millisecond, 0} {
		check(t, list.publish(second.Add(later), int64(index)+1, "a"))

		if got, want := list.version(), second.Unix()+int64(index); got != want {
			t.Fatalf("publish %d: got version %d, want %d", index+1, got, want)
		}
	}
}

func TestPublishPutsTheTimestampInPlaceByARename(t *testing.T) {
	t.Parallel()

	list, now := newFixture(t), time.Now()
	check(t, list.publish(now, 1, "a"))

	// A second name for the temporary file shows where its content ends up.
	stamp := filepath.Join(list.dir, "metadata/timestamp.json")
	check(t, os.WriteFile(stamp+".tmp", []byte("half"), 0o600))
	check(t, os.Link(stamp+".tmp", stamp+".seen"))
	check(t, list.publish(now, 2, "a"))

	written, writtenErr := os.Stat(stamp + ".seen")
	placed, placedErr := os.Stat(stamp)
	check(t, errors.Join(writtenErr, placedErr))

	if !os.SameFile(written, placed) {
		t.Fatal("timestamp.json isn't the file that was written beside it")
	}
}
