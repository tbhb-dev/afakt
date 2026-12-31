// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"strings"
)

// block reads text that is one PEM block of a type, without anything around it.
func block(text, kind string) ([]byte, error) {
	decoded, rest := pem.Decode([]byte(text))
	if decoded == nil || decoded.Type != kind || len(rest) > 0 ||
		!strings.HasPrefix(text, "-----BEGIN ") {
		return nil, invalid()
	}

	return decoded.Bytes, nil
}

func certificateRequest(text string) (*x509.CertificateRequest, error) {
	der, err := block(text, "CERTIFICATE REQUEST")
	if err != nil {
		return nil, err
	}

	request, err := x509.ParseCertificateRequest(der)
	if err != nil {
		return nil, invalid()
	}

	return request, nil
}

// publicKey reads a public key, and returns it also in the form that the records
// keep.
func publicKey(text string) (crypto.PublicKey, []byte, error) {
	der, err := block(text, "PUBLIC KEY")
	if err != nil {
		return nil, nil, err
	}

	key, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, nil, invalid()
	}

	return key, der, nil
}
