// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe_test

import (
	"crypto/tls"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const works spiffe.Check = ""

// place is where a caller can put a token or a statement.
type place struct {
	name  string
	check func(proof spiffe.Secret) error
}

// places are the columns of the table.
func places(dep deployment, join spiffe.JoinToken) []place {
	workload := func(service spiffe.Service) func(spiffe.Secret) error {
		return func(proof spiffe.Secret) error {
			return dep.checkWorkload(spiffetest.Bearer(proof), service)
		}
	}

	return []place{
		{
			"af login",
			func(p spiffe.Secret) error { return dep.checkAFToken(spiffetest.Bearer(p)) },
		},
		{"rest of the af API", func(spiffe.Secret) error {
			// A token or a statement doesn't count here, so the connection has nothing.
			var connection tls.ConnectionState

			_, err := spiffe.AFAtRequest(&connection, dep.Domain, time.Now())

			return err
		}},
		{
			"join header",
			func(p spiffe.Secret) error { return dep.checkJoinHeader(spiffetest.Bearer(p)) },
		},
		{"join body", func(p spiffe.Secret) error {
			return spiffe.CheckJoinStatement(p, join, dep.public, dep.request, time.Now())
		}},
		{"worker token route", func(p spiffe.Secret) error {
			return dep.checkRenewal(spiffetest.Bearer(p), dep.request, time.Now())
		}},
		{"rest of the worker API", func(spiffe.Secret) error {
			// A token or a statement doesn't count here, so the connection has nothing.
			var connection tls.ConnectionState

			_, err := spiffe.WorkerAtRequest(&connection, dep.Domain, time.Now())

			return err
		}},
		{nameWorkloadAPI, workload(spiffe.ServiceWorkloadAPI)},
		{"route for models", workload(spiffe.ServiceLLM)},
		{"REST API", workload(spiffe.ServiceAPI)},
	}
}

// pair is a row of the table: a proof, and what refuses it in each place.
type pair struct {
	name  string
	proof spiffe.Secret
	want  [9]spiffe.Check
}

const (
	form     = spiffe.CheckForm
	typ      = spiffe.CheckHeader
	sub      = spiffe.CheckSubject
	audience = spiffe.CheckVerification
	none     = spiffe.CheckNoCertificate
)

func pairs(tb testing.TB, dep deployment) []pair {
	tb.Helper()

	workload := func(service spiffe.Service) spiffe.Secret {
		return dep.WorkloadToken(tb, workloadA, service)
	}
	afToken := dep.AFToken(tb, afSignInA)
	join, joining := dep.JoinToken(tb, joinA), dep.statement(tb, dep.joinSubject(tb))
	renewal := dep.statement(tb, dep.worker)
	person := spiffe.NewSecret("afakt_at_q7v4x6n0t1ab01kd2y8m3zf5s9")
	placeholder := spiffe.NewSecret("afakt_placeholder_q7v4x6n0t1ab01kd2y8m")

	return []pair{
		{
			"af sign-in token", afToken,
			[9]spiffe.Check{works, none, audience, typ, typ, none, audience, audience, audience},
		},
		{
			"join token", join,
			[9]spiffe.Check{audience, none, works, typ, typ, none, audience, audience, audience},
		},
		{
			"statement of a join", joining,
			[9]spiffe.Check{typ, none, typ, works, sub, none, typ, typ, typ},
		},
		{
			"statement of a renewal", renewal,
			[9]spiffe.Check{typ, none, typ, sub, works, none, typ, typ, typ},
		},
		{
			"token for the workload API", workload(spiffe.ServiceWorkloadAPI),
			[9]spiffe.Check{audience, none, audience, typ, typ, none, works, audience, audience},
		},
		{
			"token for the models", workload(spiffe.ServiceLLM),
			[9]spiffe.Check{audience, none, audience, typ, typ, none, audience, works, audience},
		},
		{
			"token for the API", workload(spiffe.ServiceAPI),
			[9]spiffe.Check{audience, none, audience, typ, typ, none, audience, audience, works},
		},
		// The REST API looks a person's token up, and never tries it as one of these.
		{
			"person's access token", person,
			[9]spiffe.Check{form, none, form, form, form, none, form, form, form},
		},
		{
			"placeholder of a guest", placeholder,
			[9]spiffe.Check{form, none, form, form, form, none, form, form, form},
		},
	}
}

// The table "Each pair" of the threat models of RFC 0023 and RFC 0027, for the proofs
// that are a token or a statement. Each cell names the check that refuses first. The
// certificates' rows are in the tests over TLS.
func TestEachPairOfTokensAndStatements(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	columns := places(dep, dep.joinToken(t))

	for _, row := range pairs(t, dep) {
		for i, column := range columns {
			t.Run(row.name+" at "+column.name, func(t *testing.T) {
				t.Parallel()
				refused(t, column.check(row.proof), row.want[i])
			})
		}
	}
}

// A join needs both parts, and fails without either.
func TestJoinNeedsBothParts(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	statement := dep.statement(t, dep.joinSubject(t))

	refused(t, dep.checkJoinHeader(spiffe.NewSecret("")), spiffe.CheckForm)

	empty := spiffe.CheckJoinStatement(
		spiffe.NewSecret(""), dep.joinToken(t), dep.public, dep.request, time.Now(),
	)
	refused(t, empty, spiffe.CheckForm)

	// Without the token in the header, the statement has no subject to fit.
	var unchecked spiffe.JoinToken

	alone := spiffe.CheckJoinStatement(statement, unchecked, dep.public, dep.request, time.Now())
	refused(t, alone, spiffe.CheckSubject)
}
