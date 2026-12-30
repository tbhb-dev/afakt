// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
)

// Issue lets a test sign a certificate for a name that the CA must not serve.
func (ca *CA) Issue(name string) (tls.Certificate, error) { return ca.issue(name) }

// IssueIP does the same for an address.
func (ca *CA) IssueIP(address net.IP) (tls.Certificate, error) {
	var none tls.Certificate

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return none, fmt.Errorf("make server key: %w", err)
	}

	template := certificate("address")
	template.IPAddresses = []net.IP{address}
	template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}

	cert, err := sign(template, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		return none, err
	}

	none.Certificate = [][]byte{cert.Raw}
	none.PrivateKey = key

	return none, nil
}
