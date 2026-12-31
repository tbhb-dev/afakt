// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerkey

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"time"

	"github.com/go-jose/go-jose/v4/cryptosigner"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// Statement signs the statement that proves this worker to its server, with the
// lasting key. It fails as [Keeper.Key] does, or with [spiffe.ErrStatement].
func (k *Keeper) Statement(
	ctx context.Context, subject spiffe.ID, request spiffe.Secret, now time.Time,
) (spiffe.Secret, error) {
	key, err := k.Key(ctx)
	if err != nil {
		return spiffe.Secret{}, err
	}

	// The key never comes out of its signer, and go-jose takes such a one only
	// through this.
	return spiffe.SignStatement(spiffe.NewKey(cryptosigner.Opaque(key)), subject, request, now)
}

// NewRequest makes the key of one certificate, which stays in memory, and the
// certificate request for it, in PEM.
func NewRequest() (spiffe.Key, spiffe.Secret, error) {
	var der []byte

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err == nil {
		der, err = x509.CreateCertificateRequest(rand.Reader, new(x509.CertificateRequest), key)
	}

	if err != nil {
		return spiffe.Key{}, spiffe.Secret{}, fmt.Errorf("make a certificate request: %w", err)
	}

	block := new(pem.Block)
	block.Type, block.Bytes = "CERTIFICATE REQUEST", der

	return spiffe.NewKey(key), spiffe.NewSecret(string(pem.EncodeToMemory(block))), nil
}
