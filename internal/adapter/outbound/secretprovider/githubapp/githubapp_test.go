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
)

var errBadAlg = errors.New("unexpected signing method")

func genRSA(t *testing.T, bits int) *rsa.PrivateKey {
	t.Helper()

	k, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}

	return k
}

func makePEM(kind string, hdr map[string]string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: kind, Headers: hdr, Bytes: der})
}

func pkcs8(t *testing.T, key any) []byte {
	t.Helper()

	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal PKCS #8 key: %v", err)
	}

	return makePEM("PRIVATE KEY", nil, der)
}

func join(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

func noLeak(t *testing.T, text string, secrets ...string) {
	t.Helper()

	for _, s := range secrets {
		if s != "" && strings.Contains(text, s) {
			t.Errorf("output leaked secret material")
		}
	}
}

func assertInvalid(t *testing.T, err error, raw string) {
	t.Helper()

	got, ok := errors.AsType[*port.SecretError](err)
	if !ok || got == nil {
		t.Fatalf("error = %T (%v), want *port.SecretError", err, err)
	}

	if got.Code != port.SecretValueInvalid || got.Granted {
		t.Errorf("error = %+v, want %q, Granted=false", got, port.SecretValueInvalid)
	}

	noLeak(t, fmt.Sprintf("%v %+v %#v", err, err, err), raw, "BEGIN", "PRIVATE KEY")
}

func verifyJWT(t *testing.T, tok string, pub *rsa.PublicKey, now time.Time) {
	t.Helper()

	var claims jwt.RegisteredClaims

	parsed, err := jwt.ParseWithClaims(tok, &claims, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodRS256 {
			return nil, errBadAlg
		}

		return pub, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithTimeFunc(func() time.Time { return now }), jwt.WithIssuer(testClientID))
	if err != nil || parsed == nil || !parsed.Valid ||
		claims.IssuedAt == nil || claims.ExpiresAt == nil {
		t.Fatalf("JWT verification failed: %v", err)
	}

	if !claims.IssuedAt.Equal(now.Add(-60*time.Second)) ||
		!claims.ExpiresAt.Equal(now.Add(5*time.Minute)) ||
		claims.ExpiresAt.Sub(claims.IssuedAt.Time) > 10*time.Minute {
		t.Errorf("unexpected times: iat=%v exp=%v", claims.IssuedAt, claims.ExpiresAt)
	}
}

func checkValid(t *testing.T, key *rsa.PrivateKey, data []byte, now time.Time) {
	t.Helper()

	enc, err := githubapp.Encode(testClientID, port.NewSecretValue(data))
	if err != nil {
		t.Fatalf("Encode() error = %v", err)
	}

	trimmed := string(bytes.TrimSpace(data))
	noLeak(t, fmt.Sprintf("%s %+v %#v", enc, enc, enc), trimmed, testClientID, "BEGIN")

	rawJSON := enc.Reveal()
	defer clear(rawJSON)

	var fields map[string]string

	err = json.Unmarshal(rawJSON, &fields)
	if err != nil || len(fields) != 2 || fields[clientIDKey] != testClientID ||
		fields[pemKey] == "" {
		t.Fatalf("unexpected JSON: err=%v len=%d", err, len(fields))
	}

	tok, id, err := githubapp.Sign(enc, now)
	if err != nil || id != testClientID {
		t.Fatalf("Sign() id=%q err=%v", id, err)
	}

	rawJWT := tok.Reveal()
	defer clear(rawJWT)

	noLeak(t, fmt.Sprintf("%s %+v %#v", tok, tok, tok), string(rawJWT), trimmed)
	verifyJWT(t, string(rawJWT), &key.PublicKey, now)
}

func TestEncodeAndSignValidKeys(t *testing.T) {
	t.Parallel()

	key := genRSA(t, 2048)
	pem1, pem8 := makePEM(pkcs1Type, nil, x509.MarshalPKCS1PrivateKey(key)), pkcs8(t, key)
	now := time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC)
	tests := map[string][]byte{
		"PKCS #1":                 pem1,
		"PKCS #8":                 pem8,
		"PKCS #1 with whitespace": join([]byte("\n\t "), pem1, []byte(" \r\n")),
		"PKCS #8 with whitespace": join([]byte(" \r\n"), pem8, []byte("\t\n")),
		"PKCS #1 with CRLF":       bytes.ReplaceAll(pem1, []byte("\n"), []byte("\r\n")),
	}

	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkValid(t, key, data, now)
		})
	}
}

type badCase struct {
	id  string
	raw []byte
}

