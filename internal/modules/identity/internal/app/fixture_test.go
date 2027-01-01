// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/pki"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/store"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

const (
	trustDomain = "prod.example.com"
	worker      = "worker_01kd2y8m3zf5s9q7v4x6n0t1ab"
	workload    = "workload_01kd2y8m3zf5s9q7v4x6n0t1ab"
	deployment  = "deployment_01kd2y8m3zf5s9q7v4x6n0t1ab"
	keyItem     = "authority"
)

var errCrash = errors.New("the program stopped here")

// noon is when each test starts.
func noon() time.Time { return time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC) }

// keys is the module of secrets, as identity sees it, over a fake store of values.
type keys struct {
	*secretstest.Fake

	// writes are of the authority's key, and deleted are the names that the module
	// deleted.
	writes, reads int
	deleted       []string
	// lost makes a write happen and still fail. refused and kept stop a write and a
	// delete.
	lost, refused, kept error
	// waiting runs during a write, as a store that waits for a person.
	waiting func()
	lock    *lock
}

func (k *keys) WriteServerKey(ctx context.Context, name string, key secrets.Bytes) error {
	k.lock.stale()

	if name == keyItem {
		k.writes++
	}

	if k.waiting != nil {
		k.waiting()
	}

	if k.refused != nil {
		return k.refused
	}

	_, err := k.Put(ctx, name, key.Reveal())
	if err != nil {
		return err
	}

	return k.lost
}

func (k *keys) ReadServerKey(ctx context.Context, name string) (secrets.Bytes, error) {
	k.lock.stale()
	k.reads++

	value, err := k.Get(ctx, name)
	if err != nil {
		return secrets.Bytes{}, err
	}

	return secrets.NewBytes(value), nil
}

func (k *keys) DeleteServerKey(ctx context.Context, name string) error {
	k.lock.stale()
	k.deleted = append(k.deleted, name)

	if k.kept != nil {
		return k.kept
	}

	return k.Delete(ctx, name)
}

func (k *keys) ListServerKeys(ctx context.Context) ([]string, error) {
	return k.List(ctx, "")
}

// value is what the store has under the authority's name.
func (k *keys) value(t *testing.T) []byte {
	t.Helper()

	value, err := k.Get(t.Context(), keyItem)
	if err != nil {
		t.Fatal(err)
	}

	return value
}

// replace puts another value where the authority's key was.
func (k *keys) replace(t *testing.T, value []byte) {
	t.Helper()

	err := k.Delete(t.Context(), keyItem)
	if err == nil {
		_, err = k.Put(t.Context(), keyItem, value)
	}

	if err != nil {
		t.Fatal(err)
	}
}

// lock is the server's hold on the database. After so many calls, it's lost. It also
// counts the signatures that had no check of their own right before them.
type lock struct {
	mutex     sync.Mutex
	err       error
	after     int
	calls     int
	fresh     bool
	signed    int
	unchecked int
}

func (l *lock) Held(context.Context) error {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	l.calls++

	err := l.err
	if l.after > 0 && l.calls > l.after {
		err = ownership.ErrServerLockLost
	}

	l.fresh = err == nil

	return err
}

func (*lock) Release() error { return nil }

// stale is a call of the store, which can wait, so a check from before it says nothing.
func (l *lock) stale() {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	l.fresh = false
}

func (l *lock) sign() {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	l.signed++
	if !l.fresh {
		l.unchecked++
	}

	l.fresh = false
}

// records is the module's store, which a test can make fail.
type records struct {
	app.Records

	insert, commit, list, read, forget, fetch error
	// Of the token keys: keyCommit writes the row and loses the answer.
	keyFetch, keyInsert, keyCommit, keyDelete error
}

func (r *records) ReadTokenKeys(ctx context.Context) ([]identity.TokenKey, error) {
	if r.keyFetch != nil {
		return nil, r.keyFetch
	}

	return r.Records.ReadTokenKeys(ctx)
}

func (r *records) InsertTokenKey(ctx context.Context, key identity.TokenKey) error {
	if r.keyInsert != nil {
		return r.keyInsert
	}

	err := r.Records.InsertTokenKey(ctx, key)
	if err == nil {
		err = r.keyCommit
	}

	return err
}

func (r *records) DeleteTokenKey(ctx context.Context, keyID string) error {
	if r.keyDelete != nil {
		return r.keyDelete
	}

	return r.Records.DeleteTokenKey(ctx, keyID)
}

func (r *records) ReadAuthority(ctx context.Context) (identity.Authority, error) {
	if r.fetch != nil {
		return identity.Authority{}, r.fetch
	}

	return r.Records.ReadAuthority(ctx)
}

func (r *records) InsertAuthority(
	ctx context.Context, authority identity.Authority, now time.Time,
) error {
	if r.insert != nil {
		return r.insert
	}

	err := r.Records.InsertAuthority(ctx, authority, now)
	if err == nil {
		err = r.commit // The row is written, and the answer gets lost.
	}

	return err
}

func (r *records) ListCertificate(
	ctx context.Context, entry identity.ListedCertificate, now time.Time,
) error {
	if r.list != nil {
		return r.list
	}

	return r.Records.ListCertificate(ctx, entry, now)
}

func (r *records) ReadCertificate(
	ctx context.Context, serial string,
) (identity.ListedCertificate, error) {
	if r.read != nil {
		return identity.ListedCertificate{}, r.read
	}

	return r.Records.ReadCertificate(ctx, serial)
}

func (r *records) DeleteSubjectCertificates(ctx context.Context, subjectID string) error {
	if r.forget != nil {
		return r.forget
	}

	return r.Records.DeleteSubjectCertificates(ctx, subjectID)
}

