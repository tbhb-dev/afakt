// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe_test

import (
	"crypto"
	"crypto/x509"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-jose/go-jose/v4"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// failure is a proof that a check refuses, and the values that no error may quote.
type failure struct {
	name    string
	secrets []spiffe.Secret
	run     func() error
	want    spiffe.Check
}

// wrongTokens builds tokens with one thing wrong each.
type wrongTokens struct {
	tb       testing.TB
	dep      deployment
	workload spiffe.ID
	cases    []failure
}

func (w *wrongTokens) add(
	name string,
	service spiffe.Service,
	want spiffe.Check,
	token spiffe.Secret,
) {
	authorization := spiffetest.Bearer(token)
	run := func() error { return w.dep.checkWorkload(authorization, service) }

	switch service {
	case spiffe.ServiceWorkerAPI:
		run = func() error { return w.dep.checkJoinHeader(authorization) }
	case spiffe.ServiceAFAPI:
		run = func() error { return w.dep.checkAFToken(authorization) }
	case spiffe.ServiceWorkloadAPI, spiffe.ServiceLLM, spiffe.ServiceAPI:
	}

	w.cases = append(w.cases, failure{name, []spiffe.Secret{token}, run, want})
}

// claims returns those of a right token for the workload API, after a change.
func (w *wrongTokens) claims(change func(map[string]any)) map[string]any {
	made := w.dep.TokenClaims(w.tb, w.workload, spiffe.ServiceWorkloadAPI)
	change(made)

	return made
}

// signed adds a token for the workload API that the server's token key signed.
func (w *wrongTokens) signed(name string, want spiffe.Check, change func(map[string]any)) {
	token := w.dep.SignToken(w.tb, w.dep.TokenHeader(), w.claims(change))
	w.add(name, spiffe.ServiceWorkloadAPI, want, token)
}

func (w *wrongTokens) claim(name string, want spiffe.Check, claimName string, value any) {
	w.signed(name, want, func(claims map[string]any) { claims[claimName] = value })
}

func (w *wrongTokens) without(name string, want spiffe.Check, claimName string) {
	w.signed(name, want, func(claims map[string]any) { delete(claims, claimName) })
}

// header adds a token with one field of the header changed, or removed for nil.
func (w *wrongTokens) header(name, field string, value any) {
	header := w.dep.TokenHeader()
	header[field] = value

	if value == nil {
		delete(header, field)
	}

	right := w.claims(func(map[string]any) {})
	w.add(name, spiffe.ServiceWorkloadAPI, spiffe.CheckHeader, w.dep.SignToken(w.tb, header, right))
}

func (w *wrongTokens) audiences() {
	both := []string{
		"spiffe://" + prodDomain + "/service/workload-api",
		"spiffe://" + prodDomain + "/service/api",
	}
	w.claim("two audiences", spiffe.CheckAudienceCount, "aud", both)

	token := w.dep.SignToken(w.tb, w.dep.TokenHeader(),
		w.claims(func(claims map[string]any) { claims["aud"] = both }))
	w.add("two audiences at the other service", spiffe.ServiceAPI, spiffe.CheckAudienceCount, token)
}

func (w *wrongTokens) subjects() {
	for name, subject := range map[string]string{
		nameWorker:                   "spiffe://" + prodDomain + "/worker/" + workerA,
		"a join token":               "spiffe://" + prodDomain + "/worker-token/" + joinA,
		nameAF:                       "spiffe://" + prodDomain + "/af/" + afA,
		"an af sign-in token":        "spiffe://" + prodDomain + "/af-token/" + afSignInA,
		nameServer:                   "spiffe://" + prodDomain + "/server",
		"a longer path":              w.workload.String() + "/supervisor",
		"a name below service":       "spiffe://" + prodDomain + "/service/api",
		"a kind that afakt has none": "spiffe://" + prodDomain + "/agent/" + workloadA,
	} {
		w.claim("subject is "+name, spiffe.CheckSubject, "sub", subject)
	}

	w.claim("subject of another trust domain", spiffe.CheckVerification,
		"sub", "spiffe://"+otherDomain+"/workload/"+workloadA)
	w.without("no subject", spiffe.CheckVerification, "sub")

	// A workload's token with the audience of the worker API, at the join.
	join := w.dep.TokenClaims(w.tb, w.workload, spiffe.ServiceWorkerAPI)
	w.add("workload's token at the join", spiffe.ServiceWorkerAPI, spiffe.CheckSubject,
		w.dep.SignToken(w.tb, w.dep.TokenHeader(), join))
	w.add(
		"workload's token for the API at the join",
		spiffe.ServiceWorkerAPI,
		spiffe.CheckVerification,
		w.dep.WorkloadToken(w.tb, workloadA, spiffe.ServiceAPI),
	)

	signInToken, err := spiffe.AFTokenID(w.dep.Domain, afSignInA)
	must(w.tb, err)

	atJoin := w.dep.TokenClaims(w.tb, signInToken, spiffe.ServiceWorkerAPI)
	w.add("af sign-in token's subject at the join", spiffe.ServiceWorkerAPI, spiffe.CheckSubject,
		w.dep.SignToken(w.tb, w.dep.TokenHeader(), atJoin))

	// Wrong subjects with the af-api audience, at the af login check.
	for name, subject := range map[string]spiffe.ID{
		"workload at af login":     w.workload,
		"worker token at af login": w.dep.joinSubject(w.tb),
		"af cert at af login":      w.dep.af,
	} {
		afClaims := w.dep.TokenClaims(w.tb, subject, spiffe.ServiceAFAPI)
		w.add(name, spiffe.ServiceAFAPI, spiffe.CheckSubject,
			w.dep.SignToken(w.tb, w.dep.TokenHeader(), afClaims))
	}
}

func (w *wrongTokens) numbers() {
	w.without("no instance", spiffe.CheckInstance, spiffe.ClaimInstance)

	for name, value := range map[string]any{
		"a text": "7", "zero": 0, "negative": -1, "a fraction": 1.5, "too large": 1e300, "true": true,
	} {
		w.claim("instance is "+name, spiffe.CheckInstance, spiffe.ClaimInstance, value)
	}

	w.claim("vouched_at is a text", spiffe.CheckVouchedAt, spiffe.ClaimVouchedAt, "now")
}

func (w *wrongTokens) times() {
	const off = 2 * time.Minute

	w.without("no expiry", spiffe.CheckVerification, "exp")
	w.claim("expired", spiffe.CheckVerification, "exp", time.Now().Add(-off).Unix())
	w.claim("issued in the future", spiffe.CheckVerification, "iat", time.Now().Add(off).Unix())
}

func (w *wrongTokens) headers() {
	w.header("jku", "jku", "https://evil.example.com/keys")
	w.header("another field", "crit2", true)
	w.header("no typ", "typ", nil)
	w.header("typ JOSE", "typ", "JOSE")
	w.header("no kid", "kid", nil)
	w.header("empty kid", "kid", "")
	w.header("kid is a number", "kid", 7)
}

func (w *wrongTokens) algorithms() {
	right := w.claims(func(map[string]any) {})
	unsigned := w.dep.TokenHeader()
	unsigned["alg"] = "none"
	w.add("alg is none", spiffe.ServiceWorkloadAPI, spiffe.CheckHeader,
		spiffetest.Unsigned(w.tb, unsigned, right))

	// The public key as the shared secret of HS256.
	public, ok := w.dep.TokenKeys()(w.dep.KeyID)
	if !ok {
		w.tb.Fatal("no token key")
	}

	secret, err := x509.MarshalPKIXPublicKey(public)
	must(w.tb, err)

	shared := w.dep.TokenHeader()
	shared["alg"] = "HS256"
	w.add("HS256 with the public key", spiffe.ServiceWorkloadAPI, spiffe.CheckHeader,
		spiffetest.Sign(w.tb, secret, shared, right))
}

// signatures are tokens that the server's token key didn't sign.
func (w *wrongTokens) signatures() {
	right := w.claims(func(map[string]any) {})
	attacker, attackerPublic := spiffetest.NewKey(w.tb)

	// The key of the attacker is in the header, and signs the token.
	var embedded jose.JSONWebKey

	embedded.Key = attackerPublic
	inside := w.dep.TokenHeader()
	inside["jwk"] = embedded
	w.add("a key inside the header", spiffe.ServiceWorkloadAPI, spiffe.CheckHeader,
		spiffetest.Sign(w.tb, attacker.Reveal(), inside, right))
	w.add("signed with another key", spiffe.ServiceWorkloadAPI, spiffe.CheckVerification,
		spiffetest.Sign(w.tb, attacker.Reveal(), w.dep.TokenHeader(), right))

	other := spiffetest.NewAuthority(w.tb, otherDomain)
	w.add("another deployment's token", spiffe.ServiceWorkloadAPI, spiffe.CheckVerification,
		other.WorkloadToken(w.tb, workloadA, spiffe.ServiceWorkloadAPI))

	// Both deployments have the same name, and the kid is even the same.
	namesake := spiffetest.NewAuthority(w.tb, prodDomain)
	namesake.KeyID = w.dep.KeyID
	w.add("a deployment with the same name", spiffe.ServiceWorkloadAPI, spiffe.CheckVerification,
		namesake.WorkloadToken(w.tb, workloadA, spiffe.ServiceWorkloadAPI))
}

func (w *wrongTokens) forms() {
	w.signed("more than 4 KiB", spiffe.CheckForm, func(claims map[string]any) {
		claims["padding"] = strings.Repeat("a", spiffe.MaxProofBytes)
	})

	good := w.dep.WorkloadToken(w.tb, workloadA, spiffe.ServiceWorkloadAPI).Reveal()
	for name, value := range map[string]string{
		"two parts": good[:strings.LastIndex(good, ".")], "four parts": good + ".e30",
		"a space": good + " ", "a newline": good[:10] + "\n" + good[10:], "padding": good + "=",
		"a header that isn't base64": "a.e30.e30", "a header that isn't JSON": "bm8.e30.e30",
		"JSON": `{"payload":"e30","signatures":[]}`, "empty": "",
	} {
		w.add(name, spiffe.ServiceWorkloadAPI, spiffe.CheckForm, spiffe.NewSecret(value))
	}

	for name, authorization := range map[string]string{
		"no Bearer": good, "bearer in small letters": "bearer " + good, "Basic": "Basic " + good,
	} {
		value := spiffe.NewSecret(authorization)
		run := func() error { return w.dep.checkWorkload(value, spiffe.ServiceWorkloadAPI) }
		w.cases = append(w.cases,
			failure{name, []spiffe.Secret{spiffe.NewSecret(good)}, run, spiffe.CheckForm})
	}
}

// tokenOddities are the tokens of the trial, and the other wrong ones.
func tokenOddities(tb testing.TB, dep deployment) []failure {
	tb.Helper()

	workload, err := spiffe.WorkloadID(dep.Domain, workloadA)
	must(tb, err)

	wrong := &wrongTokens{tb: tb, dep: dep, workload: workload, cases: nil}
	for _, build := range []func(){
		wrong.audiences, wrong.subjects, wrong.numbers, wrong.times,
		wrong.headers, wrong.algorithms, wrong.signatures, wrong.forms,
	} {
		build()
	}

	return wrong.cases
}

func TestTokenOddities(t *testing.T) {
	t.Parallel()

	for _, row := range tokenOddities(t, newDeployment(t)) {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			refused(t, row.run(), row.want)
		})
	}
}

