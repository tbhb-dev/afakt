// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"crypto"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const (
	serialBase = 16
	// serverRenewal is the second half of the lifetime of the server's certificate.
	serverRenewal = identity.CertificateLifetime / 2
)

// ServerCertificate returns the server's own certificate, for a TLS handshake. In the
// second half of its lifetime, it makes a new one with a new key.
func (i *Issuer) ServerCertificate(ctx context.Context) (*tls.Certificate, error) {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	authority, err := i.started()
	if err != nil {
		return nil, err
	}

	now := i.deps.Now()
	if i.server != nil && now.Before(i.server.Leaf.NotAfter.Add(-serverRenewal)) {
		return i.server, nil
	}

	key, err := i.deps.PKI.NewKey()
	if err != nil {
		return nil, fmt.Errorf("make the server's certificate: %w", err)
	}

	signer, err := i.deps.PKI.Signer(key)
	if err != nil {
		return nil, fmt.Errorf("make the server's certificate: %w", err)
	}

<<<<<<< HEAD
	certificate, err := i.leaf(authority, spiffe.ServerID(authority.trustDomain).URL(),
=======
	certificate, err := i.leaf(ctx, authority, domain.ServerID(authority.trustDomain),
>>>>>>> origin/main
		signer.Public(), now)
	if err != nil {
		return nil, fmt.Errorf("make the server's certificate: %w", err)
	}

	var made tls.Certificate

	made.Certificate, made.PrivateKey, made.Leaf = [][]byte{certificate.Raw}, signer, certificate
	i.server = &made

	return i.server, nil
}

// WorkerCertificate signs a certificate for the worker that the caller names, with the
// public key of the request. It lists the certificate before it returns it.
func (i *Issuer) WorkerCertificate(
	ctx context.Context, workerID string, request secrets.Bytes,
) (*x509.Certificate, error) {
<<<<<<< HEAD
	certificate, now, err := i.fromRequest(spiffe.WorkerID, workerID, request)
=======
	certificate, now, err := i.fromRequest(ctx, domain.WorkerID, workerID, request)
>>>>>>> origin/main
	if err != nil {
		return nil, fmt.Errorf("issue a worker's certificate: %w", err)
	}

	err = i.deps.Records.ListCertificate(ctx, identity.ListedCertificate{
		WorkerID:   workerID,
		Serial:     certificate.SerialNumber.Text(serialBase),
		KeySHA256:  keyHash(certificate),
		ValidUntil: certificate.NotAfter,
	}, now)
	if err != nil {
		return nil, fmt.Errorf("list a worker's certificate: %w", err)
	}

	return certificate, nil
}

// WorkloadCertificate signs a certificate for the workload that the caller names, with the
// public key of the request. No service of the server accepts it, so no list has it.
func (i *Issuer) WorkloadCertificate(
	ctx context.Context, workloadID string, request secrets.Bytes,
) (*x509.Certificate, error) {
<<<<<<< HEAD
	certificate, _, err := i.fromRequest(spiffe.WorkloadID, workloadID, request)
=======
	certificate, _, err := i.fromRequest(ctx, domain.WorkloadID, workloadID, request)
>>>>>>> origin/main
	if err != nil {
		return nil, fmt.Errorf("issue a workload's certificate: %w", err)
	}

	return certificate, nil
}

// CheckWorkerCertificate says whether the server issued this certificate to this worker.
// It fails with identity.ErrCertificateUnknown if the list doesn't say so. The caller has
// checked the signature, the times and the ID before.
func (i *Issuer) CheckWorkerCertificate(
	ctx context.Context, workerID string, presented *x509.Certificate,
) error {
	if presented == nil || presented.SerialNumber == nil {
		return identity.ErrCertificateUnknown
	}

	entry, err := i.deps.Records.ReadCertificate(ctx, presented.SerialNumber.Text(serialBase))
	if errors.Is(err, identity.ErrCertificateUnknown) {
		return identity.ErrCertificateUnknown
	}

	if err != nil {
		return fmt.Errorf("check a worker's certificate: %w", err)
	}

	if entry.WorkerID != workerID || entry.KeySHA256 != keyHash(presented) {
		return identity.ErrCertificateUnknown
	}

	return nil
}

// ForgetWorkerCertificates ends all entries of one worker.
func (i *Issuer) ForgetWorkerCertificates(ctx context.Context, workerID string) error {
	err := i.deps.Records.DeleteWorkerCertificates(ctx, workerID)
	if err != nil {
		return fmt.Errorf("forget a worker's certificates: %w", err)
	}

	return nil
}

// fromRequest issues a certificate whose ID comes from the caller's ID, and whose public
// key comes from the request.
func (i *Issuer) fromRequest(
<<<<<<< HEAD
	build func(spiffe.TrustDomain, string) (spiffe.ID, error),
	partyID string,
	request secrets.Bytes,
=======
	ctx context.Context,
	name func(trustDomain, id string) (*url.URL, error), partyID string, request secrets.Bytes,
>>>>>>> origin/main
) (*x509.Certificate, time.Time, error) {
	var none time.Time

	i.mutex.Lock()
	authority, err := i.started()
	i.mutex.Unlock()

	if err != nil {
		return nil, none, err
	}

	named, err := partyName(build, authority.trustDomain, partyID)
	if err != nil {
		return nil, none, err
	}

	public, err := i.deps.PKI.RequestKey(request)
	if err != nil {
		return nil, none, err
	}

	now := i.deps.Now()

<<<<<<< HEAD
	certificate, err := i.leaf(authority, named.URL(), public, now)
=======
	certificate, err := i.leaf(ctx, authority, named, public, now)
>>>>>>> origin/main

	return certificate, now, err
}

func (i *Issuer) leaf(
	ctx context.Context, authority loaded, named *url.URL, public crypto.PublicKey, now time.Time,
) (*x509.Certificate, error) {
	err := i.deps.Lock.Held(ctx)
	if err != nil {
		return nil, fmt.Errorf("sign a certificate: %w", err)
	}

	return i.deps.PKI.Leaf(authority.certificate, authority.key, named, public,
		now.Add(-identity.CertificateBackdate), now.Add(identity.CertificateLifetime))
}

// keyHash is the SHA-256 of a certificate's public key, in hexadecimal.
func keyHash(certificate *x509.Certificate) string {
	sum := sha256.Sum256(certificate.RawSubjectPublicKeyInfo)

	return hex.EncodeToString(sum[:])
}
