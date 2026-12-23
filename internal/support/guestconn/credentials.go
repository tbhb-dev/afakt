// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log/slog"
	"time"
)

const (
	serverName = "guestconn.afakt.internal"
	mask       = "[guest token]"
)

// Token is the secret that a guest proves it holds. It prints as a mask, so
// copy its bytes to hand it to the guest.
type Token [32]byte

// String returns the mask.
func (Token) String() string { return mask }

// GoString returns the mask.
func (Token) GoString() string { return mask }

// LogValue returns the mask.
func (Token) LogValue() slog.Value { return slog.StringValue(mask) }

// MarshalText returns the mask.
func (Token) MarshalText() ([]byte, error) { return []byte(mask), nil }

// Guest holds the credentials that go into one workload's VM.
type Guest struct {
	// Certificate is the host's certificate in DER form.
	Certificate []byte
	Token       Token
}

// Host is the host's end of one workload's guest connection. It holds the private key,
// which never goes into the VM.
type Host struct {
	certificate tls.Certificate
	token       *Token // A pointer, so that printing a Host shows no bytes.
}

// New makes the credentials for one workload.
func New() (*Host, Guest, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, Guest{}, fmt.Errorf("guest connection key: %w", err)
	}

	var template x509.Certificate

	template.DNSNames = []string{serverName}
	template.KeyUsage = x509.KeyUsageDigitalSignature
	template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	template.BasicConstraintsValid = true // Not a CA, so the key can't issue more.
	// A guest's clock can be wrong at boot, and the pin is what ends the trust:
	// the certificate lives as long as its workload. 9999 means no expiry.
	template.NotBefore = time.Unix(0, 0)
	template.NotAfter = time.Date(9999, time.December, 31, 23, 59, 59, 0, time.UTC)

	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		return nil, Guest{}, fmt.Errorf("guest connection certificate: %w", err)
	}

	var token Token

	_, err = rand.Read(token[:])
	if err != nil {
		return nil, Guest{}, fmt.Errorf("guest connection token: %w", err)
	}

	var certificate tls.Certificate

	certificate.Certificate = [][]byte{der}
	certificate.PrivateKey = key

	return &Host{certificate, &token}, Guest{der, token}, nil
}
