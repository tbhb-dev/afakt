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
	"unicode"

	"github.com/golang-jwt/jwt/v5"

	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	maxValueBytes = 32 << 10
	minKeyBits    = 2048
	pemTypePKCS1  = "RSA PRIVATE KEY"
	pemTypePKCS8  = "PRIVATE KEY"
)

type storedKey struct {
	ClientID string `json:"client_id"` //nolint:tagliatelle // Matches the stored secret JSON contract.
	PEM      string `json:"pem"`
}

// Encode checks clientID and the PEM-encoded RSA private key inside key, then
// returns a redacted SecretValue holding {"client_id":"...","pem":"..."}.
// Every error is a *port.SecretError that never quotes input bytes.
func Encode(clientID string, key port.SecretValue) (port.SecretValue, error) {
	if !validClientID(clientID) {
		return port.SecretValue{}, errInvalid("client ID is invalid")
	}

	raw := key.Reveal()
	defer clear(raw)

	trimmed, err := validatePEM(raw)
	if err != nil {
		return port.SecretValue{}, err
	}

	rsaKey, err := jwt.ParseRSAPrivateKeyFromPEM(trimmed)
	if err != nil {
		return port.SecretValue{}, errInvalid("key is not a valid RSA private key")
	}

	if rsaKey.N == nil || rsaKey.N.BitLen() < minKeyBits {
		return port.SecretValue{}, errInvalid("key must be at least 2048 bits")
	}

	encoded, err := json.Marshal(storedKey{ClientID: clientID, PEM: string(trimmed)})
	if err != nil {
		return port.SecretValue{}, &port.SecretError{
			Code:    port.SecretInternal,
			Detail:  "could not encode secret value",
			Granted: false,
		}
	}
	defer clear(encoded)

	if len(encoded) > maxValueBytes {
		return port.SecretValue{}, errInvalid("secret value is too large")
	}

	return port.NewSecretValue(encoded), nil
}

// decodePayload reads {"client_id":"...","pem":"..."} strictly from raw.
// Callers must clear the returned PEM byte slice. Go's encoding/json decodes
// JSON strings into immutable heap strings that cannot be wiped until GC.
func decodePayload(raw []byte) (string, []byte, error) {
	if len(raw) > maxValueBytes {
		return "", nil, errInvalid("secret value is too large")
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	var payload storedKey

	err := decoder.Decode(&payload)
	if err != nil {
		return "", nil, errInvalid("secret value is not valid JSON")
	}

	var trailing any

	err = decoder.Decode(&trailing)
	if !errors.Is(err, io.EOF) {
		return "", nil, errInvalid("secret value has trailing data")
	}

	if !validClientID(payload.ClientID) {
		return "", nil, errInvalid("client ID is invalid")
	}

	return payload.ClientID, []byte(payload.PEM), nil
}

func validatePEM(raw []byte) ([]byte, error) {
	if len(raw) > maxValueBytes {
		return nil, errInvalid("key is too large")
	}

	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errInvalid("key is empty")
	}

	block, rest := pem.Decode(trimmed)
	if block == nil {
		return nil, errInvalid("key is not PEM")
	}
	defer clear(block.Bytes)

	if block.Type != pemTypePKCS1 && block.Type != pemTypePKCS8 {
		return nil, errInvalid("key has an unsupported PEM type")
	}

	if len(block.Headers) != 0 {
		return nil, errInvalid("key must not have PEM headers")
	}

	if len(bytes.TrimSpace(rest)) != 0 {
		return nil, errInvalid("key must contain one PEM block")
	}

	if !hasExactBoundaries(trimmed, block.Type) {
		return nil, errInvalid("key has unexpected text around the PEM block")
	}

	return trimmed, nil
}

func hasExactBoundaries(trimmed []byte, blockType string) bool {
	begin := []byte("-----BEGIN " + blockType + "-----")
	end := []byte("-----END " + blockType + "-----")

	firstLine, _, _ := bytes.Cut(trimmed, []byte("\n"))
	firstLine = bytes.TrimSuffix(firstLine, []byte("\r"))

	return bytes.Equal(firstLine, begin) && bytes.HasSuffix(trimmed, end)
}

func validClientID(clientID string) bool {
	if clientID == "" || strings.TrimSpace(clientID) != clientID {
		return false
	}

	for _, ch := range clientID {
		if unicode.IsSpace(ch) || unicode.IsControl(ch) {
			return false
		}
	}

	return true
}

func errInvalid(detail string) error {
	return &port.SecretError{
		Code:    port.SecretValueInvalid,
		Detail:  detail,
		Granted: false,
	}
}
