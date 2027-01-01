// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package storetest is the contract of the module's store, which SQLite and PostgreSQL
// both have to keep.
package storetest

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// Open opens one new database through two pools, as two servers would, with the
// migrations of the module.
type Open func(t testing.TB) (first, second *database.DB)

// Run checks the store on the databases that open makes. The sequences go through the use
// cases, which sign with pki.
func Run(t *testing.T, open Open, pki app.PKI) {
	t.Helper()

	for name, check := range map[string]func(*testing.T, world){
		"keeps one authority":            checkAuthority,
		"keeps one of many at once":      checkAuthoritiesAtOnce,
		"lets two servers start at once": checkTwoServers,
		"lists certificates":             checkCertificates,
		"keeps token keys":               checkTokenKeys,
		"agrees with a model":            checkModel,
		"keeps af tokens":                checkAFTokens,
		"keeps af sign-ins":              checkAFSignIns,
		"uses an af token once":          checkAFTokenOnce,
		"keeps a used af token used":     checkAFTokenStaysUsed,
		"signs af in as a model does":    checkAFLogins,
		"signs af in once per token":     checkAFLoginOnce,
		"makes an af deletion wait":      checkAFDeletionWaits,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			first, second := open(t)
			handles := [serverCount]*database.Handle{first.For("identity"), second.For("identity")}
			check(t, world{
				first: store.New(handles[0]), second: store.New(handles[1]), handles: handles,
				pki: pki, keys: &serverKeys{mutex: sync.Mutex{}, items: map[string][]byte{}},
			})
		})
	}
}

// world is what one check has: the records of two servers over one database, and the one
// store of their keys.
type world struct {
	first, second *store.Store
	handles       [serverCount]*database.Handle // Of first and second.
	pki           app.PKI
	keys          *serverKeys
}

const serverCount = 2 // Servers over one database.

func noon() time.Time { return time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC) }

func checkAuthority(t *testing.T, checked world) {
	t.Helper()

	ctx := t.Context()

	_, err := checked.first.ReadAuthority(ctx)
	if !errors.Is(err, identity.ErrNoAuthority) {
		t.Fatalf("a new database: %v", err)
	}

	want := identity.Authority{
		TrustDomain: "prod.example.com", Certificate: []byte{0x30, 0, 0xff}, Sequence: 1,
	}

	err = checked.first.InsertAuthority(ctx, want, noon())
	if err != nil {
		t.Fatal(err)
	}

	err = checked.second.InsertAuthority(ctx, identity.Authority{
		TrustDomain: "other.example.com", Certificate: []byte{1}, Sequence: serverCount,
	}, noon())
	if !errors.Is(err, identity.ErrAuthorityExists) {
		t.Errorf("a second authority: %v", err)
	}

	got, err := checked.second.ReadAuthority(ctx)
	if err != nil || got.TrustDomain != want.TrustDomain || got.Sequence != 1 ||
		string(got.Certificate) != string(want.Certificate) {
		t.Errorf("ReadAuthority() = %+v, %v", got, err)
	}
}

func checkAuthoritiesAtOnce(t *testing.T, checked world) {
	t.Helper()

	const attempts = 16

	done := make(chan error)
	servers := [serverCount]*store.Store{checked.first, checked.second}

	for index := range attempts {
		go func() {
			done <- servers[index%serverCount].InsertAuthority(t.Context(), identity.Authority{
				TrustDomain: "prod.example.com", Certificate: []byte(strconv.Itoa(index)), Sequence: 1,
			}, noon())
		}()
	}

	won := 0

	for range attempts {
		err := <-done

		switch {
		case err == nil:
			won++
		case !errors.Is(err, identity.ErrAuthorityExists):
			t.Error(err)
		}
	}

	if won != 1 {
		t.Errorf("%d inserts won", won)
	}
}

