// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const (
	subjectIDMigration = "20270101093500_rename_identity_certificates_subject_id.sql"
	serialBase         = 16
)

// OpenWith opens the same underlying database with the given migration set.
type OpenWith func(tb testing.TB, migrations fs.FS) *database.DB

// CheckSubjectIDMigration verifies that a database created before the subject_id
// migration keeps its joined workers' certificates valid after upgrading.
func CheckSubjectIDMigration(t *testing.T, open OpenWith, pki app.PKI) {
	t.Helper()

	const (
		workerA = "worker_01kd2y8m3zf5s9q7v4x6n0t1ab"
		workerB = "worker_01kd2y8m3zf5s9q7v4x6n0t1cd"
	)

	now := noon()
	keys := &serverKeys{mutex: sync.Mutex{}, items: map[string][]byte{}}
	certs := seedPreMigration(t, open, pki, keys, now, workerA, workerB)

	migratedDB := open(t, store.Migrations())
	t.Cleanup(func() { _ = migratedDB.Close() })

	verifyMigrated(t, migratedDB, pki, keys, now, workerA, workerB, certs)
}

func seedPreMigration(
	t *testing.T, open OpenWith, pki app.PKI, keys *serverKeys, now time.Time, workers ...string,
) map[string]*x509.Certificate {
	t.Helper()

	beforeDB := open(t, migrationsBefore(t, subjectIDMigration))
	handle := beforeDB.For("identity")
	beforeWorld := world{
		first: store.New(handle), second: nil, handles: [serverCount]*database.Handle{},
		pki: pki, keys: keys,
	}
	issuer := beforeWorld.issuer(beforeWorld.first, &now)
	mustOK(t, issuer.Start(t.Context()))

	certs := make(map[string]*x509.Certificate, len(workers))

	for _, workerID := range workers {
		cert := signWorkerCert(t, issuer, keys, pki, workerID, now)
		insertOldCertificate(t, handle, workerID, cert, now)
		certs[workerID] = cert
	}

	mustOK(t, beforeDB.Close())

	return certs
}

func verifyMigrated(
	t *testing.T, migratedDB *database.DB, pki app.PKI, keys *serverKeys, now time.Time,
	workerA, workerB string, certs map[string]*x509.Certificate,
) {
	t.Helper()

	ctx := t.Context()
	migratedStore := store.New(migratedDB.For("identity"))
	migratedWorld := world{
		first: migratedStore, second: nil, handles: [serverCount]*database.Handle{},
		pki: pki, keys: keys,
	}
	issuer := migratedWorld.issuer(migratedStore, &now)
	mustOK(t, issuer.Start(ctx))

	for workerID, cert := range certs {
		got, err := migratedStore.ReadCertificate(ctx, cert.SerialNumber.Text(serialBase))
		if err != nil || got.SubjectID != "worker/"+workerID {
			t.Errorf("migrated %s: got %+v, %v", workerID, got, err)
		}

		err = issuer.CheckWorkerCertificate(ctx, workerID, cert)
		if err != nil {
			t.Errorf("migrated worker %s refused: %v", workerID, err)
		}
	}

	err := issuer.CheckWorkerCertificate(ctx, workerB, certs[workerA])
	if !errors.Is(err, identity.ErrCertificateUnknown) {
		t.Errorf("wrong worker accepted migrated cert: %v", err)
	}

	mustOK(t, issuer.ForgetWorkerCertificates(ctx, workerA))

	err = issuer.CheckWorkerCertificate(ctx, workerA, certs[workerA])
	if !errors.Is(err, identity.ErrCertificateUnknown) {
		t.Errorf("forgotten migrated worker still known: %v", err)
	}

	err = issuer.CheckWorkerCertificate(ctx, workerB, certs[workerB])
	if err != nil {
		t.Errorf("other migrated worker lost after forgetting first: %v", err)
	}
}

func migrationsBefore(t *testing.T, skip string) fs.FS {
	t.Helper()

	filtered, skipped := fstest.MapFS{}, 0
	walk := func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		if path.Base(name) == skip {
			skipped++

			return nil
		}

		data, err := fs.ReadFile(store.Migrations(), name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}

		filtered[name] = &fstest.MapFile{Data: data, Mode: 0, ModTime: time.Time{}, Sys: nil}

		return nil
	}

	mustOK(t, fs.WalkDir(store.Migrations(), ".", walk))

	if skipped != serverCount {
		t.Fatalf("skipped %d migration files for %s, want %d", skipped, skip, serverCount)
	}

	return filtered
}

func signWorkerCert(
	t *testing.T, issuer *app.Issuer, keys *serverKeys, pki app.PKI, workerID string, now time.Time,
) *x509.Certificate {
	t.Helper()

	bundle, err := issuer.Bundle()
	mustOK(t, err)

	authorityKey, err := keys.ReadServerKey(t.Context(), "authority")
	mustOK(t, err)

	domain, err := spiffe.ParseTrustDomain(bundle.TrustDomain)
	mustOK(t, err)

	named, err := spiffe.WorkerID(domain, workerID)
	mustOK(t, err)

	leafKey, err := pki.NewKey()
	mustOK(t, err)

	signer, err := pki.Signer(leafKey)
	if err != nil || signer == nil {
		t.Fatal(err)

		return new(x509.Certificate) // For the nil analyzer.
	}

	cert, err := pki.Leaf(bundle.Authorities[0], authorityKey, named.URL(), signer.Public(),
		now.Add(-identity.CertificateBackdate), now.Add(identity.CertificateLifetime))
	if err != nil || cert == nil {
		t.Fatal(err)

		return new(x509.Certificate) // For the nil analyzer.
	}

	return cert
}

func insertOldCertificate(
	t *testing.T, handle *database.Handle, workerID string, cert *x509.Certificate, now time.Time,
) {
	t.Helper()

	const insert = `INSERT INTO identity_certificates
		(id, created_at, serial_number, worker_id, key_sha256, valid_until)
		VALUES ($1,$2,$3,$4,$5,$6)`

	rowID, err := handle.ID("certificate", typeid.New("certificate", now, idbytes.New()))
	mustOK(t, err)

	querier, err := handle.Querier(t.Context())
	if err != nil || querier == nil {
		t.Fatal(err)

		return
	}

	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)

	_, err = querier.ExecContext(
		t.Context(), insert, rowID, handle.TimeValue(now),
		cert.SerialNumber.Text(serialBase), workerID, hex.EncodeToString(sum[:]),
		handle.TimeValue(cert.NotAfter),
	)
	mustOK(t, err)
}

func mustOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
