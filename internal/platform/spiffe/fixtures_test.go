// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe_test

import (
	"crypto"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	prodDomain = "prod.example.com"
	workerA    = "01kd2y8m3zf5s9q7v4x6n0t1ab"
	workerB    = "01kd2y8m3zf5s9q7v4x6n0t1cd"
	workloadA  = "01kd2y9a7wq3e5r8t2y6u4i0pb"
	joinA      = "01kd2yb2c4d6f8g0h2j4k6m8n0"
	afA        = "01kd2yc3d5e7f9g1h3j5k7m9n1"
	afSignInA  = "01kd2yd4e6f8g0h2j4k6m8n0p2"

	nameServer      = "the server"
	nameWorkload    = "a workload"
	nameWorkloadAPI = "workload API"
	nameAF          = "an af"
	nameWorker      = "a worker"
	nameNoURI       = "no URI"

	otherDomain = "other.example.com"
)

// deployment is one server's authority with a worker that has a lasting key.
type deployment struct {
	*spiffetest.Authority

	worker  spiffe.ID
	af      spiffe.ID
	lasting spiffe.Key
	public  crypto.PublicKey
	request spiffe.Secret
}

func newDeployment(tb testing.TB) deployment {
	tb.Helper()

	lasting, public := spiffetest.NewKey(tb)
	authority := spiffetest.NewAuthority(tb, prodDomain)

	worker, err := spiffe.WorkerID(authority.Domain, workerA)
	must(tb, err)

	afID, err := spiffe.AFID(authority.Domain, afA)
	must(tb, err)

	return deployment{
		Authority: authority, worker: worker, af: afID, lasting: lasting, public: public,
		request: spiffetest.NewCertificateRequest(tb),
	}
}

func must(tb testing.TB, err error) {
	tb.Helper()

	if err != nil {
		tb.Fatal(err)
	}
}

func (dep deployment) joinSubject(tb testing.TB) spiffe.ID {
	tb.Helper()

	subject, err := spiffe.WorkerTokenID(dep.Domain, joinA)
	must(tb, err)

	return subject
}

// statement signs a right statement with the lasting key.
func (dep deployment) statement(tb testing.TB, subject spiffe.ID) spiffe.Secret {
	tb.Helper()

	statement, err := spiffe.SignStatement(dep.lasting, subject, dep.request, time.Now())
	must(tb, err)

	return statement
}

// statementClaims returns the claims of a right statement, to change one of them.
func (dep deployment) statementClaims(tb testing.TB, subject spiffe.ID) map[string]any {
	tb.Helper()

	return claimsOf(tb, dep.statement(tb, subject))
}

// claimsOf reads the claims of a proof without a check, to change one of them.
func claimsOf(tb testing.TB, proof spiffe.Secret) map[string]any {
	tb.Helper()

	payload, err := base64.RawURLEncoding.DecodeString(strings.Split(proof.Reveal(), ".")[1])
	must(tb, err)

	var claims map[string]any

	must(tb, json.Unmarshal(payload, &claims))

	return claims
}

// lookup finds the lasting key that the deployment's worker registered.
func (dep deployment) lookup(worker spiffe.ID) (crypto.PublicKey, error) {
	if worker != dep.worker {
		return nil, errUnknownWorker
	}

	return dep.public, nil
}

var errUnknownWorker = errors.New("no such worker")

func (dep deployment) joinToken(tb testing.TB) spiffe.JoinToken {
	tb.Helper()

	token, err := spiffe.CheckJoinToken(
		spiffetest.Bearer(dep.JoinToken(tb, joinA)),
		dep.Domain,
		dep.TokenKeys(),
	)
	must(tb, err)

	return token
}

func (dep deployment) checkRenewal(authorization, request spiffe.Secret, now time.Time) error {
	_, err := spiffe.CheckRenewalStatement(authorization, dep.Domain, dep.lookup, request, now)

	return err
}

func (dep deployment) checkWorkload(authorization spiffe.Secret, service spiffe.Service) error {
	_, err := spiffe.CheckWorkloadToken(authorization, dep.Domain, service, dep.TokenKeys())

	return err
}

func (dep deployment) checkJoinHeader(authorization spiffe.Secret) error {
	_, err := spiffe.CheckJoinToken(authorization, dep.Domain, dep.TokenKeys())

	return err
}

func (dep deployment) checkAFToken(authorization spiffe.Secret) error {
	_, err := spiffe.CheckAFToken(authorization, dep.Domain, dep.TokenKeys())

	return err
}

// refused fails the test unless err is a refusal by this check, or nil for "".
func refused(tb testing.TB, err error, want spiffe.Check) {
	tb.Helper()

	var refusal *spiffe.RefusalError

	switch {
	case want == "":
		if err != nil {
			tb.Errorf("got %v, want no refusal", err)
		}
	case !errors.As(err, &refusal):
		tb.Errorf("got %v, want a refusal by the check of its %s", err, want)
	case refusal.Check != want:
		tb.Errorf("refused by the check of its %s, want %s", refusal.Check, want)
	}
}