// A token that's too long fails before a key is even looked up, so before any
// signature gets checked.
func TestLongTokenStopsFirst(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	lookups := 0
	keys := func(keyID string) (crypto.PublicKey, bool) {
		lookups++

		return dep.TokenKeys()(keyID)
	}
	workload, err := spiffe.WorkloadID(dep.Domain, workloadA)
	must(t, err)

	claims := dep.TokenClaims(t, workload, spiffe.ServiceAPI)
	sized := func(padding int) spiffe.Secret {
		claims["padding"] = strings.Repeat("a", padding)

		return dep.SignToken(t, dep.TokenHeader(), claims)
	}

	long := sized(spiffe.MaxProofBytes)
	_, err = spiffe.CheckWorkloadToken(spiffetest.Bearer(long), dep.Domain, spiffe.ServiceAPI, keys)
	refused(t, err, spiffe.CheckForm)

	if lookups != 0 || len(long.Reveal()) <= spiffe.MaxProofBytes {
		t.Errorf("looked %d keys up for %d bytes", lookups, len(long.Reveal()))
	}

	short := sized(2500)
	_, err = spiffe.CheckWorkloadToken(
		spiffetest.Bearer(short),
		dep.Domain,
		spiffe.ServiceAPI,
		keys,
	)
	refused(t, err, works)

	if lookups != 1 || len(short.Reveal()) > spiffe.MaxProofBytes {
		t.Errorf("looked %d keys up for %d bytes", lookups, len(short.Reveal()))
	}
}