// Two servers that both think that they hold the lock end with one authority, whose key
// each of them can use.
func checkTwoServers(t *testing.T, checked world) {
	t.Helper()

	now := noon()
	servers := []*app.Issuer{
		checked.issuer(checked.first, &now), checked.issuer(checked.second, &now),
	}
	done := make(chan error)

	for _, server := range servers {
		go func() { done <- server.Start(t.Context()) }()
	}

	for range servers {
		err := <-done
		if err != nil && !errors.Is(err, identity.ErrAuthorityExists) {
			t.Error(err)
		}
	}

	// The next start of each has the one authority.
	certificates := make([]string, 0, len(servers))

	for _, server := range servers {
		err := server.Start(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		certificates = append(certificates, authorityOf(t, server))
	}

	// Beside the authority's key, the store has the one that signs tokens.
	if len(slices.Compact(certificates)) != 1 || len(checked.keys.items) != serverCount {
		t.Errorf("two authorities, or %d keys", len(checked.keys.items))
	}
}

// The rows of the token keys come back the newest first, whatever the order of writing.
func checkTokenKeys(t *testing.T, checked world) {
	t.Helper()

	ctx := t.Context()

	keys, err := checked.first.ReadTokenKeys(ctx)
	if err != nil || len(keys) != 0 {
		t.Fatalf("a new database: %+v, %v", keys, err)
	}

	older := identity.TokenKey{ID: "older", PublicKey: []byte{0x30, 0, 0xff}, MadeAt: noon()}
	newer := identity.TokenKey{
		ID: "newer", PublicKey: []byte{1}, MadeAt: noon().Add(time.Microsecond),
	}

	for _, key := range []identity.TokenKey{newer, older} {
		err = checked.first.InsertTokenKey(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
	}

	err = checked.second.InsertTokenKey(ctx, older)
	if err == nil {
		t.Error("two rows of one key ID")
	}

	checkRows(t, checked.second, newer, older)

	for range 2 { // Deleting a row that's gone is no error.
		err = checked.second.DeleteTokenKey(ctx, newer.ID)
		if err != nil {
			t.Error(err)
		}
	}

	checkRows(t, checked.first, older)
}

func checkRows(t *testing.T, records *store.Store, want ...identity.TokenKey) {
	t.Helper()

	got, err := records.ReadTokenKeys(t.Context())
	same := func(a, b identity.TokenKey) bool {
		return a.ID == b.ID && slices.Equal(a.PublicKey, b.PublicKey) && a.MadeAt.Equal(b.MadeAt)
	}

	if err != nil || !slices.EqualFunc(got, want, same) {
		t.Errorf("ReadTokenKeys() = %+v, %v, want %+v", got, err, want)
	}
}

// listing is the list of one database, written by one server and read by another.
type listing struct {
	t       *testing.T
	checked world
}

func entry(serial, subject string, until time.Duration) identity.ListedCertificate {
	return identity.ListedCertificate{
		SubjectID: subject, Serial: serial, KeySHA256: keyHash, ValidUntil: noon().Add(until),
	}
}

// add lists a certificate at a time after noon.
func (l listing) add(made identity.ListedCertificate, after time.Duration) {
	l.t.Helper()

	err := l.checked.first.ListCertificate(l.t.Context(), made, noon().Add(after))
	if err != nil {
		l.t.Fatal(err)
	}
}

// has checks which serial numbers are listed, and which aren't.
func (l listing) has(listed bool, serials ...string) {
	l.t.Helper()

	for _, serial := range serials {
		got, err := l.checked.second.ReadCertificate(l.t.Context(), serial)

		switch {
		case listed && (err != nil || got.Serial != serial || got.KeySHA256 != keyHash):
			l.t.Errorf("certificate %s: %+v, %v", serial, got, err)
		case !listed && !errors.Is(err, identity.ErrCertificateUnknown):
			l.t.Errorf("certificate %s is still listed: %v", serial, err)
		}
	}
}

func checkCertificates(t *testing.T, checked world) {
	t.Helper()

	ctx := t.Context()
	list := listing{t, checked}

	list.has(false, "a1")
	list.add(entry("a1", "worker/a", time.Hour), 0)
	list.add(entry("b1", "worker/b", longer), 0)
	list.add(entry("af1", "af/a", longer), 0)

	got, err := checked.second.ReadCertificate(ctx, "a1")
	if err != nil || got.SubjectID != "worker/a" || !got.ValidUntil.Equal(noon().Add(time.Hour)) {
		t.Errorf("ReadCertificate() = %+v, %v", got, err)
	}

	err = checked.first.ListCertificate(ctx, entry("a1", "worker/b", time.Hour), noon())
	if err == nil {
		t.Error("two entries of one serial number")
	}

	// At its end, a certificate still counts. After it, the next issue deletes its entry.
	list.add(entry("a2", "worker/a", longer), time.Hour)
	list.has(true, "a1")
	list.add(entry("a3", "worker/a", longer), time.Hour+time.Microsecond)
	list.has(false, "a1")
	list.has(true, "b1", "af1", "a2", "a3")

	err = checked.first.DeleteSubjectCertificates(ctx, "worker/a")
	if err != nil {
		t.Fatal(err)
	}

	list.has(false, "a2", "a3")
	list.has(true, "b1", "af1")
}

const (
	// keyHash has the length of a SHA-256 in hexadecimal.
	keyHash = "0000000000000000000000000000000000000000000000000000000000000000"
	longer  = 3 * time.Hour
)

func (checked world) issuer(records app.Records, now *time.Time) *app.Issuer {
	return app.New(app.Deps{
		Records: records, Keys: checked.keys, PKI: checked.pki, Lock: held{},
		DeploymentID: func(context.Context) (string, error) {
			return "deployment_01kd2y8m3zf5s9q7v4x6n0t1ab", nil
		},
		TrustDomain: "",
		Now:         func() time.Time { return *now },
		Log:         slog.New(slog.DiscardHandler),
	})
}

func authorityOf(tb testing.TB, issuer *app.Issuer) string {
	tb.Helper()

	bundle, err := issuer.Bundle()
	if err != nil || len(bundle.Authorities) != 1 {
		tb.Fatal("no authority:", err)

		return "" // For the nil analyzer.
	}

	return string(bundle.Authorities[0].Raw)
}
