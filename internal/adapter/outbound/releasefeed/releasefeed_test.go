// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasefeed_test

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releasefeed"
	"go.tbhb.dev/afakt/internal/adapter/outbound/releaselist"
)

// fixture is one list over HTTPS, and one host that reads it.
type fixture struct {
	t                 *testing.T
	dir, state        string
	root              []byte // The first one, built into the host.
	rootKey, key      ed25519.PrivateKey
	rootFile, address string
	client            *http.Client
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// newFixture makes a list whose first root file was made at made.
func newFixture(t *testing.T, made time.Time) *fixture {
	t.Helper()

	_, rootKey, rootErr := ed25519.GenerateKey(nil)
	_, key, keyErr := ed25519.GenerateKey(nil)
	list := &fixture{
		t: t, dir: t.TempDir(), state: t.TempDir(), root: nil, rootKey: rootKey, key: key,
		rootFile: "", address: "", client: nil,
	}
	list.rootFile = filepath.Join(list.dir, "metadata", "1.root.json")
	check(t, errors.Join(rootErr, keyErr, os.MkdirAll(filepath.Dir(list.rootFile), 0o700)))
	check(t, releaselist.CreateRoot(list.rootFile, list.rootKey, list.key, made))
	list.root = list.read(list.rootFile)

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.FileServer(http.Dir(list.dir)).ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	list.address, list.client = server.URL, server.Client()

	return list
}

func (f *fixture) read(path string) []byte {
	f.t.Helper()

	data, err := os.ReadFile(filepath.Clean(path))
	check(f.t, err)

	return data
}

func (f *fixture) publish(sequence int64, now time.Time) {
	f.t.Helper()

	release := releaselist.Release{
		Version: fmt.Sprintf("v%d", sequence), Commit: "abc1234", Sequence: sequence,
		Identity: "i", Platforms: map[string]releaselist.Platform{},
	}
	for _, name := range []string{"linux_amd64", "linux_arm64", "darwin_arm64", "windows_amd64"} {
		release.Platforms[name] = releaselist.Platform{
			Address: "r.test/bundle@sha256:" + strings.Repeat("f", 64),
			Digest:  "sha256:" + strings.Repeat("a", 64), Size: 1,
		}
	}

	_, err := releaselist.Publish(f.dir, f.read(f.rootFile), f.key, release, now)
	check(f.t, err)
}

// keep copies the list as it is now.
func (f *fixture) keep() string {
	f.t.Helper()

	copied := f.t.TempDir()
	check(f.t, os.CopyFS(copied, os.DirFS(f.dir)))

	return copied
}

// want reads version, or the newest release, as a host that just started.
func (f *fixture) want(version string, sequence int64, failure error) {
	f.t.Helper()

	reader, err := releasefeed.New(f.state, f.address, f.root, f.client)
	if err != nil || reader == nil {
		f.t.Fatal("no reader:", err)

		return
	}

	got, err := reader.Newest(f.t.Context())
	if version != "" {
		got, err = reader.Find(f.t.Context(), version)
	}

	if !errors.Is(err, failure) || got.Sequence != sequence {
		f.t.Fatalf("got release %d and %v, want %d and %v", got.Sequence, err, sequence, failure)
	}
}

// damage cuts the host's files that match short.
func (f *fixture) damage(pattern string) {
	f.t.Helper()

	names, err := filepath.Glob(filepath.Join(f.state, pattern))
	check(f.t, err)

	for _, name := range names {
		check(f.t, os.Truncate(name, 20))
	}
}

func TestReaderTellsTheFailuresApart(t *testing.T) {
	t.Parallel()

	list := newFixture(t, time.Now())
	list.publish(1, time.Now().Add(-25*time.Hour))
	list.want("", 0, releasefeed.ErrExpired)
	list.publish(2, time.Now())
	list.want("", 2, nil)
	list.want("v1", 1, nil)
	list.want("v9", 0, releasefeed.ErrNotFound)

	// A genuine timestamp, padded past its limit.
	stamp := filepath.Join(list.dir, "metadata", "timestamp.json")
	padded := append(list.read(stamp), strings.Repeat(" ", 20<<10)...)
	check(t, os.WriteFile(stamp, padded, 0o600))
	list.want("", 0, releasefeed.ErrInvalid)

	check(t, os.RemoveAll(list.dir))
	list.want("", 0, releasefeed.ErrNetwork)

	_, err := releasefeed.New(list.state, "http://example.test", list.root, nil)
	if err == nil {
		t.Fatal("accepted a URL without TLS")
	}
}

func TestReaderRefusesAnOlderList(t *testing.T) {
	t.Parallel()

	list := newFixture(t, time.Now())
	list.publish(1, time.Now().Add(-time.Minute))
	older := list.keep()
	list.publish(2, time.Now())
	newer := list.keep()
	list.want("", 2, nil)

	list.dir = older
	list.want("", 0, releasefeed.ErrInvalid)

	// What is left of a damaged state still counts, down to the dev role alone.
	list.damage("timestamp.json")
	list.damage("snapshot.json")
	list.want("", 0, releasefeed.ErrInvalid)

	list.dir = newer
	list.want("", 2, nil)
}

// Only the newest root is current, so the host has to reach it.
func TestReaderFollowsRootsAndRecoversFromADamagedState(t *testing.T) {
	t.Parallel()

	list := newFixture(t, time.Now().Add(-401*24*time.Hour))
	for version := 2; version <= 300; version++ {
		made := time.Now().Add(time.Duration(version-300) * 10 * 24 * time.Hour)
		check(t, releaselist.RenewRoot(list.rootFile, list.rootKey, made))
		list.rootFile = fmt.Sprintf("%s/%d.root.json", filepath.Dir(list.rootFile), version)
	}

	list.publish(1, time.Now())
	list.want("", 1, nil)

	list.damage("*.json")
	list.want("", 1, nil)

	for _, name := range []string{"root", "timestamp", "snapshot", "targets", "dev"} {
		path := filepath.Join(list.state, name+".json")
		check(t, errors.Join(os.RemoveAll(path), os.MkdirAll(filepath.Join(path, "in"), 0o700)))
	}

	list.want("", 1, nil)

	// A server that lost the roots between doesn't take the host back.
	check(t, os.Remove(filepath.Join(list.dir, "metadata", "2.root.json")))
	list.want("", 1, nil)
}

type silent struct{}

func (silent) RoundTrip(request *http.Request) (*http.Response, error) {
	<-request.Context().Done()

	return nil, request.Context().Err() //nolint:wrapcheck // As a transport does.
}

func TestReaderGivesUpOnASilentServer(t *testing.T) {
	t.Parallel()

	list := newFixture(t, time.Now())

	synctest.Test(t, func(t *testing.T) {
		client := &http.Client{Transport: silent{}, CheckRedirect: nil, Jar: nil, Timeout: 0}
		reader, err := releasefeed.New(list.state, list.address, list.root, client)

		if err != nil || reader == nil {
			t.Fatal("no reader:", err)

			return
		}

		started := time.Now()

		_, err = reader.Newest(t.Context())
		if !errors.Is(err, releasefeed.ErrNetwork) || time.Since(started) != 30*time.Second {
			t.Fatalf("got %v after %s", err, time.Since(started))
		}
	})
}
