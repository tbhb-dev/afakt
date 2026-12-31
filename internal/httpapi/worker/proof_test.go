// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"crypto/tls"
	"net/http"
	"strings"
	"testing"
)

// The routes with a body, and what the answers say.
const (
	joinPath    = "POST /v1/join"
	renewalPath = "POST /v1/token"

	badRequest    = "400 InvalidRequest"
	refusedBearer = "401 InvalidToken"
	noStatement   = "401 InvalidStatement"
	renewed       = "200 "
	created       = "201 "
)

// The certificates that a caller can have, by their ID's path.
const (
	ofWorker   = "/worker/" + oldWorker
	ofWorkload = "/workload/01jzzzzzzzzzzzzzzzzzzzzzzz"
	ofServer   = "/server"
)

// What a caller can put in its Authorization header.
const (
	nothing = iota
	theJoinToken
	theJoinStatement
	theRenewalStatement
)

// shown is what a caller shows: a certificate, a header, and whether the body of
// a join has the statement for it.
type shown struct {
	certificate string
	header      int
	inBody      bool
}

// Each route takes its own proof and no other one. This is every pair: a row for
// each proof, with the one answer of each route.
func TestEachRouteTakesItsOwnProof(t *testing.T) {
	t.Parallel()

	const (
		noCert = "401 InvalidCertificate"
		both   = "401 TooManyProofs"
	)

	for _, row := range []struct {
		name                string
		proof               shown
		join, token, whoami string
	}{
		{"no proof", shown{"", nothing, false}, refusedBearer, noStatement, noCert},
		{"a join token", shown{"", theJoinToken, false}, noStatement, noStatement, noCert},
		{"a statement for a join", shown{"", theJoinStatement, true}, refusedBearer, noStatement, noCert},
		{"a join token and its statement", shown{"", theJoinToken, true}, created, noStatement, noCert},
		{"a statement for a renewal", shown{"", theRenewalStatement, false}, refusedBearer, renewed, noCert},
		{"a worker's certificate", shown{ofWorker, nothing, false}, refusedBearer, renewed, renewed},
		{"a workload's certificate", shown{ofWorkload, nothing, false}, noCert, noCert, noCert},
		{"the server's certificate", shown{ofServer, nothing, false}, noCert, noCert, noCert},
		{"a certificate and a header", shown{ofWorker, theRenewalStatement, false}, refusedBearer, both, renewed},
		{"a certificate and a join's proof", shown{ofWorker, theJoinToken, true}, created, both, renewed},
	} {
		for route, want := range map[string]string{
			joinPath: row.join, renewalPath: row.token, "GET /v1/whoami": row.whoami,
		} {
			t.Run(route+" with "+row.name, func(t *testing.T) {
				t.Parallel()

				answerOfCell(t, route, row.proof, want)
			})
		}
	}
}

// caller is what one cell sends beside its route's body.
type caller struct {
	identity      *tls.Certificate
	authorization []string
	// statement is the one in the body of a join.
	statement string
}

// showing is a caller with this proof on this route.
func (s *stand) showing(proof shown, route string, joining, old lasting, csr request) caller {
	s.t.Helper()

	bearer := "Bearer " + s.joinToken()
	statement := s.statement(joinID, joining, csr)
	ofRenewal := "Bearer " + s.statement(oldWorker, old, csr)

	// The body of a join has its statement only when the proof does.
	who := caller{identity: nil, authorization: nil, statement: "head.no-statement.signature"}
	if proof.inBody {
		who.statement = statement
	}

	switch proof.header {
	case theJoinToken:
		who.authorization = []string{bearer}
	case theJoinStatement:
		// A join has it in its body, and the other routes would look here.
		if route != joinPath {
			who.authorization = []string{"Bearer " + statement}
		}
	case theRenewalStatement:
		who.authorization = []string{ofRenewal}
	}

	if proof.certificate != "" {
		who.identity = s.identity(proof.certificate)
	}

	return who
}

func answerOfCell(t *testing.T, route string, proof shown, want string) {
	t.Helper()

	world := newStand(t)
	server := world.serve(world.deps())
	old, joining := world.known(oldWorker), world.lasting()
	csr := world.request()
	who := world.showing(proof, route, joining, old, csr)

	var body any

	method, path, _ := strings.Cut(route, " ")

	switch route {
	case joinPath:
		body = joinBody("studio", joining, csr, who.statement)
	case renewalPath:
		body = renewal(csr.text)
	}

	got := world.send(
		client(t, server, who.identity),
		method,
		server.URL+path,
		body,
		who.authorization...,
	)
	if got.String() != want {
		t.Errorf("got %s, want %s: %s", got, want, got.body)
	}

	if got.status >= http.StatusBadRequest && (len(world.signed) > 0 || world.created > 0) {
		t.Errorf("a refused request signed %v and created %d workers", world.signed, world.created)
	}

	world.noSecrets()
}
