// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
)

// Name is the one host name that the model proxy answers for.
const Name = "llm.afakt.internal"

// AgyTokenHost is Google's token host intercepted locally for agy workloads.
const AgyTokenHost = "oauth2.googleapis.com" //nolint:gosec // Hostname constant, not a credential.

// Placeholder is what an agent's program gets in place of a sign-in's token.
const Placeholder = port.ModelPlaceholder

var (
	errInvalidName      = errors.New("invalid DNS name for workload CA")
	errNameNotPermitted = errors.New("DNS name is not permitted by workload CA")
)

const (
	// The guest's clock can be behind the host's.
	clockSkew = 24 * time.Hour
	// The keys end with the supervisor, so expiry only has to outlast it.
	lifetime = 10 * 365 * 24 * time.Hour
)

// CA is the certificate authority of one workload. Its key stays in memory, and
// a name constraint stops clients from trusting it for any name outside Name.
type CA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

// NewCA makes a CA with a new key permitted to sign Name and extraNames.
func NewCA(extraNames ...string) (*CA, error) {
	permitted, seen := []string{Name}, map[string]bool{Name: true}

	for _, name := range extraNames {
		if !validDNSName(name) {
			return nil, fmt.Errorf("%w: %q", errInvalidName, name)
		}

		if !seen[name] {
			seen[name], permitted = true, append(permitted, name)
		}
	}

	template := certificate("afakt workload CA")
	template.IsCA = true
	template.BasicConstraintsValid = true
	template.MaxPathLenZero = true
	template.KeyUsage = x509.KeyUsageCertSign
	template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	template.PermittedDNSDomainsCritical = true
	template.PermittedDNSDomains = permitted
	// A DNS constraint says nothing about addresses, so exclude them all.
	template.ExcludedIPRanges = []*net.IPNet{
		{IP: net.IPv4zero.To4(), Mask: make(net.IPMask, net.IPv4len)},
		{IP: net.IPv6zero, Mask: make(net.IPMask, net.IPv6len)},
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("make CA key: %w", err)
	}

	cert, err := sign(template, template, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}

	return &CA{cert: cert, key: key}, nil
}

// CertificatePEM returns the certificate that the workload has to trust.
func (ca *CA) CertificatePEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: ca.cert.Raw})
}

// ServerCertificate makes a certificate and key with which to answer for Name.
func (ca *CA) ServerCertificate() (tls.Certificate, error) { return ca.issue(Name) }

// ServerCertificateFor makes a certificate and key for a permitted name.
func (ca *CA) ServerCertificateFor(name string) (tls.Certificate, error) {
	if !slices.Contains(ca.cert.PermittedDNSDomains, name) {
		return tls.Certificate{}, fmt.Errorf("%w: %q", errNameNotPermitted, name)
	}

	return ca.issue(name)
}

func validDNSName(name string) bool {
	return name != "" && len(name) <= 253 && net.ParseIP(name) == nil &&
		!slices.ContainsFunc(strings.Split(name, "."), badDNSLabel)
}

func badDNSLabel(label string) bool {
	return label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' ||
		strings.ContainsFunc(label, func(char rune) bool { return !isDNSChar(char) })
}

func isDNSChar(char rune) bool {
	return char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '-'
}

// issue makes a server certificate and key for name.
func (ca *CA) issue(name string) (tls.Certificate, error) {
	var none tls.Certificate

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return none, fmt.Errorf("make server key: %w", err)
	}

	template := certificate(name)
	template.DNSNames = []string{name}
	template.KeyUsage = x509.KeyUsageDigitalSignature
	template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}

	cert, err := sign(template, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		return none, err
	}

	none.Certificate = [][]byte{cert.Raw}
	none.PrivateKey = key
	none.Leaf = cert

	return none, nil
}

// certificate starts a template. CreateCertificate picks the serial number.
func certificate(commonName string) *x509.Certificate {
	var (
		template x509.Certificate
		subject  pkix.Name
	)

	subject.CommonName = commonName
	template.Subject = subject
	template.NotBefore = time.Now().Add(-clockSkew)
	template.NotAfter = time.Now().Add(lifetime)

	return &template
}

func sign(
	template, parent *x509.Certificate,
	public *ecdsa.PublicKey,
	signer *ecdsa.PrivateKey,
) (*x509.Certificate, error) {
	der, err := x509.CreateCertificate(rand.Reader, template, parent, public, signer)
	if err != nil {
		return nil, fmt.Errorf("sign certificate: %w", err)
	}

	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, fmt.Errorf("parse certificate: %w", err)
	}

	return cert, nil
}
