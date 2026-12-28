// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releaselist_test

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/config"
	"github.com/theupdateframework/go-tuf/v2/metadata/updater"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
	"go.tbhb.dev/afakt/internal/domain/release"
	"go.tbhb.dev/afakt/internal/support/testkit"
)

const (
	day        = 24 * time.Hour
	incomplete = "published list is incomplete"
	testCommit = "0123456789abcdef0123456789abcdef01234567"
)

// fixture is one list, served over HTTP to a client that remembers what it saw.
type fixture struct {
	t              *testing.T
	dir, url, seen string
	root           []byte
	rootKey, key   ed25519.PrivateKey
	left           []error // What the last publish or renewal said of old files.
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
		root: nil, rootKey: rootKey, key: online, left: nil,
	}

	list.sign(root)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		testkit.FileServer(list.dir).ServeHTTP(w, r)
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

// at signs at one moment.
func at(now time.Time) releaselist.Signer {
	return releaselist.Signer{Now: func() time.Time { return now }}
}

func (f *fixture) publish(now time.Time, sequence int64, digest string) error {
	next := release.Release{
		Version: "v0.1.0-dev", Commit: testCommit, Sequence: sequence,
		Identity: "https://example.test/release", Platforms: map[string]release.Platform{},
	}
	// One artifact holds every platform's bundle.
	address := "r.test/bundle@sha256:" + strings.Repeat("f", 64)

	for index, name := range []string{"linux_amd64", "linux_arm64", "darwin_arm64", "windows_amd64"} {
		sum := fmt.Sprintf("sha256:%s%d", strings.Repeat(digest, 63), index)
		next.Platforms[name] = release.Platform{Address: address, Digest: sum, Size: 1}
	}

	var err error

	_, f.left, err = at(now).Publish(f.dir, f.root, f.key, next)

	return err //nolint:wrapcheck // Tests read the refusal as it is.
}

func (f *fixture) renew(now time.Time) (bool, error) {
	all, left, err := at(now).Renew(f.dir, f.root, nil, f.key)
	f.left = left

	return all, err //nolint:wrapcheck // As publish does.
}

