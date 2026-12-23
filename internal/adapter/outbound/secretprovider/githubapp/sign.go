// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package githubapp

import (
	"time"

	"github.com/golang-jwt/jwt/v5"

	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	// clockSkew backdates iat so a host clock slightly ahead of GitHub is accepted.
	clockSkew = 60 * time.Second
	// jwtLifetime keeps exp well inside GitHub's 10-minute maximum.
	jwtLifetime = 5 * time.Minute
)

// Sign decodes a stored SecretValue and signs a GitHub App JWT with RS256 at now.
// It returns the signed JWT as a redacted SecretValue and the stored client ID.
// No parsed key, signer, or token is retained after Sign returns.
func Sign(value port.SecretValue, now time.Time) (port.SecretValue, string, error) {
	raw := value.Reveal()
	defer clear(raw)

	clientID, pemBytes, err := decodePayload(raw)
	if err != nil {
		return port.SecretValue{}, "", err
	}
	defer clear(pemBytes)

	trimmed, err := validatePEM(pemBytes)
	if err != nil {
		return port.SecretValue{}, "", err
	}

	rsaKey, err := jwt.ParseRSAPrivateKeyFromPEM(trimmed)
	if err != nil {
		return port.SecretValue{}, "", errInvalid("key is not a valid RSA private key")
	}

	if rsaKey.N == nil || rsaKey.N.BitLen() < minKeyBits {
		return port.SecretValue{}, "", errInvalid("key must be at least 2048 bits")
	}

	claims := jwt.RegisteredClaims{
		Issuer:    clientID,
		Subject:   "",
		Audience:  nil,
		IssuedAt:  jwt.NewNumericDate(now.Add(-clockSkew)),
		NotBefore: nil,
		ExpiresAt: jwt.NewNumericDate(now.Add(jwtLifetime)),
		ID:        "",
	}

	signed, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(rsaKey)
	if err != nil {
		return port.SecretValue{}, "", &port.SecretError{
			Code:    port.SecretInternal,
			Detail:  "could not sign JWT",
			Granted: false,
		}
	}

	signedBytes := []byte(signed)
	defer clear(signedBytes)

	return port.NewSecretValue(signedBytes), clientID, nil
}
