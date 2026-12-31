// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"math/big"
	"testing"
	"time"
)

func certificate(t *testing.T, name string, usage x509.ExtKeyUsage) tls.Certificate {
	t.Helper()

	identity, err := newCertificate(name, usage)
	if err != nil {
		t.Fatal(err)
	}

	return identity
}

// newCertificate is [certificate] for a fixture that runs as its own program.
func newCertificate(name string, usage x509.ExtKeyUsage) (tls.Certificate, error) {
	var identity tls.Certificate

	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return identity, fmt.Errorf("make a key: %w", err)
	}

	cert := new(x509.Certificate)
	cert.SerialNumber = big.NewInt(1)
	cert.NotBefore, cert.NotAfter = time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	cert.IsCA, cert.BasicConstraintsValid = true, true
	cert.KeyUsage, cert.ExtKeyUsage = x509.KeyUsageDigitalSignature|x509.KeyUsageCertSign, []x509.ExtKeyUsage{
		usage,
	}
	cert.DNSNames = []string{name}

	der, err := x509.CreateCertificate(rand.Reader, cert, cert, public, key)
	if err != nil {
		return identity, fmt.Errorf("sign a certificate: %w", err)
	}

	identity.Certificate, identity.PrivateKey = [][]byte{der}, key

	return identity, nil
}
