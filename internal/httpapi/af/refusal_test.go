// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const noAnswer = "no answer" // The server ends such a handshake.

// Every route on the mux but the login takes a certificate of af and nothing else.
func TestEveryRouteTakesACertificate(t *testing.T) {
	t.Parallel()

	server := listen(t)
	anonymous := server.client(nil)
	token := func(proof spiffe.Secret) []string { return []string{bearer(proof)} }
	workload := token(server.ca.WorkloadToken(t, "w", spiffe.ServiceWorkloadAPI))
	certified := server.client
	proofs := map[string]struct {
		client  *http.Client
		headers []string
		want    string
	}{
		"nothing":                  {anonymous, nil, notSignedIn},
		"a workload's token":       {anonymous, workload, notSignedIn},
		"a worker's join token":    {anonymous, token(server.ca.JoinToken(t, "t")), notSignedIn},
		"an af token":              {anonymous, token(server.ca.AFToken(t, mintedID)), notSignedIn},
		"a worker's certificate":   {certified(server.ca.Worker(t, "worker_01")), nil, noAnswer},
		"a workload's certificate": {certified(server.ca.Workload(t, "w")), nil, noAnswer},
		"the server's certificate": {certified(server.ca.Server(t)), nil, noAnswer},
	}

	if !slices.Contains(server.routes, login) || len(server.routes) < 4 {
		t.Fatalf("the routes of the mux: %v", server.routes)
	}

	for _, route := range server.routes {
		for name, proof := range proofs {
			if route == login {
				continue // The one exception, which TestLoginProof has.
			}

			if got, _ := server.ask(proof.client, route, nil, proof.headers...); got != proof.want {
				t.Errorf("%s on %s: %s", name, route, got)
			}
		}
	}
}

// base64DER is the start of a certificate as its PEM has it.
func base64DER(der []byte) string { return base64.StdEncoding.EncodeToString(der)[:64] }

// No log, error or record has a token, a certificate request or a certificate.
func TestNothingLeaks(t *testing.T) {
	t.Parallel()

	server := listen(t)
	token := bearer(server.ca.AFToken(t, mintedID))
	request := spiffetest.NewCertificateRequest(t)
	body := loginBody(request)
	forged := server.ca.AF(t, idA)
	signedIn := server.issue(idB)

	var text strings.Builder

	send := func(client *http.Client, route, body string, headers ...string) {
		var content io.Reader
		if body != "" {
			content = strings.NewReader(body)
		}

		got, answer := server.ask(client, route, content, headers...)
		raw, err := json.Marshal(answer)
		if err != nil {
			t.Fatal(err)
		}

		fmt.Fprintf(&text, "%s %s\n", got, raw)
	}
	anonymous, known := server.client(nil), server.client(signedIn)

	server.loginError = errBroken

	send(anonymous, login, body, token)

	server.loginError = nil

	send(anonymous, login, body[:len(body)-1], token)
	send(anonymous, login, body, token+"x")
	send(server.client(forged), login, body, token)
	send(server.client(forged), whoami, "")

	server.database = errBroken

	send(anonymous, login, body, token)
	send(known, whoami, "")

	server.database, server.noRecords = nil, errBroken

	send(anonymous, login, body, "Bearer x")

	fmt.Fprintf(&text, "%+v\n%s", server.records(), server.logs)

	_, lines, _ := strings.Cut(request.Reveal(), "\n")

	for name, secret := range map[string]string{
		"the token":               strings.TrimPrefix(token, "Bearer "),
		"the certificate request": lines[:64],
		"the certificate":         base64DER(forged.Leaf.Raw),
		"another certificate":     base64DER(signedIn.Leaf.Raw),
	} {
		if strings.Contains(text.String(), secret) {
			t.Errorf("%s is in:\n%s", name, text.String())
		}
	}
}
