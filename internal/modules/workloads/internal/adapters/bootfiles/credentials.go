// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bootfiles

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/spiffe/go-spiffe/v2/spiffeid"
)

// trustDomain names the authority that one boot makes for itself. It goes once the supervisor has the server's
// certificate for its workload (RFC 0023): the trust domain is then the deployment's, and the authorities are the ones
// of its trust bundle.
const trustDomain = "boot.afakt.internal"

// authorityYears is longer than any boot, since nothing renews a boot's certificates.
const authorityYears = 10

// Identity is what the host holds for the link of one boot of one workload. The workload proxy is the one that uses
// it, as a guestclient.Identity.
type Identity struct {
	Certificate tls.Certificate // The host's certificate and key, which never go into the guest.
}

// Guest is what a workload's boot files carry to its guest. Neither is a secret.
type Guest struct {
	Authorities []byte // PEM. The authorities that the guest trusts.
	WorkloadID  []byte // The SPIFFE ID that the host has to show, on one line with its newline.
}

// New makes the certificates of one boot of the workload with this ID: an authority in memory, and one certificate of
// it for the host, with the workload's SPIFFE ID. It returns the host's identity and the boot files for the guest.
// Nothing keeps the authority's key, so nothing signs a second certificate.
func New(workloadID string) (Identity, Guest, error) {
	identity, guest, err := certificates(workloadID)
	if err != nil {
		return Identity{}, Guest{}, fmt.Errorf("guest connection certificates: %w", err)
	}

	return identity, guest, nil
}

func certificates(workloadID string) (Identity, Guest, error) {
	var (
		identity   Identity
		guest      Guest
		root, host x509.Certificate
	)

	domain, errDomain := spiffeid.TrustDomainFromString(trustDomain)
	workload, errWorkload := spiffeid.FromSegments(domain, "workload", workloadID)

	err := errors.Join(errDomain, errWorkload)
	if err != nil {
		return identity, guest, fmt.Errorf("the workload's ID: %w", err)
	}

	// The guest takes the host certificate's own start as the time, so both start together.
	root.NotBefore = time.Now().Add(-10 * time.Minute)
	root.NotAfter = root.NotBefore.AddDate(authorityYears, 0, 0)
	host.NotBefore, host.NotAfter = root.NotBefore, root.NotAfter

	root.Subject.CommonName = "authority of one boot"
	root.URIs = []*url.URL{domain.ID().URL()}
	root.IsCA, root.MaxPathLenZero, root.KeyUsage = true, true, x509.KeyUsageCertSign
	host.URIs = []*url.URL{workload.URL()}
	host.KeyUsage, host.ExtKeyUsage = x509.KeyUsageDigitalSignature, []x509.ExtKeyUsage{
		x509.ExtKeyUsageServerAuth,
	}

	rootKey, err := newKey()
	if err != nil {
		return identity, guest, err
	}

	hostKey, err := newKey()
	if err != nil {
		return identity, guest, err
	}

	rootDER, err := sign(&root, &root, &rootKey.PublicKey, rootKey)
	if err != nil {
		return identity, guest, err
	}

	hostDER, err := sign(&host, &root, &hostKey.PublicKey, rootKey)
	if err != nil {
		return identity, guest, err
	}

	identity.Certificate.Certificate, identity.Certificate.PrivateKey = [][]byte{hostDER}, hostKey
	guest.Authorities = pem.EncodeToMemory(
		&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: rootDER},
	)
	guest.WorkloadID = []byte(workload.String() + "\n")

	return identity, guest, nil
}

func newKey() (*ecdsa.PrivateKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("make a key: %w", err)
	}

	return key, nil
}

func sign(
	template, parent *x509.Certificate,
	public *ecdsa.PublicKey,
	key *ecdsa.PrivateKey,
) ([]byte, error) {
	template.BasicConstraintsValid = true

	der, err := x509.CreateCertificate(rand.Reader, template, parent, public, key)
	if err != nil {
		return nil, fmt.Errorf("sign a certificate: %w", err)
	}

	return der, nil
}
