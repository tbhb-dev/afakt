// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package githubapp parses GitHub App private keys and signs App JWTs.
package githubapp

import (
	"bytes"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/golang-jwt/jwt/v5"

	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	maxValueBytes = 32 << 10
	minKeyBits    = 2048
	pemTypePKCS1  = "RSA PRIVATE KEY"
	pemTypePKCS8  = "PRIVATE KEY"
	// clockSkew backdates iat so a host clock slightly ahead of GitHub is accepted.
	clockSkew = 60 * time.Second
	// jwtLifetime keeps exp well inside GitHub's 10-minute maximum.
	jwtLifetime = 5 * time.Minute
)

type storedKey struct {
	ClientID string `json:"client_id"` //nolint:tagliatelle // Stored secret JSON contract.
	PEM      string `json:"pem"`
}

// Encode checks clientID and the PEM-encoded RSA private key inside key, then
// returns a redacted SecretValue holding {"client_id":"...","pem":"..."}.
// Every error is a *port.SecretError that never quotes input bytes.
func Encode(clientID string, key port.SecretValue) (port.SecretValue, error) {
	if !validClientID(clientID) {
		return port.SecretValue{}, errCode(port.SecretValueInvalid, "client ID is invalid")
	}

	raw := key.Reveal()
	defer clear(raw)

	trimmed, err := validatePEM(raw)
	if err != nil {
		return port.SecretValue{}, err
	}

	_, err = parseAndSign(trimmed, "", time.Time{}, false)
	if err != nil {
		return port.SecretValue{}, err
	}

	encoded, err := json.Marshal(storedKey{ClientID: clientID, PEM: string(trimmed)})
	if err != nil {
		return port.SecretValue{}, errCode(port.SecretInternal, "could not encode secret value")
	}
	defer clear(encoded)

	if len(encoded) > maxValueBytes {
		return port.SecretValue{}, errCode(port.SecretValueInvalid, "secret value is too large")
	}

	return port.NewSecretValue(encoded), nil
}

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

	signed, err := parseAndSign(trimmed, clientID, now, true)
	if err != nil {
		return port.SecretValue{}, "", err
	}

	signedBytes := []byte(signed)
	defer clear(signedBytes)

	return port.NewSecretValue(signedBytes), clientID, nil
}

// decodePayload reads {"client_id":"...","pem":"..."} strictly from raw.
// Callers must clear the returned PEM slice. Go's encoding/json decodes strings
// onto the heap where they cannot be wiped until garbage collection.
func decodePayload(raw []byte) (string, []byte, error) {
	if len(raw) > maxValueBytes {
		return "", nil, errCode(port.SecretValueInvalid, "secret value is too large")
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	var payload storedKey

	err := decoder.Decode(&payload)
	if err != nil {
		return "", nil, errCode(port.SecretValueInvalid, "secret value is not valid JSON")
	}

	var trailing any

	err = decoder.Decode(&trailing)
	if !errors.Is(err, io.EOF) {
		return "", nil, errCode(port.SecretValueInvalid, "secret value has trailing data")
	}

	if !validClientID(payload.ClientID) {
		return "", nil, errCode(port.SecretValueInvalid, "client ID is invalid")
	}

	return payload.ClientID, []byte(payload.PEM), nil
}

func validatePEM(raw []byte) ([]byte, error) {
	if len(raw) > maxValueBytes {
		return nil, errCode(port.SecretValueInvalid, "key is too large")
	}

	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errCode(port.SecretValueInvalid, "key is empty")
	}

	block, rest := pem.Decode(trimmed)
	if block == nil {
		return nil, errCode(port.SecretValueInvalid, "key is not PEM")
	}
	defer clear(block.Bytes)

	if block.Type != pemTypePKCS1 && block.Type != pemTypePKCS8 {
		return nil, errCode(port.SecretValueInvalid, "key has an unsupported PEM type")
	}

	if len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errCode(port.SecretValueInvalid, "key must be one unencrypted PEM block")
	}

	begin := []byte("-----BEGIN " + block.Type + "-----")
	end := []byte("-----END " + block.Type + "-----")
	first, _, _ := bytes.Cut(trimmed, []byte("\n"))

	if !bytes.Equal(bytes.TrimSuffix(first, []byte("\r")), begin) ||
		!bytes.HasSuffix(trimmed, end) {
		return nil, errCode(port.SecretValueInvalid, "key has unexpected text around PEM block")
	}

	return trimmed, nil
}

func parseAndSign(pemBytes []byte, clientID string, now time.Time, sign bool) (string, error) {
	rsaKey, err := jwt.ParseRSAPrivateKeyFromPEM(pemBytes)
	if err != nil {
		return "", errCode(port.SecretValueInvalid, "key is not a valid RSA private key")
	}

	if rsaKey.N == nil || rsaKey.N.BitLen() < minKeyBits {
		return "", errCode(port.SecretValueInvalid, "key must be at least 2048 bits")
	}

	if !sign {
		return "", nil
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
		return "", errCode(port.SecretInternal, "could not sign JWT")
	}

	return signed, nil
}

func validClientID(id string) bool {
	return id != "" && strings.TrimSpace(id) == id && !strings.ContainsFunc(id, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
}

func errCode(code port.SecretCode, detail string) error {
	return &port.SecretError{Code: code, Detail: detail, Granted: false}
}