// renewed renews the list, and checks whether every role was signed.
func (f *fixture) renewed(now time.Time, every bool) {
	f.t.Helper()

	got, err := f.renew(now)
	check(f.t, err)

	if got != every {
		f.t.Fatalf("renewal signed every role: %t, want %t", got, every)
	}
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

// every is the pattern of the descriptors, beside the metadata.
const every = "targets/dev/*"

// files reads the signed files of the published list, and those that match more.
func (f *fixture) files(more ...string) map[string]string {
	f.t.Helper()

	files, dir := map[string]string{}, os.DirFS(f.dir)
	for _, pattern := range append(more, "metadata/*") {
		names, globErr := fs.Glob(dir, pattern)

		for _, path := range names {
			data, err := fs.ReadFile(dir, path)
			check(f.t, errors.Join(globErr, err))

			files[path] = string(data)
		}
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

	changed := rewrite("dev", 1, testCommit, strings.Repeat("f", 40))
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
		"changed release":   {changed, 0, 3, "Verifying targets failed"},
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

		if refused.sequence == 3 { // The others are about the release alone.
			all := list.files(every)
			_, err := list.renew(now.Add(refused.later))
			list.refused(name, err, refused.reason, all, every)
		}

		before := list.files()

		err := list.publish(now.Add(refused.later), refused.sequence, "c")
		list.refused(name, err, refused.reason, before)
	}
}

// refused checks the reason for a refusal, and that it changed no file.
func (f *fixture) refused(
	name string, err error, reason string, before map[string]string, more ...string,
) {
	f.t.Helper()

	if err == nil || !strings.Contains(err.Error(), reason) {
		f.t.Fatalf("%s: got %v, want %q", name, err, reason)
	}

	if !maps.Equal(before, f.files(more...)) {
		f.t.Fatalf("%s: the refusal changed the files", name)
	}
}

func TestRenewRefusesWhatPublishWouldReplace(t *testing.T) {
	t.Parallel()

	descriptor := func(f *fixture) {
		names, err := filepath.Glob(f.dir + "/targets/dev/*.1.json")
		check(f.t, err)

		for _, name := range names {
			check(f.t, os.WriteFile(name, []byte("changed"), 0o600))
		}
	}
	empty := func(f *fixture) { f.dir = f.t.TempDir() }

	for name, refused := range map[string]struct {
		damage func(*fixture)
		reason string
	}{
		"edited targets":     {rewrite("targets", 1, "dev/*", "any/*"), "Verifying targets failed"},
		"old targets file":   {rewrite("targets", 0, "", ""), incomplete},
		"changed descriptor": {descriptor, incomplete},
		"no list":            {empty, "no list to renew"},
	} {
		list, now := newFixture(t), time.Now()
		check(t, errors.Join(list.publish(now, 1, "a"), list.publish(now, 2, "a")))

		refused.damage(list)

		before := list.files(every)
		_, err := list.renew(now)
		list.refused(name, err, refused.reason, before, every)
	}
}

func TestRenewSignsOnlyTheTimestampAndRaisesItsVersion(t *testing.T) {
	t.Parallel()

	list, now := newFixture(t), time.Now().Truncate(time.Second)
	check(t, list.publish(now, 1, "a"))
	list.want("dev/latest.json", `"sequence":1`)

	older, before := t.TempDir(), list.files(every)
	check(t, os.CopyFS(older, os.DirFS(list.dir)))
	list.renewed(now, false)
	list.want("dev/latest.json", `"sequence":1`)

	after := list.files(every)

	delete(before, "metadata/timestamp.json")
	delete(after, "metadata/timestamp.json")

	if !maps.Equal(before, after) || list.version() != now.Unix()+1 {
		t.Fatal("want only a new timestamp, one version up:", list.version()-now.Unix())
	}

	list.leave(now.Unix()+60, "dev") // What a stopped run could have left.
	list.renewed(now, false)

	if got := list.version(); got != now.Unix()+61 {
		t.Fatal("the version didn't pass the leftover file:", got)
	}

	list.dir = older
	list.want("dev/latest.json", "bad version number error: new timestamp version")
}

func TestRenewSignsEveryRoleAtHalfLifeAndKeepsEveryRelease(t *testing.T) {
	t.Parallel()

	list, then := newFixture(t), time.Now().Add(-20*day)
	// A publish would now drop the two oldest of these releases.
	for sequence := range int64(12) {
		check(t, list.publish(then, sequence+1, "a"))
	}

	list.want("dev/latest.json", "expired")

	older, releases := t.TempDir(), list.releases()
	check(t, os.CopyFS(older, os.DirFS(list.dir)))
	key, before := list.key, list.files(every)
	list.key = newFixture(t).key
	_, err := list.renew(time.Now())
	list.refused("other key", err, "sign ", before, every)

	list.key = key
	list.renewed(time.Now(), true)
	list.want("dev/1.json", `"sequence":1`)

	if got := list.releases(); got != releases {
		t.Fatalf("got releases %s, want %s", got, releases)
	}

	list.dir = older
	list.want("dev/latest.json", "bad version number error: new timestamp version")
}

func TestRenewSignsEveryRoleWhenAnyRoleIsDue(t *testing.T) {
	t.Parallel()

	for role, half := range map[string]time.Duration{
		metadata.SNAPSHOT: 7 * day / 2, "dev": 7 * day, metadata.TARGETS: 7 * day,
	} {
		list, now := newFixture(t), time.Now().Truncate(time.Second)
		check(t, list.publish(now, 1, "a"))

		if role != metadata.SNAPSHOT { // A publish leaves the snapshot due first.
			list.expire(role, now.Add(half))
		}

		// Exactly half of the life of the role is left, and a second later less.
		due := now
		if role == metadata.SNAPSHOT {
			due = now.Add(half)
		}

		list.renewed(due, false)
		list.renewed(due.Add(time.Second), true)
	}
}

func TestRenewalsEverySixHoursKeepTheListFor13Days(t *testing.T) {
	t.Parallel()

	list, start := newFixture(t), time.Now().Add(-13*day)
	check(t, list.publish(start, 1, "a"))
	check(t, list.publish(start, 2, "a"))

	version := list.version()

	for now := start.Add(6 * time.Hour); !now.After(start.Add(13 * day)); now = now.Add(6 * time.Hour) {
		_, err := list.renew(now)
		check(t, err)

		if list.version() <= version {
			t.Fatal("the version didn't rise at", now)
		}

		version = list.version()
	}

	list.want("dev/latest.json", `"sequence":2`)
}

// newest is the path of the newest file of role.
func (f *fixture) newest(role string) string {
	f.t.Helper()

	names, err := filepath.Glob(f.dir + "/metadata/*." + role + ".json")
	if err != nil || len(names) == 0 {
		f.t.Fatal("no file of", role, err)

		return ""
	}

	return names[len(names)-1]
}

// releases is what the newest dev role records.
func (f *fixture) releases() string {
	f.t.Helper()

	dev, err := metadata.Targets().FromFile(f.newest("dev"))
	if err != nil || dev == nil {
		f.t.Fatal("no dev role:", err)

		return ""
	}

	data, err := json.Marshal(dev.Signed.Targets)
	check(f.t, err)

	return string(data)
}

// expire signs the newest dev or targets file again, with another expiry.
func (f *fixture) expire(role string, when time.Time) {
	f.t.Helper()

	name := f.newest(role)
	file, fileErr := metadata.Targets().FromFile(name)
	signer, signerErr := signature.LoadSigner(f.key, crypto.Hash(0))

	if fileErr != nil || file == nil {
		f.t.Fatal("no file of", role, fileErr)

		return
	}

	file.Signed.Expires = when.UTC()
	file.ClearSignatures()

	_, err := file.Sign(signer)
	check(f.t, errors.Join(signerErr, err, file.ToFile(name, false)))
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

func TestRootLasts400DaysAndRenewsAfterItExpires(t *testing.T) {
	t.Parallel()

	list, now := newFixture(t), time.Now().UTC().Truncate(time.Second)
	dir := t.TempDir()
	check(t, at(now.Add(-500*day)).CreateRoot(dir+"/1.root.json", list.rootKey, list.key))
	_, err := at(now).RenewRoot(dir+"/1.root.json", list.rootKey, nil)
	check(t, err)

	root, err := metadata.Root().FromFile(dir + "/2.root.json")
	if err != nil || root == nil || root.Signed.Version != 2 ||
		!root.Signed.Expires.Equal(now.Add(400*day)) {
		t.Fatal("unexpected root:", err)

		return
	}

	if at(now).CreateRoot(dir+"/shared.root.json", list.key, list.key) == nil {
		t.Fatal("made a root whose key is the online key")
	}

	// The snapshot role of this root has a second key, which a publish lacks.
	public, err := metadata.KeyFromPublicKey(list.rootKey.Public())
	check(t, errors.Join(err, root.Signed.AddKey(public, metadata.SNAPSHOT)))
	list.sign(root)
	check(t, os.WriteFile(dir+"/odd.json", list.root, 0o600))

	_, err = at(now).RenewRoot(dir+"/odd.json", list.rootKey, nil)
	if err == nil || !strings.Contains(err.Error(), "the online roles need one key") {
		t.Fatal("renewed a root that release-list can't use:", err)
	}
}

// next returns the root version after data, with a new online key, and that key.
func (f *fixture) next(data []byte) ([]byte, ed25519.PrivateKey) {
	f.t.Helper()

	dir := f.t.TempDir()
	_, online, err := ed25519.GenerateKey(nil)
	root, rootErr := os.OpenRoot(dir)
	check(f.t, errors.Join(err, rootErr))
	check(f.t, errors.Join(root.WriteFile("old.json", data, 0o600), root.Close()))

	path, err := at(time.Now()).RenewRoot(dir+"/old.json", f.rootKey, online)
	check(f.t, err)

	next, err := fs.ReadFile(os.DirFS(dir), filepath.Base(path))
	check(f.t, err)

	return next, online
}

// serve puts a root version where clients look for the one after theirs.
func (f *fixture) serve(version int, data []byte) {
	f.t.Helper()

	dir, err := os.OpenRoot(f.dir)
	check(f.t, err)

	name := fmt.Sprintf("metadata/%d.root.json", version)
	check(f.t, errors.Join(dir.WriteFile(name, data, 0o600), dir.Close()))
}

// raise signs the timestamp again, with another version.
func (f *fixture) raise(version int64) {
	f.t.Helper()

	name := filepath.Join(f.dir, "metadata/timestamp.json")
	stamp, stampErr := metadata.Timestamp().FromFile(name)
	signer, signerErr := signature.LoadSigner(f.key, crypto.Hash(0))

	if stampErr != nil || stamp == nil {
		f.t.Fatal("no timestamp:", stampErr)

		return
	}

	stamp.Signed.Version = version
	stamp.ClearSignatures()

	_, err := stamp.Sign(signer)
	check(f.t, errors.Join(signerErr, err, stamp.ToFile(name, false)))
}

func TestClientRecoversFromAFastForwardWhenTheKeyIsReplaced(t *testing.T) {
	t.Parallel()

	list, now, history := newFixture(t), time.Now(), t.TempDir()
	check(t, list.publish(now, 1, "a"))
	check(t, os.CopyFS(history, os.DirFS(list.dir)))
	// Whoever has the old key signs versions 300 days ahead of the clock.
	list.raise(now.Add(300 * day).Unix())
	check(t, list.publish(now, 1000, "b"))
	list.want("dev/latest.json", `"sequence":1000`)

	cache := t.TempDir()
	check(t, os.CopyFS(cache, os.DirFS(list.seen)))

	first := list.root
	second, online := list.next(first)
	renew := func() error {
		_, _, err := at(now).Renew(list.dir, second, first, online)

		return err //nolint:wrapcheck // Tests read the refusal as it is.
	}

	before := list.files(every)
	list.refused("forged list", renew(), "far ahead of the clock", before, every)

	list.dir = history
	// A day ahead of the clock is carried on, and a second more is not.
	list.raise(now.Truncate(time.Second).Add(day).Unix() + 1)
	list.refused("over a day", renew(), "far ahead of the clock", list.files(every), every)
	list.raise(now.Truncate(time.Second).Add(day).Unix())

	check(t, renew())
	list.serve(2, second)
	list.want("dev/latest.json", `"sequence":1,`)

	list.root, list.key = second, online
	check(t, list.publish(now, 2, "c"))

	list.root = first
	list.want("dev/latest.json", `"sequence":2,`)

	// A client that saved the newer root, beside what it cached before.
	list.root, list.seen = second, cache
	list.want("dev/latest.json", `"sequence":2,`)
}

func TestRenewTakesOnlyThePreviousRootThatTheRootKeySigned(t *testing.T) {
	t.Parallel()

	// The first root expired long ago, which doesn't matter for a previous one.
	list, now, dir := newFixture(t), time.Now(), t.TempDir()
	check(t, at(now.Add(-500*day)).CreateRoot(dir+"/1.root.json", list.rootKey, list.key))

	first, err := fs.ReadFile(os.DirFS(dir), "1.root.json")
	check(t, err)
	check(t, list.publish(now, 1, "a"))

	second, online := list.next(first)
	third, _ := list.next(second)
	other := newFixture(t)
	foreign, _ := other.next(other.root) // Version 2, of another root key.

	for name, refused := range map[string]struct {
		root, previous []byte
		key            ed25519.PrivateKey
		reason         string
	}{
		"no previous root":     {second, nil, online, "Verifying timestamp failed"},
		"two versions back":    {third, first, online, "bad version number"},
		"the root itself":      {second, second, online, "bad version number"},
		"other root key":       {foreign, first, online, "doesn't follow the previous one"},
		"broken previous root": {second, []byte("{}"), online, "verify previous root"},
		"old key signs":        {second, first, list.key, "sign "},
	} {
		before := list.files(every)
		_, _, err = at(now).Renew(list.dir, refused.root, refused.previous, refused.key)
		list.refused(name, err, refused.reason, before, every)
	}

	signed, _, err := at(now).Renew(list.dir, second, first, online)
	check(t, err)

	if !signed {
		t.Fatal("didn't sign every role")
	}

	// The list is signed again, so the previous root opens nothing.

	before := list.files(every)
	_, _, err = at(now).Renew(list.dir, second, first, online)
	list.refused("a second time", err, "Verifying timestamp failed", before, every)
}

// stay checks how many files match pattern.
func (f *fixture) stay(pattern string, want int) {
	f.t.Helper()

	names, err := fs.Glob(os.DirFS(f.dir), pattern)
	check(f.t, err)

	if len(names) != want {
		f.t.Fatalf("%s: got %d files, want %d: %v", pattern, len(names), want, names)
	}
}

func TestOnlyCurrentFilesAndThoseOfTheLastDayStay(t *testing.T) {
	t.Parallel()

	list, now := newFixture(t), time.Now().Truncate(time.Second)
	check(t, os.Mkdir(list.dir+"/metadata", 0o700))
	list.serve(1, list.root)

	// A publish every 21 hours, the last one 14 hours ago, and renewals between.
	for step := range 21 {
		then := now.Add(time.Duration(step-20) * 7 * time.Hour)
		if step%3 == 0 {
			check(t, list.publish(then, int64(step/3)+1, "a"))
		} else {
			list.renewed(then, false)
		}

		if len(list.left) != 0 || list.version() != then.Unix() {
			t.Fatal("unexpected version or files left:", list.version()-then.Unix(), list.left)
		}
	}

	// The older one was current a day ago.
	for _, age := range []time.Duration{14 * time.Hour, 35 * time.Hour} {
		list.stay(fmt.Sprintf("metadata/%d.*.json", now.Add(-age).Unix()), 3)
	}

	list.stay("metadata/*", 2*3+2) // And the root and the timestamp.
	list.stay(every, 7+2)          // Each has its own latest.json.
	list.want("dev/1.json", `"sequence":1,`)
	list.want("dev/latest.json", `"sequence":7,`)

	// The clock no longer sets the version, so the files and the timestamp do.
	list.renewed(now, false)
	check(t, list.publish(now, 8, "a"))

	if got := list.version() - now.Unix(); got != 2 {
		t.Fatal("want each version one higher after a removal, got", got)
	}
}

func TestDescriptorStaysForADayAfterItsReleaseLeavesTheList(t *testing.T) {
	t.Parallel()

	list, now := newFixture(t), time.Now()
	for sequence := range int64(11) {
		check(t, list.publish(now.Add(-15*day), sequence+1, "a"))
	}

	check(t, list.publish(now, 12, "a"))
	list.want("dev/1.json", "not found")
	list.renewed(now.Add(day), false)
	list.stay("targets/dev/*.1.json", 1)
	list.renewed(now.Add(day+time.Second), false)
	list.stay("targets/dev/*.1.json", 0)
	list.stay(every, 10+1)
}

func TestPreviousTimestampOpensItsListAfterTheNextPublish(t *testing.T) {
	t.Parallel()

	list, now := newFixture(t), time.Now()
	stamp := filepath.Join(list.dir, "metadata/timestamp.json")

	read := func() []byte {
		data, err := os.ReadFile(filepath.Clean(stamp))
		check(t, err)

		return data
	}

	check(t, list.publish(now.Add(-3*day), 1, "a"))

	// A run that stopped before it replaced the timestamp.
	first := read()

	check(t, list.publish(now.Add(-2*day), 2, "b"))
	check(t, os.WriteFile(stamp, first, 0o600))
	list.renewed(now.Add(-time.Hour), false)
	list.stay("metadata/*", 3+1)
	list.stay(every, 1+1)

	previous := read()

	check(t, list.publish(now, 3, "c"))
	list.want("dev/latest.json", `"sequence":3,`)

	// Another reader, which has only the previous timestamp.
	check(t, os.WriteFile(stamp, previous, 0o600))
	list.seen = t.TempDir()
	list.want("dev/latest.json", `"sequence":1,`)
}

func TestUnknownFilesStayAndAreReported(t *testing.T) {
	t.Parallel()

	list, now := newFixture(t), time.Now()
	check(t, list.publish(now.Add(-3*day), 1, "a"))

	signed := list.files()
	unknown := map[string]string{
		"metadata/notes.txt":       "notes",
		"metadata/5.dev.json":      "half",
		"metadata/6.snapshot.json": signed["metadata/timestamp.json"],
		// The content is of another version.
		"metadata/7.targets.json": signed["metadata/"+filepath.Base(list.newest("targets"))],
		"targets/dev/notes.txt":   "notes",
	}
	unknown["targets/dev/"+strings.Repeat("0", 64)+".1.json"] = "changed"

	for name, data := range unknown {
		check(t, os.WriteFile(filepath.Join(list.dir, name), []byte(data), 0o600))
	}

	check(t, os.Mkdir(list.dir+"/metadata/8.dev.json", 0o700))
	check(t, list.publish(now, 2, "a"))

	said := errors.Join(list.left...).Error()
	for name := range unknown {
		if !strings.Contains(said, "kept "+filepath.Join(list.dir, name)+": ") {
			t.Fatalf("no word of %s in %s", name, said)
		}

		list.stay(name, 1)
	}

	if len(list.left) != len(unknown)+1 {
		t.Fatal("unexpected warnings:", said)
	}
}

func TestFailedRemovalDoesNotFailThePublishAndIsTriedAgain(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root removes files from any folder")
	}

	list, now, saved := newFixture(t), time.Now(), t.TempDir()
	metadataDir, targets := list.dir+"/metadata", list.dir+"/targets/dev"
	check(t, list.publish(now.Add(-3*day), 1, "a"))
	check(t, os.CopyFS(saved, os.DirFS(metadataDir)))

	// This leaves the descriptors of release 2, so a publish makes no new file
	// in their folder, and one that no list names.
	check(t, list.publish(now.Add(-3*day), 2, "a"))
	check(t, errors.Join(os.RemoveAll(metadataDir), os.Rename(saved, metadataDir)))

	orphan := fmt.Sprintf("%x.9.json", sha256.Sum256([]byte("old")))
	check(t, os.WriteFile(filepath.Join(targets, orphan), []byte("old"), 0o600))
	check(t, os.Chmod(targets, 0o500))                       //nolint:gosec // A folder.
	t.Cleanup(func() { check(t, os.Chmod(targets, 0o700)) }) //nolint:gosec // A folder.
	check(t, list.publish(now, 2, "a"))

	if len(list.left) != 1 || !errors.Is(list.left[0], fs.ErrPermission) {
		t.Fatal("want one failed removal, got", list.left)
	}

	list.want("dev/latest.json", `"sequence":2,`)
	list.stay("targets/dev/"+orphan, 1)

	// Until every version can be read, no descriptor is known to be unused.
	check(t, os.Chmod(targets, 0o700)) //nolint:gosec // A folder.
	list.leave(5, "dev")

	check(t, os.Chmod(metadataDir+"/5.dev.json", 0))
	list.renewed(now, false)
	list.stay("targets/dev/"+orphan, 1)

	check(t, os.Remove(metadataDir+"/5.dev.json"))
	list.renewed(now, false)
	list.stay("targets/dev/"+orphan, 0)
}
