// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"errors"
	"math/big"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

func certificate(tb testing.TB) *x509.Certificate {
	tb.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		tb.Fatal(err)
	}

	template := new(x509.Certificate)
	template.SerialNumber, template.NotAfter = big.NewInt(1), time.Now().Add(time.Hour)
	template.IsCA, template.BasicConstraintsValid = true, true
	template.KeyUsage = x509.KeyUsageCertSign

	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		tb.Fatal(err)
	}

	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		tb.Fatal(err)
	}

	return parsed
}

// checkDocument checks the JSON of a bundle with two authorities and the number 7.
func checkDocument(tb testing.TB, data []byte) {
	tb.Helper()

	var document map[string]any

	err := json.Unmarshal(data, &document)
	if err != nil {
		tb.Fatal(err)
	}

	keys, listed := document["keys"].([]any)
	if !listed || len(keys) != 2 || document["spiffe_sequence"] != 7.0 {
		tb.Fatalf("got %s", data)
	}

	first, object := keys[0].(map[string]any)
	if !object || first["use"] != "x509-svid" {
		tb.Errorf("got %s", data)
	}
}

func TestBundleBothWays(t *testing.T) {
	t.Parallel()

	prod := prodTrustDomain(t)
	authorities := []*x509.Certificate{certificate(t), certificate(t)}

	bundle, err := spiffe.NewBundle(prod, 7, authorities...)
	if err != nil {
		t.Fatal(err)
	}

	data, err := bundle.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	checkDocument(t, data)

	read, err := spiffe.ParseBundle(prod, data)
	if err != nil {
		t.Fatal(err)
	}

	got := read.Authorities()
	if read.TrustDomain() != prod || read.Sequence() != 7 || len(got) != 2 ||
		!got[0].Equal(authorities[0]) || !got[1].Equal(authorities[1]) {
		t.Errorf("read %s, %d with %d authorities", read.TrustDomain(), read.Sequence(), len(got))
	}
}

func TestInvalidBundles(t *testing.T) {
	t.Parallel()

	prod := prodTrustDomain(t)

	bundle, err := spiffe.NewBundle(prod, 1, certificate(t))
	if err != nil {
		t.Fatal(err)
	}

	data, err := bundle.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	var fields map[string]any

	err = json.Unmarshal(data, &fields)
	if err != nil {
		t.Fatal(err)
	}

	delete(fields, "spiffe_sequence")

	unnumbered, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}

	for name, value := range map[string]string{
		"not JSON": "{", "no keys": `{"spiffe_sequence":1}`, "empty": `{"spiffe_sequence":1,"keys":[]}`,
		"no sequence": string(unnumbered),
	} {
		_, err := spiffe.ParseBundle(prod, []byte(value))
		if !errors.Is(err, spiffe.ErrBundle) {
			t.Errorf("%s: got %v", name, err)
		}
	}

	for name, call := range map[string]func() (spiffe.Bundle, error){
		"no authority": func() (spiffe.Bundle, error) { return spiffe.NewBundle(prod, 1) },
		"nil":          func() (spiffe.Bundle, error) { return spiffe.NewBundle(prod, 1, nil) },
		"no domain": func() (spiffe.Bundle, error) {
			return spiffe.NewBundle(spiffe.TrustDomain{}, 1, certificate(t))
		},
	} {
		_, err := call()
		if !errors.Is(err, spiffe.ErrBundle) {
			t.Errorf("%s: got %v", name, err)
		}
	}

	var zero spiffe.Bundle

	_, err = zero.Marshal()
	if !errors.Is(err, spiffe.ErrBundle) {
		t.Errorf("the zero bundle: got %v", err)
	}
}
