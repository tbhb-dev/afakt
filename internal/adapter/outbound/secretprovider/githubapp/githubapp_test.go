// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package githubapp_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/githubapp"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	testClientID = "Iv23liTestClientID"
	clientIDKey  = "client_id"
	pemKey       = "pem"
	pkcs1Type    = "RSA PRIVATE KEY"
	pkcs8Type    = "PRIVATE KEY"
)

var errUnexpectedMethod = errors.New("unexpected signing method")

func generateRSAKey(t *testing.T, bits int) *rsa.PrivateKey {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}

	return key
}

func wrapPEM(blockType string, headers map[string]string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: blockType, Headers: headers, Bytes: der})
}

func pkcs1PEM(key *rsa.PrivateKey) []byte {
	return wrapPEM(pkcs1Type, nil, x509.MarshalPKCS1PrivateKey(key))
}

func pkcs8PEM(t *testing.T, key any) []byte {
	t.Helper()

	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal PKCS #8 key: %v", err)
	}

	return wrapPEM(pkcs8Type, nil, der)
}

func joinBytes(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()

	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal JSON: %v", err)
	}

	return data
}

func assertNoLeak(t *testing.T, text string, secrets ...string) {
	t.Helper()

	for _, secret := range secrets {
		if secret != "" && strings.Contains(text, secret) {
			t.Errorf("output leaked secret material")
		}
	}
}

func assertInvalidError(t *testing.T, err error, rawInput string) {
	t.Helper()

	secretErr, ok := errors.AsType[*port.SecretError](err)
	if !ok || secretErr == nil {
		t.Fatalf("error = %T (%v), want *port.SecretError", err, err)
	}

	if secretErr.Code != port.SecretValueInvalid || secretErr.Granted {
		t.Errorf(
			"error = %+v, want code %q with Granted=false",
			secretErr, port.SecretValueInvalid,
		)
	}

	assertNoLeak(t, fmt.Sprintf("%v %+v %#v", err, err, err), rawInput, "BEGIN", pkcs8Type)
}

func verifyJWT(t *testing.T, tokenStr string, pub *rsa.PublicKey, now time.Time) {
	t.Helper()

	var claims jwt.RegisteredClaims

	parsed, err := jwt.ParseWithClaims(tokenStr, &claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodRS256 {
			return nil, errUnexpectedMethod
		}

		return pub, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithTimeFunc(func() time.Time { return now }),
		jwt.WithIssuer(testClientID),
	)
	if err != nil || parsed == nil || !parsed.Valid {
		t.Fatalf("JWT verification failed: %v", err)
	}

	if claims.IssuedAt == nil || claims.ExpiresAt == nil {
		t.Fatalf("missing iat/exp claims: iat=%v exp=%v", claims.IssuedAt, claims.ExpiresAt)
	}

	wantIat, wantExp := now.Add(-60*time.Second), now.Add(5*time.Minute)
	if !claims.IssuedAt.Equal(wantIat) || !claims.ExpiresAt.Equal(wantExp) {
		t.Errorf(
			"iat=%v exp=%v, want iat=%v exp=%v",
			claims.IssuedAt, claims.ExpiresAt, wantIat, wantExp,
		)
	}

	if claims.ExpiresAt.Sub(claims.IssuedAt.Time) > 10*time.Minute {
		t.Errorf("lifetime exceeds GitHub 10m limit")
	}
}

func checkValidKey(t *testing.T, rsaKey *rsa.PrivateKey, pemData []byte, now time.Time) {
	t.Helper()

	encoded, err := githubapp.Encode(testClientID, port.NewSecretValue(pemData))
	if err != nil {
		t.Fatalf("Encode() error = %v", err)
	}

	assertNoLeak(t, fmt.Sprintf("%s %v %+v %#v", encoded, encoded, encoded, encoded),
		string(bytes.TrimSpace(pemData)), testClientID, "BEGIN")

	rawJSON := encoded.Reveal()
	defer clear(rawJSON)

	var fields map[string]string

	err = json.Unmarshal(rawJSON, &fields)
	if err != nil || len(fields) != 2 ||
		fields[clientIDKey] != testClientID || fields[pemKey] == "" {
		t.Fatalf("unexpected stored JSON: err=%v len=%d", err, len(fields))
	}

	tokenValue, clientID, err := githubapp.Sign(encoded, now)
	if err != nil || clientID != testClientID {
		t.Fatalf("Sign() clientID=%q err=%v", clientID, err)
	}

	rawJWT := tokenValue.Reveal()
	defer clear(rawJWT)

	assertNoLeak(t, fmt.Sprintf("%s %v %+v %#v", tokenValue, tokenValue, tokenValue, tokenValue),
		string(rawJWT), string(bytes.TrimSpace(pemData)))
	verifyJWT(t, string(rawJWT), &rsaKey.PublicKey, now)
}

func TestEncodeAndSignValidKeys(t *testing.T) {
	t.Parallel()

	rsaKey := generateRSAKey(t, 2048)
	pkcs1, pkcs8 := pkcs1PEM(rsaKey), pkcs8PEM(t, rsaKey)
	now := time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC)
	tests := map[string][]byte{
		"PKCS #1":                       pkcs1,
		"PKCS #8":                       pkcs8,
		"PKCS #1 with outer whitespace": joinBytes([]byte("\n\t "), pkcs1, []byte(" \r\n")),
		"PKCS #8 with outer whitespace": joinBytes([]byte(" \r\n"), pkcs8, []byte("\t\n")),
		"PKCS #1 with CRLF endings":     bytes.ReplaceAll(pkcs1, []byte("\n"), []byte("\r\n")),
	}

	for name, pemData := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkValidKey(t, rsaKey, pemData, now)
		})
	}
}

