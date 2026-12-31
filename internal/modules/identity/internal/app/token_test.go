// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"crypto"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
)

var errNoTokenKey = errors.New("no key of this ID")

// verified checks a token with go-jose against the keys that the authority gives out, and
// returns its header and claims.
func verified(
	t *testing.T, issuer *app.Issuer, token identity.Token,
) (jose.Header, map[string]any, error) {
	t.Helper()

	parsed, err := jose.ParseSignedCompact(
		string(token.Value.Reveal()), []jose.SignatureAlgorithm{jose.ES256},
	)
	parsed = must(t, parsed, err)

	keys, err := issuer.TokenKeys()
	if err != nil {
		t.Fatal(err)
	}

	header := parsed.Signatures[0].Protected

	key, found := keys[header.KeyID]
	if !found {
		return header, nil, errNoTokenKey
	}

	payload, err := parsed.Verify(key)
	if err != nil {
		return header, nil, errors.Join(err)
	}

	var claims map[string]any

	err = json.Unmarshal(payload, &claims)
	if err != nil {
		t.Fatal(err)
	}

	return header, claims, nil
}

// noZeroTime is a token that no worker vouched for.
const noZeroTime = 0

// wanted is a workload's token with these fields.
func wanted(
	workloadID string, instance uint64, audience identity.Audience, vouched int64,
) identity.WorkloadToken {
	var token identity.WorkloadToken

	token.WorkloadID, token.Instance, token.Audience = workloadID, instance, audience

	if vouched != noZeroTime {
		token.VouchedAt = time.Unix(vouched, 0)
	}

	return token
}

// expected is what a token has to say.
type expected struct {
	token             identity.Token
	subject, audience string
	lifetime          time.Duration
	instance          uint64
	vouched           int64
}

func (want expected) claims(t *testing.T) []byte {
	t.Helper()

	id := "spiffe://" + trustDomain
	all := map[string]any{
		"sub": id + want.subject,
		"aud": []string{id + "/service/" + want.audience},
		"iat": noon().Unix(),
		"exp": noon().Add(want.lifetime).Unix(),
		"jti": want.token.ID,
	}

	if want.instance != 0 {
		all["https://afakt.internal/instance"] = want.instance
	}

	if want.vouched != 0 {
		all["https://afakt.internal/vouched_at"] = want.vouched
	}

	encoded, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}

	return encoded
}

// checkHeader expects alg, typ and kid, and nothing else.
func checkHeader(t *testing.T, header jose.Header) {
	t.Helper()

	if header.Algorithm != "ES256" || header.KeyID == "" || header.JSONWebKey != nil ||
		header.Nonce != "" || len(header.ExtraHeaders) != 1 || header.ExtraHeaders["typ"] != "JWT" {
		t.Errorf("header %+v", header)
	}
}

func (want expected) check(t *testing.T, issuer *app.Issuer) {
	t.Helper()

	header, claims, err := verified(t, issuer, want.token)
	if err != nil {
		t.Fatal(want.audience, err)
	}

	checkHeader(t, header)

	got, err := json.Marshal(claims)
	if err != nil || !slices.Equal(got, want.claims(t)) {
		t.Errorf("%s: claims %s, want %s", want.audience, got, want.claims(t))
	}

	if !want.token.ExpiresAt.Equal(noon().Add(want.lifetime)) || len(want.token.ID) != 26 {
		t.Errorf("%s: ID %q, ends %v", want.audience, want.token.ID, want.token.ExpiresAt)
	}
}

