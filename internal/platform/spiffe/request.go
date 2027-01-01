// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe

import (
	"crypto"
	"crypto/rand"
	"crypto/tls"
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

const requestFailed = "make a certificate request: %w"

// NewRequest makes the key of one certificate, which stays in memory, and the
// certificate request for it, as [NewCertificateRequest] does.
func NewRequest() (Key, Secret, error) {
	_, private, err := generator.NewSigningKey(jose.ES256, 0)
	if err != nil {
		return Key{}, Secret{}, fmt.Errorf(requestFailed, err)
	}

	key := NewKey(private)

	request, err := NewCertificateRequest(key)
	if err != nil {
		return Key{}, Secret{}, err
	}

	return key, request, nil
}

// NewCertificateRequest makes the certificate request for a key, in PEM. The request
// names nobody, because the server takes only the public key from it.
func NewCertificateRequest(key Key) (Secret, error) {
	der, err := x509.CreateCertificateRequest(
		rand.Reader, new(x509.CertificateRequest), key.Reveal(),
	)
	if err != nil {
		return Secret{}, fmt.Errorf(requestFailed, err)
	}

	block := new(pem.Block)
	block.Type, block.Bytes = "CERTIFICATE REQUEST", der

	return NewSecret(string(pem.EncodeToMemory(block))), nil
}

// ChainFor reads the server's answer to a certificate request, a chain in PEM with
// the leaf first, into what a program shows in a handshake. The leaf has exactly the
// ID wanted and the public half of key. Unlike [Issued], it checks no authority: the
// worker API's server checks the chain against its trust bundle, in the TLS handshake.
func ChainFor(chain string, wanted ID, key Key) (*tls.Certificate, error) {
	shown := new(tls.Certificate)

	for block, rest := pem.Decode([]byte(chain)); block != nil; block, rest = pem.Decode(rest) {
		shown.Certificate = append(shown.Certificate, block.Bytes)
	}

	if len(shown.Certificate) == 0 {
		return nil, refuse(CheckForm)
	}

	leaf, err := x509.ParseCertificate(shown.Certificate[0])
	if err != nil {
		return nil, &RefusalError{Check: CheckCertificate, cause: err}
	}

	if len(leaf.URIs) != 1 || leaf.URIs[0].String() != wanted.String() {
		return nil, refuse(CheckSubject)
	}

	err = forKey(leaf, key)
	if err != nil {
		return nil, err
	}

	shown.PrivateKey, shown.Leaf = key.Reveal(), leaf

	return shown, nil
}

// forKey checks that a certificate is for the public half of key.
func forKey(certificate *x509.Certificate, key Key) error {
	signer, signs := key.Reveal().(crypto.Signer)
	if !signs {
		return refuse(CheckKey)
	}

	public, compares := signer.Public().(publicKey)
	if !compares || !public.Equal(certificate.PublicKey) {
		return refuse(CheckKey)
	}

	return nil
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

	err = forKey(certificate, key)
	if err != nil {
		return nil, err
	}

	return certificate.Raw, nil
}
