// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af_test

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// Each route on the mux refuses other proofs. Login takes a token instead.
func TestEveryRouteTakesACertificate(t *testing.T) {
	t.Parallel()

	server := listen(t)
	anonymous := server.client(nil)
	token := func(proof spiffe.Secret) []string { return []string{bearer(proof)} }
	workload := token(server.ca.WorkloadToken(t, "w", spiffe.ServiceWorkloadAPI))
	join := token(server.ca.JoinToken(t, "t"))
	statement := token(workerStatement(t, server))
	placeholder := token(spiffe.NewSecret("afakt_placeholder_q7v4x6n0t1ab01kd2y8m"))
	afToken := token(server.ca.AFToken(t, mintedID))
	worker := server.client(server.ca.Worker(t, "worker_01"))
	workloadCert := server.client(server.ca.Workload(t, "w"))
	proofs := map[string]struct {
		client  *http.Client
		headers []string
		want    string
		login   string
	}{
		"nothing":                  {anonymous, nil, notSignedIn, invalidToken},
		"a workload's token":       {anonymous, workload, notSignedIn, invalidToken},
		"a worker's join token":    {anonymous, join, notSignedIn, invalidToken},
		"a worker's statement":     {anonymous, statement, notSignedIn, invalidToken},
		"a guest placeholder":      {anonymous, placeholder, notSignedIn, invalidToken},
		"an af token":              {anonymous, afToken, notSignedIn, ""},
		"a worker's certificate":   {worker, nil, noAnswer, noAnswer},
		"a workload's certificate": {workloadCert, nil, noAnswer, noAnswer},
		"the server's certificate": {server.client(server.ca.Server(t)), nil, noAnswer, noAnswer},
	}

	if !slices.Contains(server.routes, login) || len(server.routes) < 4 {
		t.Fatalf("the routes of the mux: %v", server.routes)
	}

	for _, route := range server.routes {
		for name, proof := range proofs {
			want := proof.want
			if route == login {
				want = proof.login
				if want == "" {
					continue // TestLoginProof covers the token on this route.
				}
			}

			if got, _ := server.ask(proof.client, route, nil, proof.headers...); got != want {
				t.Errorf("%s on %s: %q, want %q", name, route, got, want)
			}
		}
	}
}

func workerStatement(t *testing.T, server *running) spiffe.Secret {
	t.Helper()

	subject, err := spiffe.WorkerID(server.ca.Domain, "worker_01")
	if err != nil {
		t.Fatal(err)
	}

	key, _ := spiffetest.NewKey(t)
	request := spiffetest.NewCertificateRequest(t)

	statement, err := spiffe.SignStatement(key, subject, request, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	return statement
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

	var answers strings.Builder

	send := func(client *http.Client, route, body string, headers ...string) {
		_, raw := server.askRaw(client, route, strings.NewReader(body), headers...)
		_, _ = answers.Write(raw)
		_ = answers.WriteByte('\n')
	}
	anonymous, known := server.client(nil), server.client(signedIn)
	setFailures := func(loginErr, databaseErr, auditErr error) {
		server.mu.Lock()
		defer server.mu.Unlock()

		server.loginError, server.database, server.noRecords = loginErr, databaseErr, auditErr
	}

	setFailures(errBroken, nil, nil)
	send(anonymous, login, body, token)
	setFailures(nil, nil, nil)
	send(anonymous, login, body[:len(body)-1], token)
	send(anonymous, login, body, token+"x")
	send(server.client(forged), login, body, token)
	send(server.client(forged), whoami, "")
	setFailures(nil, errBroken, nil)
	send(anonymous, login, body, token)
	send(known, whoami, "")
	setFailures(nil, nil, errBroken)
	send(anonymous, login, body, "Bearer x")

	_, lines, _ := strings.Cut(request.Reveal(), "\n")
	proofs := map[string]string{
		"the token":               strings.TrimPrefix(token, "Bearer "),
		"the certificate request": lines[:64],
		"the certificate":         base64DER(forged.Leaf.Raw),
		"another certificate":     base64DER(signedIn.Leaf.Raw),
	}

	for surface, text := range map[string]string{
		"the answers":       answers.String(),
		"the audit records": fmt.Sprintf("%+v", server.records()),
		"the log":           server.logs.String(),
	} {
		for name, proof := range proofs {
			if strings.Contains(text, proof) {
				t.Errorf("%s is in %s", name, surface)
			}
		}
	}
}

// The certificate check succeeds, and the use case gives the sign-out its answer.
func TestSignOutUseCaseFailure(t *testing.T) {
	t.Parallel()

	for _, trial := range []struct {
		name string
		err  error
		want string
	}{
		{"database unavailable", errBroken, noDatabase},
		{"sign-in missing", identity.ErrAFNotSignedIn, notSignedIn},
	} {
		t.Run(trial.name, func(t *testing.T) {
			t.Parallel()

			server := listen(t)
			client := server.signIn(idA)
			server.mu.Lock()
			server.logoutError = trial.err
			server.mu.Unlock()

			server.expect(client, session, trial.want)
			server.expect(client, whoami, signedInAnswer)
		})
	}
}
