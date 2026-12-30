// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasefeed_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktdistribtest"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releasefeed"
	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
)

// fixture is one list over HTTPS, and one host that reads it.
type fixture struct {
	*afaktdistribtest.List

	t     *testing.T
	state string
	root  []byte // The first one, built into the host.
	// The server redirects to moved, if it's set.
	address, moved string
	client         *http.Client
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

	//nolint:exhaustruct_v5 // The rest follows.
	list := &fixture{List: afaktdistribtest.NewList(t, made), t: t, state: t.TempDir()}
	list.root = list.read(list.RootFile)

	web := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if list.moved == "" {
			http.FileServer(http.Dir(list.Folder)).ServeHTTP(w, req)
		} else {
			//nolint:gosec // The test sets where to.
			http.Redirect(w, req, list.moved+req.URL.Path, http.StatusFound)
		}
	}))
	t.Cleanup(web.Close)
	list.address, list.client = web.URL, web.Client()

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

	var next release.Release

	check(f.t, json.Unmarshal(f.read("testdata/release.json"), &next))
	next.Version, next.Sequence = fmt.Sprintf("v%d", sequence), sequence
	f.Publish(f.t, next, now)
}

// want reads the newest release as a host that just started.
func (f *fixture) want(sequence int64, failure error) {
	f.t.Helper()

	reader, err := releasefeed.New(f.state, f.address, f.root, f.client)
	if err != nil || reader == nil {
		f.t.Fatal("no reader:", err)

		return
	}

	got, err := reader.Newest(f.t.Context())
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

type silent struct{}

func (silent) RoundTrip(request *http.Request) (*http.Response, error) {
	<-request.Context().Done()

	return nil, request.Context().Err()
}

func TestReaderTellsTheFailuresApart(t *testing.T) {
	t.Parallel()

	list := newFixture(t, time.Now())
	list.publish(1, time.Now().Add(-25*time.Hour))
	list.want(0, releasefeed.ErrExpired)
	list.publish(2, time.Now())
	list.want(2, nil)

	// A redirect can't take TLS away from the caller's client.
	plain := httptest.NewServer(http.FileServer(http.Dir(list.Folder)))
	t.Cleanup(plain.Close)
	list.moved = plain.URL
	list.want(0, releasefeed.ErrNetwork)
	list.moved = ""

	// A genuine timestamp, padded past its limit.
	stamp := filepath.Join(list.Folder, "metadata", "timestamp.json")
	padded := append(list.read(stamp), strings.Repeat(" ", 20<<10)...)
	check(t, os.WriteFile(stamp, padded, 0o600))
	list.want(0, releasefeed.ErrInvalid)

	check(t, os.RemoveAll(list.Folder))
	list.want(0, releasefeed.ErrNetwork)

	_, err := releasefeed.New(list.state, "http://example.test", list.root, nil)
	if err == nil {
		t.Fatal("accepted a URL without TLS")
	}

	synctest.Test(t, func(t *testing.T) {
		//nolint:exhaustruct_v5 // Defaults.
		list.t, list.client = t, &http.Client{Transport: silent{}}
		started := time.Now()

		list.want(0, releasefeed.ErrNetwork)

		if time.Since(started) != 30*time.Second {
			t.Fatal("gave up after", time.Since(started))
		}
	})
}

// broken answers each request with a redirect to a signed address, which then
// fails, or with a body that breaks off.
type broken struct{ redirect bool }

func (b broken) RoundTrip(request *http.Request) (*http.Response, error) {
	answer := httptest.NewRecorder()

	switch {
	case !b.redirect:
		answer.Body = nil
	case request.URL.Host == "storage.test":
		return nil, io.ErrClosedPipe
	default:
		answer.Header().Set("Location", "https://storage.test/path?sig=secret")
		answer.WriteHeader(http.StatusFound)

		return answer.Result(), nil
	}

	response := answer.Result()
	response.Body = io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))

	return response, nil
}

