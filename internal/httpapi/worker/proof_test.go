// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"crypto/tls"
	"net/http"
	"testing"
)

// The proofs that a caller can show.
type shown int

const (
	noProof shown = iota
	joinToken
	joinStatement
	joinTokenAndStatement
	renewalStatement
	workerCertificate
	workloadCertificate
	serverCertificate
	certificateAndAuthorization
	certificateAndJoinProof
)

// Each route takes its own proof and no other one. This is every pair.
func TestEachRouteTakesItsOwnProof(t *testing.T) {
	t.Parallel()

	const (
		join, token, whoami = "POST /v1/join", "POST /v1/token", "GET /v1/whoami"

		noToken     = "401 InvalidToken"
		noStatement = "401 InvalidStatement"
		noCert      = "401 InvalidCertificate"
	)

	for _, cell := range []struct {
		name, route string
		proof       shown
		want        string
	}{
		{"join with no proof", join, noProof, noToken},
		{"join with a join token alone", join, joinToken, noStatement},
		{"join with a statement for a join alone", join, joinStatement, noToken},
		{"join with a join token and its statement", join, joinTokenAndStatement, "201 "},
		{"join with a statement for a renewal", join, renewalStatement, noToken},
		{"join with a worker's certificate alone", join, workerCertificate, noToken},
		{"join with a workload's certificate", join, workloadCertificate, noCert},
		{"join with the server's certificate", join, serverCertificate, noCert},
		{"join with a certificate and an Authorization header", join, certificateAndAuthorization, noToken},
		{"join with its proof beside a certificate", join, certificateAndJoinProof, "201 "},

		{"token with no proof", token, noProof, noStatement},
		{"token with a join token", token, joinToken, noStatement},
		{"token with a statement for a join", token, joinStatement, noStatement},
		{"token with a join token and its statement", token, joinTokenAndStatement, noStatement},
		{"token with a statement for a renewal", token, renewalStatement, "200 "},
		{"token with a worker's certificate", token, workerCertificate, "200 "},
		{"token with a workload's certificate", token, workloadCertificate, noCert},
		{"token with the server's certificate", token, serverCertificate, noCert},
		{"token with a certificate and an Authorization header", token, certificateAndAuthorization,
			"401 TooManyProofs"},
		{"token with a certificate and a join's proof", token, certificateAndJoinProof, "401 TooManyProofs"},

		{"whoami with no proof", whoami, noProof, noCert},
		{"whoami with a join token", whoami, joinToken, noCert},
		{"whoami with a statement for a join", whoami, joinStatement, noCert},
		{"whoami with a join token and its statement", whoami, joinTokenAndStatement, noCert},
		{"whoami with a statement for a renewal", whoami, renewalStatement, noCert},
		{"whoami with a worker's certificate", whoami, workerCertificate, "200 "},
		{"whoami with a workload's certificate", whoami, workloadCertificate, noCert},
		{"whoami with the server's certificate", whoami, serverCertificate, noCert},
		{"whoami ignores a header beside a certificate", whoami, certificateAndAuthorization, "200 "},
		{"whoami ignores a join's proof beside a certificate", whoami, certificateAndJoinProof, "200 "},
	} {
		t.Run(cell.name, func(t *testing.T) {
			t.Parallel()

			s := newStand(t)
			server := s.serve(s.deps())
			old, joining := s.known(oldWorker), s.lasting()
			csr := s.request()

			bearerToken := "Bearer " + s.joinToken("join-id")
			statement := s.statement("join-id", joining, csr)
			renewal := "Bearer " + s.statement(oldWorker, old, csr)

			var (
				identity      *tls.Certificate
				authorization []string
			)

			// The body of a join has its statement only when the proof does.
			inBody := "head.no-statement.signature"

			switch cell.proof {
			case noProof:
			case joinToken:
				authorization = []string{bearerToken}
			case joinStatement:
				inBody = statement
				if cell.route != join {
					authorization = []string{"Bearer " + statement}
				}
			case joinTokenAndStatement, certificateAndJoinProof:
				inBody, authorization = statement, []string{bearerToken}
			case renewalStatement:
				authorization = []string{renewal}
			case workerCertificate:
				identity = s.identity("/worker/" + oldWorker)
			case workloadCertificate:
				identity = s.identity("/workload/01jzzzzzzzzzzzzzzzzzzzzzzz")
			case serverCertificate:
				identity = s.identity("/server")
			case certificateAndAuthorization:
				identity, authorization = s.identity("/worker/"+oldWorker), []string{renewal}
			}

			if cell.proof == certificateAndJoinProof {
				identity = s.identity("/worker/" + oldWorker)
			}

			var body any

			method, path := http.MethodPost, "/v1/join"

			switch cell.route {
			case join:
				body = joinBody("studio", joining, csr, inBody)
			case token:
				path, body = "/v1/token", map[string]string{"certificateRequest": csr.text}
			case whoami:
				method, path = http.MethodGet, "/v1/whoami"
			}

			got := s.send(client(t, server, identity), method, server.URL+path, body, authorization...)
			if got.String() != cell.want {
				t.Errorf("got %s, want %s: %s", got, cell.want, got.body)
			}

			if got.status >= http.StatusBadRequest && (len(s.signed) > 0 || s.created > 0) {
				t.Errorf("a refused request signed %v and created %d workers", s.signed, s.created)
			}

			s.noSecrets()
		})
	}
}
