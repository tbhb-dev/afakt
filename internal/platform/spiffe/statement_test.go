// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe_test

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-jose/go-jose/v4"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// wrongStatements builds statements with one thing wrong each.
type wrongStatements struct {
	tb      testing.TB
	dep     deployment
	join    spiffe.JoinToken
	renewal spiffe.Secret
	joining spiffe.Secret
	cases   []failure
}

func (w *wrongStatements) renew(name string, want spiffe.Check, statement, request spiffe.Secret) {
	run := func() error {
		return w.dep.checkRenewal(spiffetest.Bearer(statement), request, time.Now())
	}
	w.cases = append(w.cases,
		failure{"renewal with " + name, []spiffe.Secret{statement, request}, run, want})
}

func (w *wrongStatements) joinWith(
	name string,
	want spiffe.Check,
	statement, request spiffe.Secret,
) {
	run := func() error {
		return spiffe.CheckJoinStatement(statement, w.join, w.dep.public, request, time.Now())
	}
	w.cases = append(w.cases,
		failure{"join with " + name, []spiffe.Secret{statement, request}, run, want})
}

// changed returns a statement with the claims of a right one, after a change.
func (w *wrongStatements) changed(subject spiffe.ID, change func(map[string]any)) spiffe.Secret {
	claims := w.dep.statementClaims(w.tb, subject)
	change(claims)

	return spiffetest.Sign(w.tb, w.dep.lasting.Reveal(), spiffetest.StatementHeader(), claims)
}

// claim adds a renewal and a join with one claim changed.
func (w *wrongStatements) claim(name string, want spiffe.Check, claimName string, value any) {
	change := func(claims map[string]any) { claims[claimName] = value }
	w.renew(name, want, w.changed(w.dep.worker, change), w.dep.request)
	w.joinWith(name, want, w.changed(w.dep.joinSubject(w.tb), change), w.dep.request)
}

// signed adds a renewal and a join with this key and header.
func (w *wrongStatements) signed(
	name string,
	want spiffe.Check,
	key spiffe.Key,
	header map[string]any,
) {
	sign := func(subject spiffe.ID) spiffe.Secret {
		return spiffetest.Sign(w.tb, key.Reveal(), header, w.dep.statementClaims(w.tb, subject))
	}
	w.renew(name, want, sign(w.dep.worker), w.dep.request)
	w.joinWith(name, want, sign(w.dep.joinSubject(w.tb)), w.dep.request)
}

// replays are right statements in the wrong place.
func (w *wrongStatements) replays() {
	other := spiffetest.NewCertificateRequest(w.tb)

	w.renew("another certificate request", spiffe.CheckCertificateRequest, w.renewal, other)
	w.renew(
		"no certificate request",
		spiffe.CheckCertificateRequest,
		w.renewal,
		spiffe.NewSecret(""),
	)
	w.renew("a join's statement", spiffe.CheckSubject, w.joining, w.dep.request)
	w.joinWith("another certificate request", spiffe.CheckCertificateRequest, w.joining, other)
	w.joinWith("a renewal's statement", spiffe.CheckSubject, w.renewal, w.dep.request)

	second, err := spiffe.WorkerTokenID(w.dep.Domain, "second")
	must(w.tb, err)
	w.joinWith("another token's statement", spiffe.CheckSubject,
		w.dep.statement(w.tb, second), w.dep.request)
}

func (w *wrongStatements) claims() {
	const off = 2 * time.Minute

	audience := "spiffe://" + prodDomain + "/service/"

	w.claim("the audience of another service", spiffe.CheckAudience, "aud", audience+"workload-api")
	w.claim("two audiences", spiffe.CheckAudience,
		"aud", []string{audience + "worker-api", audience + "api"})
	w.claim("no expiry", spiffe.CheckExpiry, "exp", nil)
	w.claim("an end that has passed", spiffe.CheckExpiry, "exp", time.Now().Add(-off).Unix())
	w.claim("a start that hasn't come", spiffe.CheckExpiry, "nbf", time.Now().Add(off).Unix())
	w.claim("another issuer", spiffe.CheckSubject,
		"iss", "spiffe://"+prodDomain+"/worker/"+workerB)
	w.claim("a hash that's a number", spiffe.CheckCertificateRequest,
		spiffe.ClaimCertificateRequestHash, 1)
}

