// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

const otherDomain = "other.example.com"

func TestFirstStartMakesTheAuthority(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.start(t)
	certificate := server.authority(t)

	checkAuthorityCertificate(t, certificate)

	bundle, err := issuer.Bundle()
	if err != nil || bundle.TrustDomain != trustDomain || bundle.Sequence != 1 ||
		len(bundle.Authorities) != 1 || !bundle.Authorities[0].Equal(certificate) {
		t.Errorf("Bundle() = %+v, %v", bundle, err)
	}
}

func checkAuthorityCertificate(t *testing.T, certificate *x509.Certificate) {
	t.Helper()

	public, ok := certificate.PublicKey.(*ecdsa.PublicKey)
	if !ok || public.Curve != elliptic.P256() {
		t.Error("the authority's key isn't ECDSA with P-256")
	}

	if !certificate.NotBefore.Equal(noon().Add(-24*time.Hour)) ||
		!certificate.NotAfter.Equal(noon().AddDate(10, 0, 0)) {
		t.Errorf("valid from %v to %v", certificate.NotBefore, certificate.NotAfter)
	}

	checkAuthorityRights(t, certificate)
}

func checkAuthorityRights(t *testing.T, certificate *x509.Certificate) {
	t.Helper()

	if !certificate.IsCA || !certificate.BasicConstraintsValid || certificate.MaxPathLen != 0 ||
		!certificate.MaxPathLenZero {
		t.Errorf("the authority's certificate: path length %d", certificate.MaxPathLen)
	}

	if certificate.KeyUsage != x509.KeyUsageCertSign || len(certificate.ExtKeyUsage) != 0 ||
		!slices.Equal(uris(certificate), []string{"spiffe://" + trustDomain}) {
		t.Errorf("usage %d, names %q", certificate.KeyUsage, uris(certificate))
	}
}

// The key is in the store and not in the database, and a restart keeps the authority and
// writes nothing.
func TestRestartKeepsTheAuthority(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	server.start(t)
	certificate := server.authority(t)
	key := server.keys.value(t)
	block := decode(t, key)

	for _, row := range databaseFiles(t, server.path, certificate.Raw) {
		if contains(row, key, block.Bytes) {
			t.Error("the database has the authority's key")
		}
	}

	// A restart keeps it, and writes nothing.
	server.advance(48 * time.Hour)
	server.domain = "" // Empty means whatever the database has.

	again, err := server.start(t).Bundle()
	if err != nil || !again.Authorities[0].Equal(certificate) || again.TrustDomain != trustDomain {
		t.Errorf("after a restart: %v", err)
	}

	if server.keys.writes != 1 {
		t.Errorf("%d writes of the key", server.keys.writes)
	}
}

func TestTrustDomain(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	server.domain = ""

	bundle, err := server.start(t).Bundle()
	if err != nil || bundle.TrustDomain != "01kd2y8m3zf5s9q7v4x6n0t1ab.afakt.internal" {
		t.Fatalf("a deployment without a configured name: %q, %v", bundle.TrustDomain, err)
	}

	server.domain = bundle.TrustDomain
	server.start(t)

	server.domain = otherDomain
	err = server.issuer().Start(t.Context())

	mismatch, ok := errors.AsType[identity.TrustDomainError](err)
	if !ok || !errors.Is(err, identity.ErrTrustDomain) ||
		mismatch.Configured != otherDomain || mismatch.Kept != bundle.TrustDomain ||
		!strings.Contains(fmt.Sprint(err), otherDomain) ||
		!strings.Contains(fmt.Sprint(err), bundle.TrustDomain) {
		t.Errorf("another name later: %v", err)
	}
}