func TestParts(t *testing.T) {
	t.Parallel()

	// The bubble's clock starts in 2000, and only moves when the test sleeps.
	spiffetest.FillEncoders(t)
	synctest.Test(t, func(t *testing.T) {
		dep := newDeployment(t)
		workload, err := spiffe.WorkloadID(dep.Domain, workloadA)
		must(t, err)

		claims := dep.TokenClaims(t, workload, spiffe.ServiceWorkloadAPI)
		claims[spiffe.ClaimInstance] = 7
		claims["jti"] = "record"

		got, err := spiffe.CheckWorkloadToken(
			spiffetest.Bearer(dep.SignToken(t, dep.TokenHeader(), claims)),
			dep.Domain, spiffe.ServiceWorkloadAPI, dep.TokenKeys(),
		)
		must(t, err)

		want := spiffe.WorkloadToken{
			Subject:  workload,
			Instance: 7,
			ID:       "record",
			Expiry: time.Now().
				Add(5 * time.Minute).
				UTC(),
			VouchedAt: time.Unix(time.Now().Unix(), 0),
		}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})
}

// The token for the API has no vouched_at, and a join token no instance.
func TestOtherParts(t *testing.T) {
	t.Parallel()

	spiffetest.FillEncoders(t)
	synctest.Test(t, func(t *testing.T) {
		dep := newDeployment(t)

		api, err := spiffe.CheckWorkloadToken(
			spiffetest.Bearer(dep.WorkloadToken(t, workloadA, spiffe.ServiceAPI)),
			dep.Domain, spiffe.ServiceAPI, dep.TokenKeys(),
		)
		must(t, err)

		if !api.VouchedAt.IsZero() || api.Instance != 1 {
			t.Errorf("got %+v", api)
		}

		join := dep.joinToken(t)
		if join.Subject != dep.joinSubject(t) || join.ID == "" ||
			!join.Expiry.Equal(time.Now().Add(5*time.Minute)) {
			t.Errorf("got %+v", join)
		}

		afSubject, err := spiffe.AFTokenID(dep.Domain, afSignInA)
		must(t, err)

		afToken, err := spiffe.CheckAFToken(
			spiffetest.Bearer(dep.AFToken(t, afSignInA)), dep.Domain, dep.TokenKeys(),
		)
		must(t, err)

		if afToken.Subject != afSubject || afToken.ID == "" ||
			!afToken.Expiry.Equal(time.Now().Add(5*time.Minute)) {
			t.Errorf("got %+v", afToken)
		}
	})
}