// A download that fails names its server, and nothing of a redirect's query.
func TestReaderNamesHost(t *testing.T) {
	t.Parallel()

	for redirect, want := range map[bool]string{
		false: "could not download the release list: releases.test: unexpected EOF",
		true:  `could not download the release list: Get "storage.test": `,
	} {
		client := new(http.Client)
		client.Transport = broken{redirect}
		root := newFixture(t, time.Now()).root

		reader, err := releasefeed.New(t.TempDir(), "https://releases.test/afakt", root, client)
		if reader == nil {
			t.Fatal(err)

			return
		}

		_, err = reader.Newest(t.Context())
		if err == nil || !strings.Contains(err.Error(), want) ||
			strings.Contains(err.Error(), "secret") {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}

func TestReaderRefusesAnOlderList(t *testing.T) {
	t.Parallel()

	list := newFixture(t, time.Now())
	newer := list.Folder
	list.publish(1, time.Now().Add(-time.Minute))

	older := t.TempDir()
	check(t, os.CopyFS(older, os.DirFS(list.Folder)))
	list.publish(2, time.Now())
	list.want(2, nil)

	list.Folder = older
	list.want(0, releasefeed.ErrInvalid)

	// What is left of a damaged state still counts, down to the dev role alone.
	list.damage("timestamp.json")
	list.damage("snapshot.json")
	list.want(0, releasefeed.ErrInvalid)

	list.Folder = newer
	list.want(2, nil)

	// Its roots replace the online key, renew, replace the root key and renew
	// twice. The host follows, and then refuses a newer list that the retired
	// key signed, on a server with only the first root.
	list.Folder = "testdata/replaced"
	list.root = list.read(list.Folder + "/metadata/1.root.json")
	list.want(2, nil)
	list.Folder = "testdata/retired"
	list.want(0, releasefeed.ErrInvalid)
}

// Only the newest root is current, so the host has to reach it.
func TestReaderFollowsRootsAndRecoversFromADamagedState(t *testing.T) {
	t.Parallel()

	list := newFixture(t, time.Now().Add(-401*24*time.Hour))
	for version := 2; version <= 300; version++ {
		made := time.Now().Add(time.Duration(version-300) * 10 * 24 * time.Hour)
		list.RenewRoot(t, made)
	}

	list.publish(1, time.Now())
	list.want(1, nil)

	list.damage("*.json")
	list.want(1, nil)

	for _, name := range []string{"root", "timestamp", "snapshot", "targets", "dev"} {
		path := filepath.Join(list.state, name+".json")
		check(t, errors.Join(os.RemoveAll(path), os.MkdirAll(filepath.Join(path, "in"), 0o700)))
	}

	list.want(1, nil)

	// A stored root that its own key didn't sign doesn't stop the host.
	forged := list.read("testdata/unsigned-root.json")
	check(t, os.WriteFile(filepath.Join(list.state, "root.json"), forged, 0o600))
	list.want(1, nil)

	// A server that lost the roots between doesn't take the host back.
	check(t, os.Remove(filepath.Join(list.Folder, "metadata", "2.root.json")))
	list.want(1, nil)
}

// during runs once before the first request for a snapshot.
type during struct {
	http.RoundTripper

	run func()
}

func (d *during) RoundTrip(request *http.Request) (*http.Response, error) {
	if d.run != nil && strings.HasSuffix(request.URL.Path, ".snapshot.json") {
		d.run()
		d.run = nil
	}

	return d.RoundTripper.RoundTrip(request) //nolint:wrapcheck // As a transport does.
}

func TestReaderAcceptsTheListAfterOldFilesAreRemoved(t *testing.T) {
	t.Parallel()

	list, now := newFixture(t, time.Now()), time.Now()
	for sequence := range int64(5) {
		list.publish(sequence+1, now.Add(time.Duration(sequence-5)*13*time.Hour))
	}

	// The last three publishes were 39, 26 and 13 hours ago.
	names, err := filepath.Glob(filepath.Join(list.Folder, "metadata", "*.snapshot.json"))
	check(t, err)

	if len(names) != 3 {
		t.Fatal("want the current snapshot and those of the last day, got", names)
	}

	// A publish comes between this reader's timestamp and its snapshot.
	list.client.Transport = &during{list.client.Transport, func() { list.publish(6, now) }}
	list.want(5, nil)
	list.want(6, nil)
}
