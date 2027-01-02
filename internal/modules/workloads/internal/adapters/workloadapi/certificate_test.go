// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloadapi_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi/workloadapitest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// mine is the workload whose certificate these tests ask for.
const mine = "workload_01kc000000e008000000000000a1"

// obtain asks for a certificate as a supervisor with this access does.
func obtain(
	t *testing.T, access handover.Access, workloadID string,
) (tls.Certificate, error) {
	t.Helper()

	var none tls.Certificate

	client, err := workloadapi.New(access, nil)
	if err != nil || client == nil {
		t.Fatal(err)

		return none, nil
	}

	defer client.Close()

	ctx, cancel := context.WithTimeout(t.Context(), testLimit)
	defer cancel()

	der, key, err := client.Certificate(ctx, workloadID)
	if err != nil {
		if der != nil || key.Reveal() != nil {
			t.Error("a certificate or a key came with the error")
		}

		return none, err
	}

	private, err := x509.ParsePKCS8PrivateKey(key.Reveal())
	if err != nil {
		t.Fatal(err)
	}

	none.Certificate, none.PrivateKey = [][]byte{der}, private

	return none, nil
}

// Every 5xx is another try, and a refusal isn't.
func TestCertificateAsksAgain(t *testing.T) {
	t.Parallel()

	for status, again := range map[int]bool{
		http.StatusInternalServerError: true,
		http.StatusServiceUnavailable:  true,
		http.StatusUnauthorized:        false,
		http.StatusForbidden:           false,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			handler := new(counted)
			handler.serve = func(writer http.ResponseWriter, _ *http.Request) {
				if handler.requests.Load() > 1 {
					_, _ = io.WriteString(writer, `{"certificate":"made up"}`)

					return
				}

				writer.Header().Set("Content-Type", "application/problem+json")
				writer.WriteHeader(status)
				_, _ = io.WriteString(writer, `{"code":"Refused","detail":"quoted-by-the-server"}`)
			}

			access := workloadapitest.Serve(t, handler)

			_, err := obtain(t, access, mine)

			requests, want := handler.requests.Load(), workloadapi.ErrRefused
			if again {
				want = workloadapi.ErrIssued
			}

			if !errors.Is(err, want) || (requests == 2) != again {
				t.Fatalf("got %v after %d requests", err, requests)
			}

			saysNothingSecret(t, access, err)
		})
	}
}

// Never: a wrong answer that gets used.
func TestWrongCertificateRefused(t *testing.T) {
	t.Parallel()

	stranger := spiffetest.NewAuthority(t, workloadapitest.Domain).Workload(t, mine)
	// Its URI doesn't parse, and the parser's error quotes it.
	unreadable := new(tls.Certificate)
	unreadable.Certificate = [][]byte{
		bytes.Replace(stranger.Certificate[0], []byte("spiffe:"), []byte(":piffe:"), 1),
	}

	for name, body := range map[string]string{
		"nothing":    `{}`,
		"not JSON":   `certificate`,
		"stranger":   `{"certificate":` + quoted(stranger) + `}`,
		"unreadable": `{"certificate":` + quoted(unreadable) + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handler := &counted{serve: func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(writer, body)
			}}

			access := workloadapitest.Serve(t, handler)

			got, err := obtain(t, access, mine)
			if !errors.Is(err, workloadapi.ErrIssued) || got.PrivateKey != nil ||
				strings.Contains(err.Error(), "piffe:") {
				t.Fatalf("got %v", err)
			}

			saysNothingSecret(t, access, err)
		})
	}
}

// quoted is a certificate in PEM as a text of JSON.
func quoted(certificate *tls.Certificate) string {
	block := &pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: certificate.Certificate[0]}
	text := string(pem.EncodeToMemory(block))

	return `"` + strings.ReplaceAll(text, "\n", `\n`) + `"`
}

// The signing stand-in serves no credentials, refuses a token request without a
// certificate request, and signs a certificate for its workload.
func TestSigningStandIn(t *testing.T) {
	t.Parallel()

	access := workloadapitest.Signing(t, mine)

	body, err := ask(t.Context(), t, access)
	if err != nil || body != answered {
		t.Fatalf("credentials: %q, %v", body, err)
	}

	got, err := obtain(t, access, mine)
	if err != nil || len(got.Certificate) != 1 {
		t.Fatalf("certificate: %v", err)
	}

	client, err := workloadapi.New(access, nil)
	if err != nil || client == nil {
		t.Fatal(err)

		return
	}

	defer client.Close()

	status, _, err := client.ModelToken(t.Context())
	if status != http.StatusBadRequest || !errors.Is(err, workloadapi.ErrRefused) {
		t.Fatalf("without a certificate request: %d, %v", status, err)
	}
}
