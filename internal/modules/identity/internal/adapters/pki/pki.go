// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package pki makes keys, and signs certificates with crypto/x509 and tokens with go-jose.
// A key is its PEM in a value that prints as [secret].
package pki

import (
	"crypto"
	"crypto/rand"
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"time"

	"github.com/go-jose/go-jose/v4"
	"k8s.io/client-go/util/keyutil"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
)

const (
	requestBlock = "CERTIFICATE REQUEST"
	redacted     = "[secret]"
)

// errKey has nothing of what didn't parse.
var errKey = errors.New("not a private key for ECDSA with P-256")

// PKI signs with the keys that it gets. It keeps none.
type PKI struct{}

// NewKey makes a key for ECDSA with P-256.
func (PKI) NewKey() (secrets.Bytes, error) {
	encoded, err := keyutil.MakeEllipticPrivateKeyPEM()
	if err != nil {
		return secrets.Bytes{}, fmt.Errorf("make a key: %w", err)
	}

	return secrets.NewBytes(encoded), nil
}

// Signer opens a key. The signer signs, gives the public key, and prints as [secret].
func (PKI) Signer(key secrets.Bytes) (crypto.Signer, error) {
	opened, err := open(key)
	if err != nil {
		return nil, err
	}

	return signer{public: opened.Public(), sign: opened.Sign}, nil
}

// Authority makes the certificate that the key signs for itself. No authority can be below
// it.
func (PKI) Authority(
	key secrets.Bytes, named *url.URL, notBefore, notAfter time.Time,
) (*x509.Certificate, error) {
	opened, err := open(key)
	if err != nil {
		return nil, err
	}

	var template x509.Certificate

	template.Subject.CommonName = "afakt authority"
	template.URIs = []*url.URL{named}
	template.NotBefore, template.NotAfter = notBefore, notAfter
	template.BasicConstraintsValid, template.IsCA = true, true
	template.MaxPathLen, template.MaxPathLenZero = 0, true
	template.KeyUsage = x509.KeyUsageCertSign

	return create(&template, &template, opened.Public(), opened)
}

// Leaf signs a certificate for a party. It has nothing but the public key, the ID, and the
// times that the caller gives, and it can't sign certificates.
func (PKI) Leaf(
	authority *x509.Certificate, key secrets.Bytes, named *url.URL, public crypto.PublicKey,
	notBefore, notAfter time.Time,
) (*x509.Certificate, error) {
	opened, err := open(key)
	if err != nil {
		return nil, err
	}

	var template x509.Certificate

	template.URIs = []*url.URL{named}
	template.NotBefore, template.NotAfter = notBefore, notAfter
	template.BasicConstraintsValid = true
	template.KeyUsage = x509.KeyUsageDigitalSignature
	template.ExtKeyUsage = []x509.ExtKeyUsage{
		x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth,
	}

	return create(&template, authority, public, opened)
}

// RequestKey returns the public key of a certificate request in PEM, after it has checked
// the request's own signature. Nothing else of the request comes out.
func (PKI) RequestKey(request secrets.Bytes) (crypto.PublicKey, error) {
	block, _ := pem.Decode(request.Reveal())
	if block == nil || block.Type != requestBlock {
		return nil, fmt.Errorf("%w: it isn't one in PEM", identity.ErrRequest)
	}

	// The parsers' errors can quote the request.
	parsed, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: it doesn't parse", identity.ErrRequest)
	}

	if !isP256(parsed.PublicKey) {
		return nil, fmt.Errorf("%w: its key isn't for ECDSA with P-256", identity.ErrRequest)
	}

	err = parsed.CheckSignature()
	if err != nil {
		return nil, fmt.Errorf("%w: its signature doesn't fit", identity.ErrRequest)
	}

	return parsed.PublicKey, nil
}

// Token signs claims as a JWT, whose header has only alg, typ and kid.
func (PKI) Token(key secrets.Bytes, keyID string, claims any) (secrets.Bytes, error) {
	opened, err := open(key)
	if err != nil {
		return secrets.Bytes{}, err
	}

	payload, err := json.Marshal(claims)
	if err != nil {
		return secrets.Bytes{}, fmt.Errorf("encode claims: %w", err)
	}

	var options jose.SignerOptions

	options.WithType("JWT").WithHeader("kid", keyID)

	signing, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: opened}, &options)
	if err != nil {
		return secrets.Bytes{}, fmt.Errorf("sign a token: %w", err)
	}

	signed, err := signing.Sign(payload)
	if err != nil {
		return secrets.Bytes{}, fmt.Errorf("sign a token: %w", err)
	}

	compact, err := signed.CompactSerialize()
	if err != nil {
		return secrets.Bytes{}, fmt.Errorf("encode a token: %w", err)
	}

	return secrets.NewBytes([]byte(compact)), nil
}

func open(key secrets.Bytes) (crypto.Signer, error) {
	parsed, err := keyutil.ParsePrivateKeyPEM(key.Reveal())
	if err != nil {
		return nil, errKey
	}

	opened, ok := parsed.(crypto.Signer)
	if !ok || !isP256(opened.Public()) {
		return nil, errKey
	}

	return opened, nil
}

// isP256 asks go-jose which kind of key it is, as a JSON Web Key says it.
func isP256(public crypto.PublicKey) bool {
	var (
		key  jose.JSONWebKey
		kind struct {
			Type  string `json:"kty"`
			Curve string `json:"crv"`
		}
	)

	key.Key = public

	encoded, err := key.MarshalJSON()

	return err == nil && json.Unmarshal(encoded, &kind) == nil &&
		kind.Type == "EC" && kind.Curve == "P-256"
}

func create(
	template, parent *x509.Certificate, public crypto.PublicKey, with crypto.Signer,
) (*x509.Certificate, error) {
	// Without a serial number in the template, Go makes a random one.
	der, err := x509.CreateCertificate(rand.Reader, template, parent, public, with)
	if err != nil {
		return nil, fmt.Errorf("sign a certificate: %w", err)
	}

	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, fmt.Errorf("read back a certificate: %w", err)
	}

	return certificate, nil
}

// signer holds the private key in a function, so that no printing of a structure reaches
// it. fmt prints the fields of an ECDSA key, its secret number too.
type signer struct {
	public crypto.PublicKey
	sign   func(io.Reader, []byte, crypto.SignerOpts) ([]byte, error)
}

func (s signer) Public() crypto.PublicKey { return s.public }

func (s signer) Sign(random io.Reader, digest []byte, options crypto.SignerOpts) ([]byte, error) {
	return s.sign(random, digest, options)
}

// Format covers every verb of fmt.
func (signer) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, redacted) }

// MarshalText covers encoding/json and other text encodings.
func (signer) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// LogValue implements slog.LogValuer.
func (signer) LogValue() slog.Value { return slog.StringValue(redacted) }