func TestBeforeStart(t *testing.T) {
	t.Parallel()

	issuer := newServer(t).issuer()

	var (
		asked secrets.Bytes
		token identity.WorkloadToken
	)

	_, bundle := issuer.Bundle()
	_, keys := issuer.TokenKeys(t.Context())
	_, server := issuer.ServerCertificate(t.Context())
	_, workerErr := issuer.WorkerCertificate(t.Context(), worker, asked)
	_, afErr := issuer.AFCertificate(t.Context(), worker, asked)
	_, workloadErr := issuer.WorkloadCertificate(t.Context(), workload, asked)
	_, join := issuer.JoinToken(t.Context(), "t")
	_, afToken := issuer.AFToken(t.Context(), "t")
	_, tokenErr := issuer.WorkloadToken(t.Context(), token)

	for index, err := range []error{
		bundle, keys, server, workerErr, afErr, workloadErr, join, afToken, tokenErr,
	} {
		if !errors.Is(err, identity.ErrNotStarted) {
			t.Errorf("call %d before Start: %v", index, err)
		}
	}
}

// failure is a way for a server's authority to be out of reach.
type failure struct {
	name    string
	destroy func(t *testing.T, s *server)
	want    error
}

func failures() []failure {
	store := func(err error) func(*testing.T, *server) {
		return func(_ *testing.T, s *server) { s.keys.Fail(err) }
	}
	value := func(value func(*testing.T) []byte) func(*testing.T, *server) {
		return func(t *testing.T, s *server) {
			t.Helper()
			s.keys.replace(t, value(t))
		}
	}

	return []failure{
		{"locked", store(secrets.ErrSecretStoreLocked), identity.ErrKeyLocked},
		{"refused", store(secrets.ErrSecretStoreDenied), identity.ErrKeyBroken},
		{"unavailable", store(secrets.ErrSecretStoreUnavailable), identity.ErrKeyUnavailable},
		{"unanswered", store(secrets.ErrSecretStoreUnanswered), identity.ErrKeyUnavailable},
		{"without a store", store(secrets.ErrNoSecretStore), identity.ErrNoKeyStore},
		{"empty", func(t *testing.T, s *server) {
			t.Helper()

			err := s.keys.Delete(t.Context(), keyItem)
			if err != nil {
				t.Fatal(err)
			}
		}, identity.ErrKeyMissing},
		{
			"garbage", value(func(*testing.T) []byte { return []byte("made-up") }),
			identity.ErrKeyBroken,
		},
		{"another key", value(func(t *testing.T) []byte {
			t.Helper()

			der, err := x509.MarshalECPrivateKey(newKey(t))
			if err != nil {
				t.Fatal(err)
			}

			other := pemBytes("EC PRIVATE KEY", der)

			return other.Reveal()
		}), identity.ErrKeyBroken},
	}
}

// A database with an authority never gets a second one, whatever the store says.
func TestNoSecondAuthority(t *testing.T) {
	t.Parallel()

	for _, failure := range failures() {
		t.Run(failure.name, func(t *testing.T) {
			t.Parallel()

			server := newServer(t)
			server.start(t)
			before := server.authority(t)
			failure.destroy(t, server)
			made := len(*server.pki.made)

			err := server.issuer().Start(t.Context())
			if !errors.Is(err, failure.want) {
				t.Errorf("Start() = %v, want %v", err, failure.want)
			}

			if len(*server.pki.made) != made || server.keys.writes != 1 {
				t.Error("the server made another key")
			}

			if !server.authority(t).Equal(before) {
				t.Error("the database has another authority")
			}
		})
	}
}

// The first start of a computer without a store makes nothing either.
func TestNoStore(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	server.keys.Fail(secrets.ErrNoSecretStore)

	err := server.issuer().Start(t.Context())
	if !errors.Is(err, identity.ErrNoKeyStore) || !strings.Contains(fmt.Sprint(err), "key file") {
		t.Errorf("Start() without a store = %v", err)
	}

	_, err = server.records.ReadAuthority(t.Context())
	if !errors.Is(err, identity.ErrNoAuthority) {
		t.Errorf("a row without a key: %v", err)
	}
}

// A database that can't answer isn't one without an authority.
func TestDatabaseDown(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	server.records.fetch = errCrash

	err := server.issuer().Start(t.Context())
	if !errors.Is(err, errCrash) || server.keys.writes != 0 {
		t.Errorf("Start() = %v, with %d writes", err, server.keys.writes)
	}
}

