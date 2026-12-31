// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloadapi_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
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

	client, err := workloadapi.New(access)
	if err != nil || client == nil {
		t.Fatal(err)

		return none, nil
	}

	defer client.Close()

	ctx, cancel := context.WithTimeout(t.Context(), testLimit)
	defer cancel()

	der, key, err := client.Certificate(ctx, workloadID)
	if err != nil {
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

			handler := &counted{requests: atomic.Int32{}, serve: func(
				writer http.ResponseWriter, _ *http.Request, number int32,
			) {
				if number > 1 {
					_, _ = io.WriteString(writer, `{"certificate":"made up"}`)

					return
				}

				writer.WriteHeader(status)
			}}
			server := workloadapitest.Serve(t, handler)

			_, err := obtain(t, server.Access, mine)

			requests, want := handler.requests.Load(), workloadapi.ErrRefused
			if again {
				want = workloadapi.ErrIssued
			}

			if !errors.Is(err, want) || (requests == 2) != again {
				t.Fatalf("got %v after %d requests", err, requests)
			}

			saysNothingSecret(t, server.Access, err)
		})
	}
}

// Never: a wrong answer that gets used.
func TestWrongCertificateRefused(t *testing.T) {
	t.Parallel()

	stranger := spiffetest.NewAuthority(t, workloadapitest.Domain).Workload(t, mine)
	for name, body := range map[string]string{
		"nothing":  `{}`,
		"not JSON": `certificate`,
		"stranger": `{"certificate":` + quoted(stranger) + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handler := &counted{requests: atomic.Int32{}, serve: func(
				writer http.ResponseWriter, _ *http.Request, _ int32,
			) {
				_, _ = io.WriteString(writer, body)
			}}

			got, err := obtain(t, workloadapitest.Serve(t, handler).Access, mine)
			if !errors.Is(err, workloadapi.ErrIssued) || got.PrivateKey != nil {
				t.Fatalf("got %v", err)
			}
		})
	}
}

// quoted is a certificate in PEM as a text of JSON.
func quoted(certificate *tls.Certificate) string {
	block := &pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: certificate.Certificate[0]}
	text := string(pem.EncodeToMemory(block))

	return `"` + strings.ReplaceAll(text, "\n", `\n`) + `"`
}
