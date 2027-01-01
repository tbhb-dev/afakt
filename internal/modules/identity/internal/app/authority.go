// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package app has the use cases of the authority, and the interfaces that they call.
package app

import (
	"context"
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// The name of the authority's key among the server's keys.
const authorityKey = "authority"

// Records keeps what the database has of the authority, and no private key.
type Records interface {
	// ReadAuthority fails with identity.ErrNoAuthority only if the database has none.
	ReadAuthority(ctx context.Context) (identity.Authority, error)
	// InsertAuthority fails with identity.ErrAuthorityExists if the database has one.
	InsertAuthority(ctx context.Context, authority identity.Authority, now time.Time) error
	// ListCertificate returns once the entry is committed. It also deletes the entries
	// of certificates that ended before now.
	ListCertificate(ctx context.Context, entry identity.ListedCertificate, now time.Time) error
	// ReadCertificate fails with identity.ErrCertificateUnknown without an entry.
	ReadCertificate(ctx context.Context, serial string) (identity.ListedCertificate, error)
	DeleteSubjectCertificates(ctx context.Context, subjectID string) error
	// ReadTokenKeys returns the rows of the token keys, the newest first.
	ReadTokenKeys(ctx context.Context) ([]identity.TokenKey, error)
	InsertTokenKey(ctx context.Context, key identity.TokenKey) error
	// DeleteTokenKey deletes a key's row. A key without one is no error.
	DeleteTokenKey(ctx context.Context, keyID string) error
}

// PKI makes keys and signs with them.
type PKI interface {
	NewKey() (secrets.Bytes, error)
	Signer(key secrets.Bytes) (crypto.Signer, error)
	Authority(
		key secrets.Bytes, named *url.URL, notBefore, notAfter time.Time,
	) (*x509.Certificate, error)
	Leaf(
		authority *x509.Certificate, key secrets.Bytes, named *url.URL, public crypto.PublicKey,
		notBefore, notAfter time.Time,
	) (*x509.Certificate, error)
	RequestKey(request secrets.Bytes) (crypto.PublicKey, error)
	Token(key secrets.Bytes, keyID string, claims any) (secrets.Bytes, error)
}

// Deps is what the authority needs.
type Deps struct {
	Records Records
	Keys    secrets.ServerKeys
	PKI     PKI
	// Lock is the server's hold on its database.
	Lock         ownership.Lock
	DeploymentID func(context.Context) (string, error)
	// TrustDomain is the configured one, or empty.
	TrustDomain string
	Now         func() time.Time
	// Log gets a warning about a token key that the server can't keep or change. No
	// entry has key material.
	Log *slog.Logger
}

// Issuer is the authority of a running server.
type Issuer struct {
	deps Deps

	// authority is nil before Start. Reading it takes no lock: a caller with a
	// transaction open must not wait for the mutex, whose holder can wait for the
	// database.
	authority atomic.Pointer[loaded]

	// The mutex guards the rest.
	mutex  sync.Mutex
	tokens tokenKeys
	server *tls.Certificate
}

// loaded is the authority once it's here.
type loaded struct {
	trustDomain spiffe.TrustDomain
	certificate *x509.Certificate
	key         secrets.Bytes
	sequence    uint64
}

// New returns an issuer that issues nothing before Start.
func New(deps Deps) *Issuer {
	var issuer Issuer

	issuer.deps = deps

	return &issuer
}

// Start reads the authority, or makes it for a database that has none, and takes the
// token key of the start before, if it's less than a day old.
func (i *Issuer) Start(ctx context.Context) error {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	err := i.deps.Lock.Held(ctx)
	if err != nil {
		return fmt.Errorf("start the authority: %w", err)
	}

	record, err := i.deps.Records.ReadAuthority(ctx)

	var authority loaded

	switch {
	case errors.Is(err, identity.ErrNoAuthority):
		authority, err = i.create(ctx)
	case err == nil:
		authority, err = i.load(ctx, record)
	}

	if err != nil {
		return fmt.Errorf("start the authority: %w", err)
	}

	// Nothing signs until the token keys are here too.
	i.authority.Store(nil)
	i.server = nil

	err = i.openTokenKeys(ctx, i.deps.Now())
	if err != nil {
		return fmt.Errorf("start the authority: %w", err)
	}

	i.authority.Store(&authority)

	return nil
}

// Bundle returns the trust bundle.
func (i *Issuer) Bundle() (identity.Bundle, error) {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	authority, err := i.started()
	if err != nil {
		return identity.Bundle{}, err
	}

	return identity.Bundle{
		TrustDomain: authority.trustDomain.String(),
		Authorities: []*x509.Certificate{authority.certificate},
		Sequence:    authority.sequence,
	}, nil
}

// started returns the authority.
func (i *Issuer) started() (loaded, error) {
	authority := i.authority.Load()
	if authority == nil {
		return loaded{}, identity.ErrNotStarted
	}

	return *authority, nil
}

// load opens the authority that the database has. It makes nothing.
func (i *Issuer) load(ctx context.Context, record identity.Authority) (loaded, error) {
	if i.deps.TrustDomain != "" && i.deps.TrustDomain != record.TrustDomain {
		return loaded{}, identity.TrustDomainError{
			Configured: i.deps.TrustDomain, Kept: record.TrustDomain,
		}
	}

	trustDomain, err := parseTrustDomain(record.TrustDomain)
	if err != nil {
		return loaded{}, err
	}

	certificate, err := x509.ParseCertificate(record.Certificate)
	if err != nil {
		return loaded{}, fmt.Errorf("read the authority's certificate: %w", err)
	}

	key, err := i.deps.Keys.ReadServerKey(ctx, authorityKey)
	if err != nil {
		return loaded{}, keyError(err)
	}

	signer, err := i.deps.PKI.Signer(key)
	if err != nil {
		return loaded{}, fmt.Errorf("%w: %w", identity.ErrKeyBroken, err)
	}

	if !fits(signer, certificate.PublicKey) {
		return loaded{}, fmt.Errorf("%w: it doesn't fit the certificate", identity.ErrKeyBroken)
	}

	return loaded{trustDomain, certificate, key, record.Sequence}, nil
}

// create makes the authority of a database that has none. The key goes into the store
// before the row, so that no row is ever without its key. A start that stops in between
// leaves a key that no certificate of anybody has, and the next one takes it.
func (i *Issuer) create(ctx context.Context) (loaded, error) {
	trustDomain, err := i.trustDomain(ctx)
	if err != nil {
		return loaded{}, err
	}

	key, err := i.newKey(ctx)
	if err != nil {
		return loaded{}, err
	}

	// The store can have waited for a person, and another server can have the lock now.
	err = i.deps.Lock.Held(ctx)
	if err != nil {
		return loaded{}, fmt.Errorf("make the authority: %w", err)
	}

	now := i.deps.Now()

	certificate, err := i.deps.PKI.Authority(key, trustDomain.URL(),
		now.Add(-identity.AuthorityBackdate), now.AddDate(identity.AuthorityYears, 0, 0))
	if err != nil {
		return loaded{}, fmt.Errorf("%w: %w", identity.ErrKeyBroken, err)
	}

	record := identity.Authority{
		TrustDomain: trustDomain.String(), Certificate: certificate.Raw, Sequence: 1,
	}

	err = i.deps.Records.InsertAuthority(ctx, record, now)
	if err != nil {
		return loaded{}, fmt.Errorf("make the authority: %w", err)
	}

	return loaded{trustDomain, certificate, key, record.Sequence}, nil
}

// newKey puts a new key into the store, or returns the one that's there. It never
// replaces or deletes a key.
func (i *Issuer) newKey(ctx context.Context) (secrets.Bytes, error) {
	key, err := i.deps.PKI.NewKey()
	if err != nil {
		return secrets.Bytes{}, fmt.Errorf("make the authority: %w", err)
	}

	err = i.deps.Keys.WriteServerKey(ctx, authorityKey, key)
	if errors.Is(err, secrets.ErrSecretExists) {
		key, err = i.deps.Keys.ReadServerKey(ctx, authorityKey)
	}

	if err != nil {
		return secrets.Bytes{}, keyError(err)
	}

	return key, nil
}

// trustDomain is the name of a new authority.
func (i *Issuer) trustDomain(ctx context.Context) (spiffe.TrustDomain, error) {
	if i.deps.TrustDomain != "" {
		return parseTrustDomain(i.deps.TrustDomain)
	}

	deploymentID, err := i.deps.DeploymentID(ctx)
	if err != nil {
		return spiffe.TrustDomain{}, fmt.Errorf("make the authority: %w", err)
	}

	name, err := domain.DefaultTrustDomain(deploymentID)
	if err != nil {
		return spiffe.TrustDomain{}, fmt.Errorf("make the authority: %w", err)
	}

	return parseTrustDomain(name)
}

// keyError says why the store didn't give or take the authority's key.
func keyError(err error) error {
	kind := identity.ErrKeyUnavailable

	switch {
	case errors.Is(err, secrets.ErrNoSecretStore):
		kind = identity.ErrNoKeyStore
	case errors.Is(err, secrets.ErrSecretStoreLocked):
		kind = identity.ErrKeyLocked
	case errors.Is(err, secrets.ErrSecretNotFound):
		kind = identity.ErrKeyMissing
	case errors.Is(err, secrets.ErrSecretStoreDenied):
		kind = identity.ErrKeyBroken
	}

	return fmt.Errorf("%w: %w", kind, err)
}