type invalidCase struct {
	clientID string
	input    []byte
}

func invalidEncodeCases(
	t *testing.T, rsaKey *rsa.PrivateKey, pkcs1 []byte,
) map[string]invalidCase {
	t.Helper()

	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate EC key: %v", err)
	}

	ecDER, err := x509.MarshalECPrivateKey(ecKey)
	if err != nil {
		t.Fatalf("marshal EC key: %v", err)
	}

	encHeaders := map[string]string{
		"Proc-Type": "4,ENCRYPTED",
		"DEK-Info":  "AES-128-CBC,0011223344556677",
	}
	commentHeaders := map[string]string{"Comment": "canary-3a2b"}
	rsaDER := x509.MarshalPKCS1PrivateKey(rsaKey)

	badPrefix := joinBytes([]byte("-----BEGIN RSA PRIVATE KEY-----x\n"), pkcs1)
	wrongType := wrapPEM("CERTIFICATE", nil, []byte("canary-cert-7d6c"))
	corruptDER := wrapPEM(pkcs1Type, nil, []byte("canary-corrupt-5b4a"))
	encPKCS8 := wrapPEM("ENCRYPTED PRIVATE KEY", nil, []byte("canary-enc"))

	return map[string]invalidCase{
		"empty":                 {testClientID, nil},
		"whitespace only":       {testClientID, []byte("  \t\r\n  ")},
		"not PEM":               {testClientID, []byte("canary-not-pem-1234")},
		"wrong PEM type":        {testClientID, wrongType},
		"corrupt DER":           {testClientID, corruptDER},
		"junk before block":     {testClientID, joinBytes([]byte("junk-before-canary\n"), pkcs1)},
		"junk after block":      {testClientID, joinBytes(pkcs1, []byte("junk-after-canary\n"))},
		"bad begin line prefix": {testClientID, badPrefix},
		"two blocks":            {testClientID, joinBytes(pkcs1, pkcs1)},
		"encrypted PKCS #1":     {testClientID, wrapPEM(pkcs1Type, encHeaders, rsaDER)},
		"encrypted PKCS #8":     {testClientID, encPKCS8},
		"PEM header present":    {testClientID, wrapPEM(pkcs1Type, commentHeaders, rsaDER)},
		"EC key PKCS #1":        {testClientID, wrapPEM("EC PRIVATE KEY", nil, ecDER)},
		"EC key PKCS #8":        {testClientID, pkcs8PEM(t, ecKey)},
		"RSA under 2048 bit":    {testClientID, pkcs1PEM(generateRSAKey(t, 1024))},
		"oversized input":       {testClientID, bytes.Repeat([]byte("A"), 33<<10)},
		"empty client ID":       {"", pkcs1},
		"whitespace client ID":  {"  " + testClientID, pkcs1},
		"control char clientID": {"Iv1\nbad", pkcs1},
	}
}

//nolint:paralleltest // Captures the global default slog logger to assert no leaks.
func TestEncodeRejectsInvalidInputs(t *testing.T) {
	rsaKey := generateRSAKey(t, 2048)
	pkcs1 := pkcs1PEM(rsaKey)
	cases := invalidEncodeCases(t, rsaKey, pkcs1)

	var logs bytes.Buffer

	previous := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, encodeErr := githubapp.Encode(tc.clientID, port.NewSecretValue(tc.input))
			assertInvalidError(t, encodeErr, string(tc.input))
		})
	}

	assertNoLeak(t, logs.String(), string(bytes.TrimSpace(pkcs1)), "canary", "BEGIN")
}

func TestSignRejectsMalformedStoredValues(t *testing.T) {
	t.Parallel()

	pkcs1 := string(pkcs1PEM(generateRSAKey(t, 2048)))
	smallKey := string(pkcs1PEM(generateRSAKey(t, 1024)))
	now := time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC)
	badDER := string(wrapPEM(pkcs1Type, nil, []byte("bad-canary-7788")))
	entry := func(pemVal string) []byte {
		return mustJSON(t, map[string]string{clientIDKey: testClientID, pemKey: pemVal})
	}
	extra := map[string]string{clientIDKey: testClientID, pemKey: pkcs1, "extra": "canary"}
	tests := map[string][]byte{
		"empty":           nil,
		"not JSON":        []byte("not-json-canary-1122"),
		"unknown field":   mustJSON(t, extra),
		"trailing JSON":   joinBytes(entry(pkcs1), []byte("{}")),
		"missing client":  mustJSON(t, map[string]string{pemKey: pkcs1}),
		"missing PEM":     mustJSON(t, map[string]string{clientIDKey: testClientID}),
		"corrupt PEM":     entry("not-pem-canary-5566"),
		"small RSA key":   entry(smallKey),
		"oversized value": bytes.Repeat([]byte("{"), 33<<10),
		"invalid RSA DER": entry(badDER),
	}

	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := githubapp.Sign(port.NewSecretValue(raw), now)
			assertInvalidError(t, err, string(raw))
		})
	}
}