func badEncodeCases(t *testing.T, key *rsa.PrivateKey, pem1 []byte) map[string]badCase {
	t.Helper()

	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate EC key: %v", err)
	}

	ecDER, err := x509.MarshalECPrivateKey(ecKey)
	if err != nil {
		t.Fatalf("marshal EC key: %v", err)
	}

	enc := map[string]string{"Proc-Type": "4,ENCRYPTED", "DEK-Info": "AES-128-CBC,00112233"}
	der := x509.MarshalPKCS1PrivateKey(key)
	small := makePEM(pkcs1Type, nil, x509.MarshalPKCS1PrivateKey(genRSA(t, 1024)))
	hdr := map[string]string{"Comment": "canary"}
	badBegin := join([]byte("-----BEGIN RSA PRIVATE KEY-----x\n"), pem1)
	encP8 := makePEM("ENCRYPTED PRIVATE KEY", nil, []byte("canary"))

	return map[string]badCase{
		"empty":         {testClientID, nil},
		"whitespace":    {testClientID, []byte("  \t\r\n  ")},
		"not PEM":       {testClientID, []byte("canary-not-pem")},
		"wrong type":    {testClientID, makePEM("CERTIFICATE", nil, []byte("canary"))},
		"corrupt DER":   {testClientID, makePEM(pkcs1Type, nil, []byte("canary"))},
		"junk before":   {testClientID, join([]byte("junk-canary\n"), pem1)},
		"junk after":    {testClientID, join(pem1, []byte("junk-canary\n"))},
		"bad begin":     {testClientID, badBegin},
		"two blocks":    {testClientID, join(pem1, pem1)},
		"enc PKCS #1":   {testClientID, makePEM(pkcs1Type, enc, der)},
		"enc PKCS #8":   {testClientID, encP8},
		"PEM header":    {testClientID, makePEM(pkcs1Type, hdr, der)},
		"EC PKCS #1":    {testClientID, makePEM("EC PRIVATE KEY", nil, ecDER)},
		"EC PKCS #8":    {testClientID, pkcs8(t, ecKey)},
		"under 2048":    {testClientID, small},
		"oversized":     {testClientID, bytes.Repeat([]byte("A"), 33<<10)},
		"empty id":      {"", pem1},
		"whitespace id": {"  " + testClientID, pem1},
		"control id":    {"Iv1\nbad", pem1},
	}
}

//nolint:paralleltest // Captures the global default slog logger to assert no leaks.
func TestEncodeRejectsInvalidInputs(t *testing.T) {
	key := genRSA(t, 2048)
	pem1 := makePEM(pkcs1Type, nil, x509.MarshalPKCS1PrivateKey(key))
	cases := badEncodeCases(t, key, pem1)

	var logs bytes.Buffer

	prev := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := githubapp.Encode(tc.id, port.NewSecretValue(tc.raw))
			assertInvalid(t, err, string(tc.raw))
		})
	}

	noLeak(t, logs.String(), string(bytes.TrimSpace(pem1)), "canary", "BEGIN")
}

func TestSignRejectsMalformedStoredValues(t *testing.T) {
	t.Parallel()

	pem1 := string(makePEM(pkcs1Type, nil, x509.MarshalPKCS1PrivateKey(genRSA(t, 2048))))
	small := string(makePEM(pkcs1Type, nil, x509.MarshalPKCS1PrivateKey(genRSA(t, 1024))))
	now := time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC)
	marshal := func(m map[string]string) []byte {
		t.Helper()

		b, err := json.Marshal(m)
		if err != nil {
			t.Fatalf("marshal JSON: %v", err)
		}

		return b
	}
	entry := func(v string) []byte {
		return marshal(map[string]string{clientIDKey: testClientID, pemKey: v})
	}
	extra := map[string]string{clientIDKey: testClientID, pemKey: pem1, "extra": "canary"}
	tests := map[string][]byte{
		"empty":           nil,
		"not JSON":        []byte("not-json-canary"),
		"unknown field":   marshal(extra),
		"trailing JSON":   join(entry(pem1), []byte("{}")),
		"missing client":  marshal(map[string]string{pemKey: pem1}),
		"missing PEM":     marshal(map[string]string{clientIDKey: testClientID}),
		"corrupt PEM":     entry("not-pem-canary"),
		"small RSA key":   entry(small),
		"oversized value": bytes.Repeat([]byte("{"), 33<<10),
		"invalid DER":     entry(string(makePEM(pkcs1Type, nil, []byte("bad-canary")))),
	}

	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := githubapp.Sign(port.NewSecretValue(raw), now)
			assertInvalid(t, err, string(raw))
		})
	}
}