// recorder keeps every key that the authority made or opened, so that a test can search for
// them.
type recorder struct {
	pki.PKI

	mutex *sync.Mutex
	made  *[]secrets.Bytes
	lock  *lock
}

func (r recorder) Authority(
	key secrets.Bytes, named *url.URL, notBefore, notAfter time.Time,
) (*x509.Certificate, error) {
	r.lock.sign()

	return r.PKI.Authority(key, named, notBefore, notAfter)
}

func (r recorder) Leaf(
	authority *x509.Certificate, key secrets.Bytes, named *url.URL, public crypto.PublicKey,
	notBefore, notAfter time.Time,
) (*x509.Certificate, error) {
	r.lock.sign()

	return r.PKI.Leaf(authority, key, named, public, notBefore, notAfter)
}

func (r recorder) Token(key secrets.Bytes, keyID string, claims any) (secrets.Bytes, error) {
	r.lock.sign()

	return r.PKI.Token(key, keyID, claims)
}

func (r recorder) NewKey() (secrets.Bytes, error) {
	key, err := r.PKI.NewKey()

	r.mutex.Lock()
	defer r.mutex.Unlock()

	*r.made = append(*r.made, key)

	return key, err
}

// server is what stays of a server between its starts, and a clock that the test sets.
type server struct {
	path    string
	db      *database.DB
	records *records
	keys    *keys
	lock    *lock
	pki     recorder
	domain  string
	now     *time.Time
	log     *bytes.Buffer
}

func newServer(t *testing.T) *server {
	t.Helper()

	path := sqlitetest.FastPath(t)
	file, _, _ := strings.Cut(path, "?")
	now := noon()

	held := new(lock)
	made := &server{
		path: file, db: open(t, path), domain: trustDomain, now: &now, log: new(bytes.Buffer),
		records: new(records), keys: new(keys), lock: held,
		pki: recorder{
			PKI: pki.PKI{}, mutex: new(sync.Mutex), made: new([]secrets.Bytes), lock: held,
		},
	}
	made.records.Records = store.New(made.db.For("identity"))
	made.keys.Fake, made.keys.lock = secretstest.NewFake(0), held

	return made
}

func (s *server) issuer() *app.Issuer {
	return app.New(app.Deps{
		Records: s.records, Keys: s.keys, PKI: s.pki, Lock: s.lock,
		DeploymentID: func(context.Context) (string, error) { return deployment, nil },
		TrustDomain:  s.domain,
		Now:          func() time.Time { return *s.now },
		Log:          slog.New(slog.NewTextHandler(s.log, nil)),
	})
}

// start is a start of the server's program.
func (s *server) start(t *testing.T) *app.Issuer {
	t.Helper()

	issuer := s.issuer()

	err := issuer.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return issuer
}

func (s *server) advance(by time.Duration) { *s.now = s.now.Add(by) }

func (s *server) authority(t *testing.T) *x509.Certificate {
	t.Helper()

	record, err := s.records.Records.ReadAuthority(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	certificate, err := x509.ParseCertificate(record.Certificate)

	return must(t, certificate, err)
}

// must is a value that a call returned without an error.
func must[T any](t *testing.T, value *T, err error) *T {
	t.Helper()

	if err != nil || value == nil {
		t.Fatal(err)

		return new(T) // For the nil analyzer.
	}

	return value
}

func open(t *testing.T, path string) *database.DB {
	t.Helper()

	pool, err := sqlite.Open(t.Context(), path, store.Migrations())
	pool = must(t, pool, err)

	t.Cleanup(func() { _ = pool.Close() })

	return pool
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

	return must(t, key, err)
}

// request is a certificate request in PEM, with whatever a caller puts into it.
func request(t *testing.T, template x509.CertificateRequest, key crypto.Signer) secrets.Bytes {
	t.Helper()

	der, err := x509.CreateCertificateRequest(rand.Reader, &template, key)
	if err != nil {
		t.Fatal(err)
	}

	return pemBytes("CERTIFICATE REQUEST", der)
}

func pemBytes(kind string, der []byte) secrets.Bytes {
	var block pem.Block

	block.Type, block.Bytes = kind, der

	return secrets.NewBytes(pem.EncodeToMemory(&block))
}

func plainRequest(t *testing.T) secrets.Bytes {
	t.Helper()

	var empty x509.CertificateRequest

	return request(t, empty, newKey(t))
}

// decode is the one block of a PEM.
func decode(t *testing.T, encoded []byte) *pem.Block {
	t.Helper()

	block, _ := pem.Decode(encoded)
	if block == nil {
		t.Fatal("no PEM")

		return new(pem.Block) // For the nil analyzer.
	}

	return block
}

// verify checks a certificate with the standard library, against the authority alone.
func verify(
	certificate, authority *x509.Certificate, now time.Time, usage x509.ExtKeyUsage,
) error {
	var options x509.VerifyOptions

	options.Roots, options.CurrentTime = x509.NewCertPool(), now
	options.KeyUsages = []x509.ExtKeyUsage{usage}
	options.Roots.AddCert(authority)

	_, err := certificate.Verify(options)

	return errors.Join(err)
}

func uris(certificate *x509.Certificate) []string {
	all := make([]string, 0, len(certificate.URIs))

	for _, uri := range certificate.URIs {
		all = append(all, uri.String())
	}

	return all
}

func contains(haystack []byte, needles ...[]byte) bool {
	return slices.ContainsFunc(needles, func(needle []byte) bool {
		return len(needle) > 0 && bytes.Contains(haystack, needle)
	})
}

// parsedKey is the public key in DER.
func parsedKey(t *testing.T, der []byte) crypto.PublicKey {
	t.Helper()

	public, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		t.Fatal(err)
	}

	return public
}
