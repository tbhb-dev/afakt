// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasefeed_test

import (
	"crypto"
	"crypto/ed25519"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releasefeed"
	"go.tbhb.dev/afakt/internal/domain/release"
)

// The five files of a list, in the order in which go-tuf checks them, and the
// name that each has on the server and in the state directory.
func files() []string {
	return []string{metadata.ROOT, metadata.TIMESTAMP, metadata.SNAPSHOT, metadata.TARGETS, "dev"}
}

// slow takes 10 seconds for each request. So in a bubble, the time after a
// download isn't the time that the library compares with.
type slow struct{ http.RoundTripper }

func (s slow) RoundTrip(request *http.Request) (*http.Response, error) {
	time.Sleep(10 * time.Second)

	return s.RoundTripper.RoundTrip(request) //nolint:wrapcheck // As a transport does.
}

// epoch is when each bubble of synctest starts.
func epoch() time.Time { return time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC) }

// served is where the server has the file of role.
func (f *fixture) served(role string) string {
	f.t.Helper()

	names, err := filepath.Glob(filepath.Join(f.Folder, "metadata", "*"+role+".json"))
	if err != nil || len(names) != 1 {
		f.t.Fatal("want one file of", role, names, err)

		return ""
	}

	return names[0]
}

// resign changes a published file, and signs it again with key.
func resign[T metadata.Roles](t *testing.T, path string, key ed25519.PrivateKey, change func(*T)) {
	t.Helper()

	file, err := new(metadata.Metadata[T]).FromFile(path)
	if err != nil || file == nil {
		t.Fatal("no file:", err)

		return
	}

	change(&file.Signed)
	file.ClearSignatures()

	signer, err := signature.LoadSigner(key, crypto.Hash(0))
	check(t, err)
	_, err = file.Sign(signer)
	check(t, errors.Join(err, file.ToFile(path, false)))
}

// expire signs the list again, with the files of expired out of date before
// epoch, and each file with a date of its own.
func (f *fixture) expire(expired []bool) []time.Time {
	f.t.Helper()

	until := make([]time.Time, len(expired))
	for index, old := range expired {
		until[index] = epoch().Add(time.Duration(index+1) * 24 * time.Hour)
		if old {
			until[index] = epoch().Add(-time.Duration(index+1) * time.Hour)
		}
	}

	resign(f.t, f.served("root"), f.RootKey, func(s *metadata.RootType) { s.Expires = until[0] })
	f.root = f.read(f.RootFile)
	resign(f.t, f.served("timestamp"), f.Key,
		func(s *metadata.TimestampType) { s.Expires = until[1] })
	resign(f.t, f.served("snapshot"), f.Key,
		func(s *metadata.SnapshotType) { s.Expires = until[2] })
	resign(f.t, f.served("targets"), f.Key, func(s *metadata.TargetsType) { s.Expires = until[3] })
	resign(f.t, f.served("dev"), f.Key, func(s *metadata.TargetsType) { s.Expires = until[4] })

	return until
}

// stored is where the host has the file of role.
func (f *fixture) stored(role string) string { return filepath.Join(f.state, role+".json") }

// cache gives the host a state directory, empty or with the server's files, as
// it has them when they have expired since it downloaded them.
func (f *fixture) cache(cached bool) {
	f.t.Helper()

	f.state = f.t.TempDir()

	for _, role := range files() {
		if cached {
			check(f.t, os.WriteFile(f.stored(role), f.read(f.served(role)), 0o600))
		}
	}
}

// late reads the newest release at epoch.
func (f *fixture) late() (release.Release, error) {
	f.t.Helper()

	var (
		got release.Release
		err error
	)

	synctest.Test(f.t, func(t *testing.T) {
		//nolint:exhaustruct_v5 // Defaults.
		client := &http.Client{Transport: slow{http.NewFileTransport(http.Dir(f.Folder))}}

		reader, newErr := releasefeed.New(f.state, f.address, f.root, client)
		check(t, newErr)

		got, err = reader.Newest(t.Context())
	})

	return got, err //nolint:wrapcheck // The test compares the whole error.
}