func TestTokens(t *testing.T) {
	t.Parallel()

	issuer := newServer(t).start(t)
	vouched := noon().Add(-time.Hour).Unix()
	issued := func(audience identity.Audience, when int64) identity.Token {
		t.Helper()

		token, err := issuer.WorkloadToken(wanted(workload, 7, audience, when))
		if err != nil {
			t.Fatal(err)
		}

		return token
	}

	join, err := issuer.JoinToken("token-1")
	if err != nil {
		t.Fatal(err)
	}

	subject := "/workload/" + workload

	for _, want := range []expected{
		{join, "/worker-token/token-1", "worker-api", 5 * time.Minute, 0, 0},
		{
			issued(identity.AudienceWorkloadAPI, vouched), subject, "workload-api",
			15 * time.Minute, 7, vouched,
		},
		{issued(identity.AudienceAPI, noZeroTime), subject, "api", 5 * time.Minute, 7, 0},
		{issued(identity.AudienceModels, noZeroTime), subject, "llm", 5 * time.Minute, 7, 0},
	} {
		want.check(t, issuer)
	}
}

func TestRefusedTokens(t *testing.T) {
	t.Parallel()

	issuer := newServer(t).start(t)
	when := noon().Unix()

	for name, refused := range map[string]identity.WorkloadToken{
		"no instance":         wanted(workload, 0, identity.AudienceAPI, noZeroTime),
		"the join's":          wanted(workload, 1, "worker-api", noZeroTime),
		"no audience":         wanted(workload, 1, "", noZeroTime),
		"nobody vouched":      wanted(workload, 1, identity.AudienceWorkloadAPI, noZeroTime),
		"vouched for the API": wanted(workload, 1, identity.AudienceAPI, when),
	} {
		_, err := issuer.WorkloadToken(refused)
		if !errors.Is(err, identity.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A token from before a restart fails, and one of yesterday's key works for an hour more.
func TestTokenOfAnotherStart(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.start(t)

	before, err := issuer.JoinToken("t")
	if err != nil {
		t.Fatal(err)
	}

	again := server.start(t)

	// Not only its key ID is gone: no key of this start fits its signature.
	if signedByOneOf(t, tokenKeys(t, again), before) {
		t.Error("a token from before the restart passes")
	}

	server.advance(24*time.Hour - time.Second)

	old, err := again.JoinToken("t")
	if err != nil {
		t.Fatal(err)
	}

	first := onlyKey(t, again)

	// A day after the start, the next token has a new key.
	server.advance(time.Second)

	fresh, err := again.JoinToken("t")
	if err != nil {
		t.Fatal(err)
	}

	server.advance(time.Hour - time.Second)

	for _, token := range []identity.Token{old, fresh} {
		_, _, err = verified(t, again, token)
		if err != nil {
			t.Error("within the hour:", err)
		}
	}

	server.advance(time.Second)

	if signedByOneOf(t, tokenKeys(t, again), old) {
		t.Error("yesterday's key works after its hour")
	}

	if _, found := tokenKeys(t, again)[first]; found {
		t.Error("yesterday's key is still there")
	}

	// A server that signed nothing for days keeps no old key.
	server.advance(72 * time.Hour)

	if keys := tokenKeys(t, again); len(keys) != 1 {
		t.Errorf("%d keys after three quiet days", len(keys))
	}
}

// signedByOneOf tries each key, whatever key ID the token names.
func signedByOneOf(t *testing.T, keys map[string]crypto.PublicKey, token identity.Token) bool {
	t.Helper()

	parsed, err := jose.ParseSignedCompact(
		string(token.Value.Reveal()), []jose.SignatureAlgorithm{jose.ES256},
	)
	parsed = must(t, parsed, err)

	for _, key := range keys {
		_, err = parsed.Verify(key)
		if err == nil {
			return true
		}
	}

	return false
}

func tokenKeys(t *testing.T, issuer *app.Issuer) map[string]crypto.PublicKey {
	t.Helper()

	keys, err := issuer.TokenKeys()
	if err != nil {
		t.Fatal(err)
	}

	return keys
}

func onlyKey(t *testing.T, issuer *app.Issuer) string {
	t.Helper()

	ids := slices.Collect(maps.Keys(tokenKeys(t, issuer)))
	if len(ids) != 1 {
		t.Fatalf("keys %q", ids)
	}

	return ids[0]
}