func (w *wrongStatements) subjects() {
	for name, subject := range map[string]string{
		nameServer:                    "spiffe://" + prodDomain + "/server",
		nameWorkload:                  "spiffe://" + prodDomain + "/workload/" + workloadA,
		nameAF:                        "spiffe://" + prodDomain + "/af/" + afA,
		"a longer path":               w.dep.worker.String() + "/a",
		"another deployment's worker": "spiffe://" + otherDomain + "/worker/" + workerA,
		"no ID":                       "worker",
	} {
		statement := w.changed(w.dep.worker,
			func(claims map[string]any) { claims["sub"], claims["iss"] = subject, subject })
		w.renew("the subject "+name, spiffe.CheckSubject, statement, w.dep.request)
	}
}

// header returns a right header with one field changed, or removed for nil.
func header(field string, value any) map[string]any {
	made := spiffetest.StatementHeader()
	made[field] = value

	if value == nil {
		delete(made, field)
	}

	return made
}

func (w *wrongStatements) headers() {
	stranger, strangerPublic := spiffetest.NewKey(w.tb)

	var embedded jose.JSONWebKey

	embedded.Key = strangerPublic

	w.signed("another key", spiffe.CheckSignature, stranger, spiffetest.StatementHeader())
	w.signed("the type of a token", spiffe.CheckHeader, w.dep.lasting, header("typ", "JWT"))
	w.signed("no type", spiffe.CheckHeader, w.dep.lasting, header("typ", nil))
	w.signed("a kid", spiffe.CheckHeader, w.dep.lasting, header("kid", "one"))
	w.signed("a key in the header", spiffe.CheckHeader, stranger, header("jwk", embedded))
}

func (w *wrongStatements) others() {
	claims := w.dep.statementClaims(w.tb, w.dep.worker)
	w.renew("alg none", spiffe.CheckHeader,
		spiffetest.Unsigned(w.tb, header("alg", "none"), claims), w.dep.request)

	shared := []byte(strings.Repeat("k", 64))
	w.renew("a shared secret", spiffe.CheckHeader,
		spiffetest.Sign(w.tb, shared, header("alg", "HS256"), claims), w.dep.request)

	long := w.changed(w.dep.worker, func(claims map[string]any) {
		claims["padding"] = strings.Repeat("a", spiffe.MaxProofBytes)
	})
	w.renew("more than 4 KiB", spiffe.CheckForm, long, w.dep.request)

	unreadable := spiffetest.Sign(w.tb, w.dep.lasting.Reveal(), spiffetest.StatementHeader(),
		map[string]any{"exp": "never"})
	w.renew("claims that don't read", spiffe.CheckForm, unreadable, w.dep.request)

	noBearer := func() error { return w.dep.checkRenewal(w.renewal, w.dep.request, time.Now()) }
	noKey := func() error {
		return spiffe.CheckJoinStatement(w.joining, w.join, nil, w.dep.request, time.Now())
	}
	w.cases = append(
		w.cases,
		failure{"renewal without Bearer", []spiffe.Secret{w.renewal}, noBearer, spiffe.CheckForm},
		failure{
			"join with no public key",
			[]spiffe.Secret{w.joining},
			noKey,
			spiffe.CheckSignature,
		},
	)
}

// statementFailures are the statements that somebody sends again or changes.
func statementFailures(tb testing.TB, dep deployment) []failure {
	tb.Helper()

	wrong := &wrongStatements{
		tb: tb, dep: dep, join: dep.joinToken(tb),
		renewal: dep.statement(tb, dep.worker),
		joining: dep.statement(tb, dep.joinSubject(tb)),
		cases:   nil,
	}
	for _, build := range []func(){
		wrong.replays, wrong.claims, wrong.subjects, wrong.headers, wrong.others,
	} {
		build()
	}

	return wrong.cases
}

func TestStatementFailures(t *testing.T) {
	t.Parallel()

	for _, row := range statementFailures(t, newDeployment(t)) {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			refused(t, row.run(), row.want)
		})
	}
}

