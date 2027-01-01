// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe

import (
	"crypto"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"fmt"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jose-util/generator"
	"github.com/spiffe/go-spiffe/v2/svid/x509svid"
)

const certificateBlock = "CERTIFICATE"

// publicKey is how every public key of Go's standard library compares.
type publicKey interface {
	Equal(other crypto.PublicKey) bool
}

// NewRequest makes the key of one certificate, which stays in memory, and the
// certificate request for it, in PEM. The request names nobody, because the server
// takes only the public key from it.
func NewRequest() (Key, Secret, error) {
	var der []byte

	_, key, err := generator.NewSigningKey(jose.ES256, 0)
	if err == nil {
		der, err = x509.CreateCertificateRequest(rand.Reader, new(x509.CertificateRequest), key)
	}

	if err != nil {
		return Key{}, Secret{}, fmt.Errorf("make a certificate request: %w", err)
	}

	block := new(pem.Block)
	block.Type, block.Bytes = "CERTIFICATE REQUEST", der

	return NewKey(key), NewSecret(string(pem.EncodeToMemory(block))), nil
}

// Issued checks the server's answer to a certificate request: one certificate in PEM,
// which an authority of trust signed, for the public half of key, with exactly the ID
// wanted. It returns the certificate in DER.
func Issued(answer string, trust Bundle, wanted ID, key Key) ([]byte, error) {
	block, rest := pem.Decode([]byte(answer))
	if block == nil || block.Type != certificateBlock || len(rest) != 0 {
		return nil, refuse(CheckForm)
	}

	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, &RefusalError{Check: CheckCertificate, cause: err}
	}

	// The certificate's own start is the time, as in the guest's check. It was made
	// just now, and this computer's clock can be behind the server's.
	found, _, err := x509svid.Verify([]*x509.Certificate{certificate},
		authorities{func() Bundle { return trust }}, x509svid.WithTime(certificate.NotBefore))
	if err != nil {
		return nil, certificateRefusal(err)
	}

	if found.String() != wanted.String() {
		return nil, refuse(CheckSubject)
	}

	signer, signs := key.Reveal().(crypto.Signer)
	if !signs {
		return nil, refuse(CheckKey)
	}

	public, compares := signer.Public().(publicKey)
	if !compares || !public.Equal(certificate.PublicKey) {
		return nil, refuse(CheckKey)
	}

	return certificate.Raw, nil
}
