// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"crypto/rand"
	"crypto/x509"
	"errors"
	"math/big"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
)

type stubIssuer struct {
	issuer

	bundle identity.Bundle
}

func (s stubIssuer) Bundle() (identity.Bundle, error) { return s.bundle, nil }

func testAuthority(t *testing.T, domain string) authority {
	t.Helper()

	key := newKey(t)

	uri, err := url.Parse("spiffe://" + domain)
	if err != nil {
		t.Fatal(err)
	}

	template := new(x509.Certificate)
	template.SerialNumber = big.NewInt(1)
	template.NotBefore = time.Now().Add(-time.Hour)
	template.NotAfter = time.Now().Add(time.Hour)
	template.IsCA, template.BasicConstraintsValid = true, true
	template.KeyUsage = x509.KeyUsageCertSign
	template.URIs = []*url.URL{uri}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	return authority{issuer: stubIssuer{issuer: nil, bundle: identity.Bundle{
		TrustDomain: domain,
		Sequence:    1,
		Authorities: []*x509.Certificate{cert},
	}}}
}

// authority.paste produces a string that joinstring.Parse accepts, and refuses every
// malformed origin, bundle, empty token, and string over 16 KiB without quoting secrets.
func TestAuthorityPaste(t *testing.T) {
	t.Parallel()

	const (
		domain     = "prod.example.com"
		madeUpJoin = "made-up-worker-join-value"
		goodURL    = "https://worker-api.example.com:9440"
	)

	trust := testAuthority(t, domain)

	goodBundle, err := trust.TrustBundle(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	paste := trust.paste(workloads.WorkerJoinPrefix, goodURL)

	text, err := paste(secrets.NewBytes([]byte(madeUpJoin)), goodBundle)
	if err != nil {
		t.Fatalf("paste valid: %v", err)
	}

	parsed, err := joinstring.Parse(workloads.WorkerJoinPrefix, text)
	if err != nil || parsed.Address != goodURL || parsed.TrustDomain != domain ||
		parsed.JoinToken.Reveal() != madeUpJoin {
		t.Fatalf("parse pasted: %+v, %v", parsed, err)
	}

	for name, test := range map[string]struct {
		origin string
		token  string
		bundle []byte
	}{
		"http origin":      {"http://example.com", madeUpJoin, goodBundle},
		"userinfo":         {"https://user@example.com", madeUpJoin, goodBundle},
		"path":             {"https://example.com/v1", madeUpJoin, goodBundle},
		"query":            {"https://example.com?a=b", madeUpJoin, goodBundle},
		"fragment":         {"https://example.com#a", madeUpJoin, goodBundle},
		"non-ASCII":        {"https://exämple.com", madeUpJoin, goodBundle},
		"bidi override":    {"https://ex\u202eample.com", madeUpJoin, goodBundle},
		"address too long": {"https://good.example." + strings.Repeat("a", 260), madeUpJoin, goodBundle},
		"empty bundle":     {goodURL, madeUpJoin, []byte(`{}`)},
		"broken bundle":    {goodURL, madeUpJoin, []byte(`not json`)},
		"nil bundle":       {goodURL, madeUpJoin, nil},
		"empty token":      {goodURL, "", goodBundle},
		"over 16 KiB":      {goodURL, strings.Repeat("t", 13_000), goodBundle},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkPasteRefusal(t, trust, test.origin, test.token, test.bundle)
		})
	}
}

func checkPasteRefusal(
	t *testing.T, trust authority, origin, token string, bundle []byte,
) {
	t.Helper()

	paste := trust.paste(workloads.WorkerJoinPrefix, origin)

	got, err := paste(secrets.NewBytes([]byte(token)), bundle)
	if got != "" || !errors.Is(err, joinstring.ErrInvalid) {
		t.Fatalf("paste = %q, %v; want ErrInvalid", got, err)

		return
	}

	if token != "" && err != nil &&
		strings.Contains(err.Error(), token[:min(len(token), 16)]) {
		t.Errorf("error leaked token: %v", err)
	}
}

// Any origin that joinstring.Encode or worker join refuses is refused when the server
// loads its settings, naming the setting.
func TestOriginSettingsRefuseUnpasteable(t *testing.T) {
	t.Parallel()

	badOrigins := []string{
		"https://exämple.com",
		"https://ex\u202eample.com",
		"https://a!b.example",
		"https://a%20b.example",
		"https://[fe80::1%25eth0]:8443",
		"https://example.com:000443",
		"https://good.example." + strings.Repeat("a", 260),
	}

	for _, flag := range []string{workerAPIOriginFlag, workloadAPIOriginFlag, afAPIOriginFlag} {
		key := "server." + strings.ReplaceAll(flag, "-", "_")

		for _, origin := range badOrigins {
			_, err := loadWithEnv([]string{testDataDirFlag(), "--" + flag + "=" + origin}, nil)
			if !errors.Is(err, errAPIOrigin) || !strings.Contains(err.Error(), key) {
				t.Errorf("%s=%q: got %v, want %v naming %s", flag, origin, err, errAPIOrigin, key)
			}
		}
	}
}
