// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// The request is for a new key for ECDSA with P-256, has no name, and shows neither.
func TestNewRequest(t *testing.T) {
	t.Parallel()

	key, request, err := spiffe.NewRequest()
	_, again, errAgain := spiffe.NewRequest()

	err = errors.Join(err, errAgain)
	if err != nil || request.Reveal() == again.Reveal() {
		t.Fatal(err)
	}

	parsed := parseRequest(t, request.Reveal())

	public, ok := parsed.PublicKey.(*ecdsa.PublicKey)
	if !ok || public.Curve != elliptic.P256() {
		t.Errorf("a key for %v", parsed.PublicKeyAlgorithm)
	}

	if parsed.CheckSignature() != nil || parsed.Subject.String() != "" || len(parsed.URIs) != 0 {
		t.Errorf("a request by %q with %v", parsed.Subject, parsed.URIs)
	}

	if got := fmt.Sprintf("%v %+v %#v", key, request, key); strings.Contains(got, "PRIVATE") ||
		strings.Count(got, "[secret]") != 3 {
		t.Error(got)
	}
}

func parseRequest(t *testing.T, text string) x509.CertificateRequest {
	t.Helper()

	var none x509.CertificateRequest

	block, rest := pem.Decode([]byte(text))
	if block == nil || block.Type != "CERTIFICATE REQUEST" || len(rest) != 0 {
		t.Fatal("not one request in PEM")

		return none
	}

	parsed, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || parsed == nil {
		t.Fatal(err)

		return none
	}

	return *parsed
}

const issuedFor = "spiffe://prod.example.com/workload/workload_01made0up"

func requested(t *testing.T) spiffe.ID {
	t.Helper()

	id, err := spiffe.ParseID(issuedFor)
	if err != nil {
		t.Fatal(err)
	}

	return id
}

// issue returns a certificate of the authority in PEM, and its key.
func issue(
	t *testing.T, authority *spiffetest.Authority, names []string, changes ...spiffetest.Change,
) (string, spiffe.Key) {
	t.Helper()

	made := authority.Issue(t, names, changes...)

	return inPEM(made.Certificate[0]), spiffe.NewKey(made.PrivateKey)
}