// The library allows one minute between the clocks.
func TestTokenEnds(t *testing.T) {
	t.Parallel()

	spiffetest.FillEncoders(t)
	synctest.Test(t, func(t *testing.T) {
		dep := newDeployment(t)
		authorization := spiffetest.Bearer(dep.WorkloadToken(t, workloadA, spiffe.ServiceAPI))
		afAuth := spiffetest.Bearer(dep.AFToken(t, afSignInA))

		time.Sleep(5*time.Minute + 59*time.Second)
		refused(t, dep.checkWorkload(authorization, spiffe.ServiceAPI), works)
		refused(t, dep.checkAFToken(afAuth), works)
		time.Sleep(2 * time.Second)
		refused(t, dep.checkWorkload(authorization, spiffe.ServiceAPI), spiffe.CheckVerification)
		refused(t, dep.checkAFToken(afAuth), spiffe.CheckVerification)
	})
}

// A route of this package's callers never takes a workload's token at the worker or af
// API, and no domain has no audience.
func TestNoSuchRoute(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	authorization := spiffetest.Bearer(dep.WorkloadToken(t, workloadA, spiffe.ServiceAPI))

	refused(t, dep.checkWorkload(authorization, spiffe.ServiceWorkerAPI), spiffe.CheckVerification)
	refused(t, dep.checkWorkload(authorization, spiffe.ServiceAFAPI), spiffe.CheckVerification)
	refused(t, dep.checkWorkload(authorization, "other"), spiffe.CheckVerification)
}