// message is the whole error for a list with these expired files.
func message(expired []bool, until []time.Time) string {
	first := slices.Index(expired, true)
	library := []string{
		"final root.json", "timestamp.json", "snapshot.json", "new targets", "new dev",
	}
	valid := ""

	if first < 3 {
		valid = "valid until " + until[first].Format(time.RFC3339) + ", "
	}

	return "the release list has expired (" + valid + "computer clock 2000-01-01T00:00:00Z; " +
		"check the clock or wait for a renewed list): expired metadata error: " +
		library[first] + " is expired"
}

type failer interface {
	Helper()
	Fatalf(format string, args ...any)
}

// refused reads a list with these expired files, and checks what comes back.
func (f *fixture) refused(test failer, expired []bool, cached bool) {
	test.Helper()

	until := f.expire(expired)
	f.cache(cached)
	got, err := f.late()

	if !slices.Contains(expired, true) {
		if err != nil || got.Sequence != 1 {
			test.Fatalf("got release %d and %v from a current list", got.Sequence, err)
		}

		return
	}

	var library *metadata.ErrExpiredMetadata

	if got.Sequence != 0 || !errors.Is(err, releasefeed.ErrExpired) || !errors.As(err, &library) ||
		err.Error() != message(expired, until) {
		test.Fatalf("got release %d and %q, want %q",
			got.Sequence, err, message(expired, until))
	}
}

func TestReaderShowsBothTimesOfAnExpiredList(t *testing.T) {
	t.Parallel()

	list := newFixture(t, time.Now())
	list.publish(1, time.Now())

	for index := range files() {
		alone := make([]bool, len(files()))
		alone[index] = true

		list.refused(t, alone, false)
		list.refused(t, alone, true)
	}

	rapid.Check(t, func(run *rapid.T) {
		list.refused(run,
			rapid.SliceOfN(rapid.Bool(), len(files()), len(files())).Draw(run, "expired"),
			rapid.Bool().Draw(run, "cached"))
	})
}

// forge gives a file another date, and keeps its old signature.
func (f *fixture) forge(path string) {
	f.t.Helper()

	date := regexp.MustCompile(`"expires":"[^"]*"`)
	forged := date.ReplaceAll(f.read(path), []byte(`"expires":"1999-02-03T04:05:06Z"`))
	check(f.t, os.WriteFile(path, forged, 0o600))
}

func TestReaderShowsNoDateThatNobodySigned(t *testing.T) {
	t.Parallel()

	list := newFixture(t, time.Now())
	list.publish(1, time.Now())

	for first, role := range files()[:3] {
		expired := make([]bool, len(files()))
		for index := first; index < len(expired); index++ {
			expired[index] = true
		}

		// The host's own copy is wrong, and the server's is right.
		until := list.expire(expired)
		list.cache(true)
		list.forge(list.stored(role))

		_, err := list.late()
		if err == nil || err.Error() != message(expired, until) {
			t.Fatalf("cached %s: got %v", role, err)
		}

		// The server's is wrong.
		list.cache(false)
		list.forge(list.served(role))
		list.root = list.read(list.RootFile)

		_, err = list.late()
		if !errors.Is(err, releasefeed.ErrInvalid) || strings.Contains(err.Error(), "1999-02-03") {
			t.Fatalf("served %s: got %v", role, err)
		}
	}
}

func TestReaderRefusesAListWithoutARelease(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		change func(*metadata.TargetsType)
		want   string
	}{
		"no entry": {
			func(dev *metadata.TargetsType) { dev.Targets = map[string]*metadata.TargetFiles{} },
			"no list of releases\ntarget dev/latest.json not found",
		},
		"entries without a release": {
			func(dev *metadata.TargetsType) {
				for _, file := range dev.Targets {
					file.Custom = nil
				}
			},
			"no list of releases",
		},
	} {
		list := newFixture(t, time.Now())
		list.publish(1, time.Now())
		resign(t, list.served("dev"), list.Key, test.change)

		reader, err := releasefeed.New(list.state, list.address, list.root, list.client)
		if err != nil || reader == nil {
			t.Fatal("no reader:", err)

			return
		}

		got, err := reader.Newest(t.Context())
		if got.Sequence != 0 || !errors.Is(err, releasefeed.ErrInvalid) ||
			err.Error() != "the release list or its signatures are wrong: "+test.want {
			t.Errorf("%s: got release %d and %q", name, got.Sequence, err)
		}
	}
}