// The certificate that was asked for passes, whatever the computer's clock says.
func TestIssued(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, "prod.example.com")
	wanted := requested(t)

	for name, changes := range map[string][]spiffetest.Change{
		"now":  nil,
		"ends": {spiffetest.Ends(time.Now().Add(-time.Minute))},
		// The server's clock is a day ahead of this computer's.
		"not yet valid": {func(made *x509.Certificate) {
			made.NotBefore = time.Now().Add(24 * time.Hour)
			made.NotAfter = made.NotBefore.Add(time.Hour)
		}},
	} {
		answer, key := issue(t, authority, []string{issuedFor}, changes...)

		der, err := spiffe.Issued(answer, authority.Bundle(t), wanted, key)
		if err != nil || inPEM(der) != answer {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// refusedBy says which check refused an answer.
func refusedBy(t *testing.T, der []byte, err error) spiffe.Check {
	t.Helper()

	refusal, ok := errors.AsType[*spiffe.RefusalError](err)
	if !ok || der != nil {
		t.Errorf("not refused: %v", err)

		return ""
	}

	return refusal.Check
}

// Only the certificate that was asked for passes: of the authority, for the key, with
// the one ID.
func TestIssuedRefuses(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, "prod.example.com")
	text, key := issue(t, authority, []string{issuedFor})
	elsewhere, theirs := issue(t, spiffetest.NewAuthority(t, "prod.example.com"),
		[]string{issuedFor})
	other, _ := spiffetest.NewKey(t)

	type answer struct {
		text  string
		key   spiffe.Key
		check spiffe.Check
	}

	named := func(check spiffe.Check, names []string, changes ...spiffetest.Change) answer {
		made, ofKey := issue(t, authority, names, changes...)

		return answer{made, ofKey, check}
	}
	second := "spiffe://prod.example.com/workload/workload_01other"

	for name, given := range map[string]answer{
		"another authority": {elsewhere, theirs, spiffe.CheckCertificate},
		"another key":       {text, other, spiffe.CheckKey},
		"no key":            {text, spiffe.Key{}, spiffe.CheckKey},
		"another workload":  named(spiffe.CheckSubject, []string{second}),
		"another kind": named(spiffe.CheckSubject,
			[]string{"spiffe://prod.example.com/worker/workload_01made0up"}),
		"another trust domain": named(spiffe.CheckCertificate,
			[]string{"spiffe://other.example.com/workload/workload_01made0up"}),
		"two IDs":          named(spiffe.CheckCertificate, []string{issuedFor, second}),
		"nothing":          {"", key, spiffe.CheckForm},
		"no ID":            named(spiffe.CheckCertificate, nil),
		"an authority":     named(spiffe.CheckCertificate, []string{issuedFor}, spiffetest.MaySign),
		"two certificates": {text + text, key, spiffe.CheckForm},
		"a request": {
			strings.ReplaceAll(text, "CERTIFICATE", "CERTIFICATE REQUEST"), key, spiffe.CheckForm,
		},
		"bytes that don't parse": {inPEM([]byte("made up")), key, spiffe.CheckCertificate},
	} {
		der, err := spiffe.Issued(given.text, authority.Bundle(t), requested(t), given.key)
		if check := refusedBy(t, der, err); check != given.check {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func inPEM(der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: der}))
}

// A key that exists already gets a request of its own half, and no key gets none.
func TestNewCertificateRequest(t *testing.T) {
	t.Parallel()

	held, public := spiffetest.NewKey(t)

	request, err := spiffe.NewCertificateRequest(held)
	if err != nil {
		t.Fatal(err)
	}

	parsed := parseRequest(t, request.Reveal())
	made, isECDSA := public.(*ecdsa.PublicKey)

	if parsed.CheckSignature() != nil || !isECDSA || !made.Equal(parsed.PublicKey) ||
		parsed.Subject.String() != "" || len(parsed.URIs) != 0 {
		t.Errorf("a request by %q with %v", parsed.Subject, parsed.URIs)
	}

	request, err = spiffe.NewCertificateRequest(spiffe.Key{})
	if err == nil || request.Reveal() != "" {
		t.Errorf("a request without a key: %v", err)
	}
}

// A chain passes with the leaf of the ID and of the key first, whoever signed it.
func TestChainFor(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, "prod.example.com")
	answer, key := issue(t, authority, []string{issuedFor})
	above := inPEM(authority.Certificate.Raw)

	shown, err := spiffe.ChainFor(answer+above, requested(t), key)
	if err != nil || shown == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	if len(shown.Certificate) != 2 || inPEM(shown.Certificate[0]) != answer ||
		shown.Leaf == nil || !bytes.Equal(shown.Leaf.Raw, shown.Certificate[0]) ||
		inPEM(shown.Certificate[1]) != above || shown.PrivateKey != key.Reveal() {
		t.Error("not the chain with its key")
	}
}

// Only a leaf with exactly the ID and the public half of the key passes.
func TestChainForRefuses(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, "prod.example.com")
	answer, key := issue(t, authority, []string{issuedFor})
	second := "spiffe://prod.example.com/workload/workload_01other"
	another, anotherKey := issue(t, authority, []string{second})
	both, bothKey := issue(t, authority, []string{issuedFor, second})
	other, _ := spiffetest.NewKey(t)

	for name, given := range map[string]struct {
		chain string
		key   spiffe.Key
		check spiffe.Check
	}{
		"nothing":                {"", key, spiffe.CheckForm},
		"bytes that don't parse": {inPEM([]byte("made up")), key, spiffe.CheckCertificate},
		"another ID":             {another, anotherKey, spiffe.CheckSubject},
		"two IDs":                {both, bothKey, spiffe.CheckSubject},
		"another key":            {answer, other, spiffe.CheckKey},
		"no key":                 {answer, spiffe.Key{}, spiffe.CheckKey},
		"the leaf is second":     {another + answer, key, spiffe.CheckSubject},
	} {
		shown, err := spiffe.ChainFor(given.chain, requested(t), given.key)

		refusal, ok := errors.AsType[*spiffe.RefusalError](err)
		if !ok || shown != nil || refusal.Check != given.check {
			t.Errorf("%s: %v", name, err)
		}
	}
}