func TestStatementsWork(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	join := dep.joinToken(t)

	subject, err := spiffe.ReadJoinToken(dep.JoinToken(t, joinA), dep.Domain)
	must(t, err)

	must(
		t,
		spiffe.CheckJoinStatement(
			dep.statement(t, subject),
			join,
			dep.public,
			dep.request,
			time.Now(),
		),
	)

	worker, err := spiffe.CheckRenewalStatement(
		spiffetest.Bearer(
			dep.statement(t, dep.worker),
		),
		dep.Domain,
		dep.lookup,
		dep.request,
		time.Now(),
	)
	if err != nil || worker != dep.worker {
		t.Errorf("got %s, %v", worker, err)
	}

	// The caller's own refusal comes back, such as for a removed worker.
	stranger, err := spiffe.WorkerID(dep.Domain, workerB)
	must(t, err)

	worker, err = spiffe.CheckRenewalStatement(
		spiffetest.Bearer(
			dep.statement(t, stranger),
		),
		dep.Domain,
		dep.lookup,
		dep.request,
		time.Now(),
	)
	if !errors.Is(err, errUnknownWorker) || worker != (spiffe.ID{}) {
		t.Errorf("got %s, %v", worker, err)
	}
}

// A statement works for ten minutes of the worker's clock, and the server allows one
// more. The time is the caller's.
func TestStatementEnds(t *testing.T) {
	t.Parallel()

	spiffetest.FillEncoders(t)
	synctest.Test(t, func(t *testing.T) {
		dep := newDeployment(t)
		authorization := spiffetest.Bearer(dep.statement(t, dep.worker))

		refused(
			t,
			dep.checkRenewal(
				authorization,
				dep.request,
				time.Now().Add(spiffe.StatementLifetime+59*time.Second),
			),
			works,
		)
		refused(
			t,
			dep.checkRenewal(
				authorization,
				dep.request,
				time.Now().Add(spiffe.StatementLifetime+61*time.Second),
			),
			spiffe.CheckExpiry,
		)
	})
}

func TestCannotSign(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	workload, err := spiffe.WorkloadID(dep.Domain, workloadA)
	must(t, err)

	afToken, err := spiffe.AFTokenID(dep.Domain, afSignInA)
	must(t, err)

	var (
		nobody  spiffe.ID
		nothing spiffe.Secret
		noKey   spiffe.Key
	)

	for name, row := range map[string]struct {
		key     spiffe.Key
		subject spiffe.ID
		request spiffe.Secret
	}{
		"for the server":    {dep.lasting, spiffe.ServerID(dep.Domain), dep.request},
		"for a workload":    {dep.lasting, workload, dep.request},
		"for an af sign-in": {dep.lasting, dep.af, dep.request},
		"for an af token":   {dep.lasting, afToken, dep.request},
		"for nobody":        {dep.lasting, nobody, dep.request},
		"without a request": {dep.lasting, dep.worker, nothing},
		"without a key":     {noKey, dep.worker, dep.request},
	} {
		statement, err := spiffe.SignStatement(row.key, row.subject, row.request, time.Now())
		if !errors.Is(err, spiffe.ErrStatement) || statement != nothing {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestReadJoinToken(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	other := spiffetest.NewAuthority(t, otherDomain)

	for name, row := range map[string]struct {
		token spiffe.Secret
		want  spiffe.Check
	}{
		"a workload's token":         {dep.WorkloadToken(t, workloadA, spiffe.ServiceAPI), spiffe.CheckSubject},
		"an af sign-in token":        {dep.AFToken(t, afSignInA), spiffe.CheckSubject},
		"another deployment's token": {other.JoinToken(t, joinA), spiffe.CheckSubject},
		"a statement":                {dep.statement(t, dep.joinSubject(t)), spiffe.CheckHeader},
		"a text":                     {spiffe.NewSecret("token"), spiffe.CheckForm},
		"claims that don't read": {
			dep.SignToken(t, dep.TokenHeader(), map[string]any{"exp": "never"}), spiffe.CheckForm,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			subject, err := spiffe.ReadJoinToken(row.token, dep.Domain)
			refused(t, err, row.want)

			if subject != (spiffe.ID{}) {
				t.Errorf("got %s", subject)
			}
		})
	}
}
