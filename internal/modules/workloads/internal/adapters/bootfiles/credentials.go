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
	"fmt"
	"io"
	"log/slog"
	"time"
)

const (
	serverName = "guestconn.afakt.internal"
	// clientName is the subject of the guest's certificate. The host's has none.
	clientName = "guest.afakt.internal"
	mask       = "[guest private key]"
)

// PrivateKey holds a PEM-encoded private key. fmt, slog and JSON show a mask in
// its place, so copy its bytes to hand it to the guest.
type PrivateKey []byte

// Format writes the mask for every verb of fmt. Without it, a verb such as %d
// prints the key's bytes.
func (PrivateKey) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, mask) }

// String returns the mask.
func (PrivateKey) String() string { return mask }

// GoString returns the mask.
func (PrivateKey) GoString() string { return mask }

// LogValue returns the mask.
func (PrivateKey) LogValue() slog.Value { return slog.StringValue(mask) }

// MarshalText returns the mask.
func (PrivateKey) MarshalText() ([]byte, error) { return []byte(mask), nil }

// Identity is what the host holds for the link of one boot of one workload. The workload proxy is the one that uses
// it, as a guestclient.Identity.
type Identity struct {
	Certificate tls.Certificate // The host's certificate and key, which never go into the guest.
	Guest       []byte          // DER. The one certificate that the host accepts.
}

// Guest is what a workload's boot files carry to its guest.
type Guest struct {
	HostCertificate   []byte     // DER. The one certificate that the guest trusts.
	ClientCertificate []byte     // PEM. What the guest shows to the host.
	ClientKey         PrivateKey // PEM. The key of ClientCertificate.
}

// New makes the credentials for one workload, returning the host identity and
// the boot files carried to its guest.
func New() (Identity, Guest, error) {
	var server, client x509.Certificate

	server.DNSNames = []string{serverName}
	server.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	client.Subject.CommonName = clientName
	client.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}

	host, err := selfSigned(&server)
	if err != nil {
		return Identity{}, Guest{}, fmt.Errorf("guest connection host: %w", err)
	}

	guest, err := selfSigned(&client)
	if err != nil {
		return Identity{}, Guest{}, fmt.Errorf("guest connection guest: %w", err)
	}

	key, err := x509.MarshalPKCS8PrivateKey(guest.PrivateKey)
	if err != nil {
		return Identity{}, Guest{}, fmt.Errorf("guest connection guest key: %w", err)
	}

	identity := Identity{
		Certificate: host,
		Guest:       guest.Certificate[0],
	}

	return identity, Guest{
		HostCertificate:   host.Certificate[0],
		ClientCertificate: encode("CERTIFICATE", guest.Certificate[0]),
		ClientKey:         encode("PRIVATE KEY", key),
	}, nil
}

// selfSigned makes a key, and a certificate for it that the key signs itself.
func selfSigned(template *x509.Certificate) (tls.Certificate, error) {
	var certificate tls.Certificate

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return certificate, fmt.Errorf("key: %w", err)
	}

	template.KeyUsage = x509.KeyUsageDigitalSignature
	template.BasicConstraintsValid = true // Not a CA, so the key can't issue more.
	// A guest's clock can be wrong at boot, and the pin is what ends the trust:
	// the certificate lives as long as its workload. 9999 means no expiry.
	template.NotBefore = time.Unix(0, 0)
	template.NotAfter = time.Date(9999, time.December, 31, 23, 59, 59, 0, time.UTC)

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return certificate, fmt.Errorf("certificate: %w", err)
	}

	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return certificate, fmt.Errorf("certificate: %w", err)
	}

	certificate.Certificate = [][]byte{der}
	certificate.PrivateKey = key
	certificate.Leaf = leaf

	return certificate, nil
}

func encode(kind string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: kind, Headers: nil, Bytes: der})
}