// The program stops between the key and the row, and the next start works with the same
// key.
func TestHalfMadeAuthority(t *testing.T) {
	t.Parallel()

	for name, stop := range map[string]func(*server){
		"before the row":            func(s *server) { s.records.insert = errCrash },
		"after a key without reply": func(s *server) { s.keys.lost = errCrash },
		"after the row":             func(s *server) { s.records.commit = errCrash },
		"the lock lost on the way":  func(s *server) { s.lock.after = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := newServer(t)
			stop(server)

			err := server.issuer().Start(t.Context())
			if err == nil {
				t.Fatal("the first start didn't stop")
			}

			key := server.keys.value(t)

			server.records.insert, server.records.commit, server.keys.lost = nil, nil, nil
			server.lock.after = 0
			issuer := server.start(t)

			certificate, err := issuer.WorkerCertificate(t.Context(), worker, plainRequest(t))
			certificate = must(t, certificate, err)

			err = verify(certificate, server.authority(t), noon(), x509.ExtKeyUsageClientAuth)
			if err != nil {
				t.Error("the authority of the second start doesn't work:", err)
			}

			if !bytes.Equal(server.keys.value(t), key) {
				t.Error("the second start has another key of the authority")
			}

			// Beside the authority's key, the store has only the one that signs tokens.
			server.storeHasSigningKey(t, issuer)
		})
	}
}

// A store can have a key that doesn't open, and a database none of it.
func TestLeftoverThatDoesNotOpen(t *testing.T) {
	t.Parallel()

	server := newServer(t)

	_, err := server.keys.Put(t.Context(), keyItem, []byte("made-up"))
	if err != nil {
		t.Fatal(err)
	}

	err = server.issuer().Start(t.Context())
	if !errors.Is(err, identity.ErrKeyBroken) || string(server.keys.value(t)) != "made-up" {
		t.Errorf("Start() = %v", err)
	}
}

func TestOnlyTheHolderOfTheLockMakesOne(t *testing.T) {
	t.Parallel()

	for _, lost := range []error{ownership.ErrUnavailable, ownership.ErrServerLockLost} {
		server := newServer(t)
		server.lock.err = lost

		err := server.issuer().Start(t.Context())
		if !errors.Is(err, lost) || server.keys.writes != 0 || len(*server.pki.made) != 0 {
			t.Errorf("Start() with %v = %v, with %d writes", lost, err, server.keys.writes)
		}

		_, err = server.records.ReadAuthority(t.Context())
		if !errors.Is(err, identity.ErrNoAuthority) {
			t.Errorf("a row without the lock: %v", err)
		}
	}
}

// Even two that both think that they hold the lock end with one authority and its key.
func TestTwoAtOnce(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.issuer()
	done := make(chan error)

	for range 8 {
		go func() { done <- issuer.Start(t.Context()) }()
	}

	for range 8 {
		err := <-done
		if err != nil {
			t.Error(err)
		}
	}

	if server.keys.writes != 1 {
		t.Errorf("%d writes of a key by one server", server.keys.writes)
	}
}

// Another server comes between the key and the row of this one.
func TestAnotherServerInBetween(t *testing.T) {
	t.Parallel()

	raced := newServer(t)
	stored := raced.records.Records
	raced.records.Records = &raceRecords{Records: stored, other: func() {
		other := *raced
		other.records, other.lock = new(records), new(lock)
		other.records.Records = stored
		other.start(t)
	}}

	err := raced.issuer().Start(t.Context())
	if !errors.Is(err, identity.ErrAuthorityExists) {
		t.Errorf("the second of two = %v", err)
	}

	raced.start(t) // The winner's key is still there, and fits.
}

// A name that no ID can have is refused before the store gets a key.
func TestRefusedTrustDomain(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	server.domain = "Prod.example.com"

	err := server.issuer().Start(t.Context())
	if !errors.Is(err, identity.ErrInvalid) || server.keys.writes != 0 {
		t.Errorf("after %d writes: %v", server.keys.writes, err)
	}
}
