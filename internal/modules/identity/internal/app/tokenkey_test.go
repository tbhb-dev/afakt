// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"crypto"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/pki"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

const (
	tokenItem = "token-"
	day       = identity.TokenKeyLifetime
)

// keyID is the key ID in a token's header.
func keyID(t *testing.T, token identity.Token) string {
	t.Helper()

	parsed, err := jose.ParseSignedCompact(
		string(token.Value.Reveal()), []jose.SignatureAlgorithm{jose.ES256},
	)
	parsed = must(t, parsed, err)

	return parsed.Signatures[0].Protected.KeyID
}

// signs issues a token and checks it, and returns the ID of the key that signed it.
func (s *server) signs(t *testing.T, issuer *app.Issuer) string {
	t.Helper()

	token := s.join(t, issuer)

	_, _, err := verified(t, issuer, token)
	if err != nil {
		t.Fatal("a token fails at once:", err)
	}

	return keyID(t, token)
}

// items are the names in the store.
func (s *server) items(t *testing.T) []string {
	t.Helper()

	items, err := s.keys.List(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}

	return items
}

// storeHasSigningKey expects the authority's key, the private key that signs, and nothing
// else.
func (s *server) storeHasSigningKey(t *testing.T, issuer *app.Issuer) {
	t.Helper()

	want := []string{keyItem, tokenItem + s.signs(t, issuer)}
	if items := s.items(t); !slices.Equal(items, want) {
		t.Errorf("the store has %q, want %q", items, want)
	}
}

// rows are the key IDs in the database, the newest first.
func (s *server) rows(t *testing.T) []string {
	t.Helper()

	rows, err := s.records.Records.ReadTokenKeys(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}

	return ids
}

// checkAuthorityKept fails if the module deleted or replaced the authority's key.
func (s *server) checkAuthorityKept(t *testing.T, key []byte) {
	t.Helper()

	if slices.Contains(s.keys.deleted, keyItem) || !bytes.Equal(s.keys.value(t), key) ||
		s.keys.writes != 1 {
		t.Errorf("the authority's key: %d writes, and deleted %q", s.keys.writes, s.keys.deleted)
	}
}

// The start uses the newest key that's less than a day old, and after a day another. The
// old private key goes, and the old row after [identity.TokenKeyGrace].
func TestTokenKeyChange(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	first := server.signs(t, server.start(t))
	authority := server.keys.value(t)

	server.advance(day - time.Second)

	if server.signs(t, server.start(t)) != first {
		t.Error("another key before a day")
	}

	server.advance(time.Second)

	issuer := server.start(t)
	second := server.signs(t, issuer)

	server.storeHasSigningKey(t, issuer)

	if second == first || !slices.Equal(server.rows(t), []string{second, first}) {
		t.Errorf("after a day: keys %q and %q, rows %q", first, second, server.rows(t))
	}

	server.advance(identity.TokenKeyGrace - time.Second)
	server.signs(t, issuer)

	if !slices.Contains(server.rows(t), first) {
		t.Errorf("before the grace ends: rows %q", server.rows(t))
	}

	server.advance(time.Second)

	after := server.signs(t, issuer)

	want := []string{after}
	if after != second {
		want = []string{after, second}
	}

	if !slices.Equal(server.rows(t), want) {
		t.Errorf("after the grace: rows %q, want %q", server.rows(t), want)
	}

	server.checkAuthorityKept(t, authority)
}

// forgetTokenKeys takes the rows of the token keys out, and sets the clock back.
func (s *server) forgetTokenKeys(t *testing.T) {
	t.Helper()

	for _, id := range s.rows(t) {
		err := s.records.DeleteTokenKey(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
	}

	*s.now = noon()
}

// sequence is one order of tokens, restarts, changes of the key and waits.
type sequence struct {
	t      *testing.T
	server *server
	issuer *app.Issuer
	// current signs, and replaced says when each earlier key stopped to.
	current  string
	replaced map[string]time.Time
	tokens   []identity.Token
}

func (s *sequence) issue(draw *rapid.T) {
	audience := rapid.SampledFrom([]identity.Audience{
		identity.AudienceWorkloadAPI, identity.AudienceAPI, identity.AudienceModels,
	}).Draw(draw, "audience")

	vouched, lifetime := int64(noZeroTime), identity.TokenLifetime
	if audience == identity.AudienceWorkloadAPI {
		vouched, lifetime = s.server.now.Unix(), identity.WorkloadAPITokenLifetime
	}

	token, err := s.issuer.WorkloadToken(s.t.Context(), wanted(workload, 1, audience, vouched))
	if err != nil {
		draw.Fatal(err)
	}

	if !token.ExpiresAt.Equal(s.server.now.Add(lifetime)) {
		draw.Fatalf("a token of %s ends at %v", audience, token.ExpiresAt)
	}

	s.tokens = append(s.tokens, token)
}

func (s *sequence) wait(draw *rapid.T) {
	// Minutes within a token's life, around the old key's grace, and past one key's day.
	spans := rapid.SampledFrom([]int{
		4, 20, 70, int((identity.TokenKeyGrace + time.Hour) / time.Minute),
	})
	minutes := rapid.IntRange(1, spans.Draw(draw, "span")).Draw(draw, "minutes")
	s.server.advance(time.Duration(minutes) * time.Minute)
}

func (s *sequence) restart(*rapid.T) { s.issuer = s.server.start(s.t) }

// lose takes the private key out of the store, so that the next start changes the key. A
// restart takes some time, and two keys are never of the same instant.
func (s *sequence) lose(draw *rapid.T) {
	err := s.server.keys.Delete(s.t.Context(), tokenItem+s.current)
	if err != nil {
		draw.Fatal(err)
	}

	s.server.advance(time.Second)
	s.restart(draw)
}

// check holds after each step. A token works until its end, however many restarts came in
// between, and no key works past [identity.TokenKeyGrace] after the next one replaced it.
func (s *sequence) check(draw *rapid.T) {
	current := s.server.signs(s.t, s.issuer)
	if s.current != "" && current != s.current {
		s.replaced[s.current] = *s.server.now
	}

	s.current = current
	s.checkKeys(draw)

	items := s.server.items(s.t)
	if !slices.Equal(items, []string{keyItem, tokenItem + current}) ||
		slices.Contains(s.server.keys.deleted, keyItem) {
		draw.Fatalf("the store has %q", items)
	}
}

func (s *sequence) checkKeys(draw *rapid.T) {
	keys := tokenKeys(s.t, s.issuer)

	for id, at := range s.replaced {
		if _, found := keys[id]; found && !s.server.now.Before(at.Add(identity.TokenKeyGrace)) {
			draw.Fatalf("a key works %v after it was replaced", s.server.now.Sub(at))
		}
	}

	for _, token := range s.tokens {
		if s.server.now.Before(token.ExpiresAt) && !signedByOneOf(s.t, keys, token) {
			draw.Fatalf("a token fails %v before its end", token.ExpiresAt.Sub(*s.server.now))
		}
	}
}

func TestTokenKeysInAnyOrder(t *testing.T) {
	t.Parallel()

	// One database serves all sequences, because making one takes longest.
	server := newServer(t)
	server.start(t)
	authority := server.keys.value(t)

	rapid.Check(t, func(draw *rapid.T) {
		server.forgetTokenKeys(t)
		run := &sequence{
			t: t, server: server, issuer: server.start(t), current: "",
			replaced: map[string]time.Time{}, tokens: nil,
		}

		draw.Repeat(map[string]func(*rapid.T){
			"issue": run.issue, "wait": run.wait, "restart": run.restart, "lose": run.lose,
			"": run.check,
		})

		server.checkAuthorityKept(t, authority)
	})
}

// stop is a point of a change of the key at which the program can stop.
type stop struct {
	name string
	on   func(*server)
}

func stops() []stop {
	return []stop{
		{"the store takes no key", func(s *server) { s.keys.refused = errCrash }},
		{"after a key without reply", func(s *server) { s.keys.lost = errCrash }},
		{"the lock lost in the store", func(s *server) {
			s.keys.waiting = func() { s.lock.err = ownership.ErrServerLockLost }
		}},
		{"before the row", func(s *server) { s.records.keyInsert = errCrash }},
		{"after a row without reply", func(s *server) { s.records.keyCommit = errCrash }},
		{"before the old key is deleted", func(s *server) { s.keys.kept = errCrash }},
		{"before the old row is deleted", func(s *server) { s.records.keyDelete = errCrash }},
	}
}

// repair is the next run of the program, on a computer that works.
func (s *server) repair() {
	s.keys.refused, s.keys.lost, s.keys.kept, s.keys.waiting = nil, nil, nil, nil
	s.records.keyInsert, s.records.keyCommit, s.records.keyDelete = nil, nil, nil
	s.lock.err = nil
}

// After a stop at any point of a change, the next start works, signs with a key that it
// has, and leaves no other private key in the store.
func TestStoppedChange(t *testing.T) {
	t.Parallel()

	for _, stop := range stops() {
		t.Run(stop.name, func(t *testing.T) {
			t.Parallel()

			server := newServer(t)
			issuer := server.start(t)
			authority := server.keys.value(t)

			server.advance(day)
			stop.on(server)

			// The program stops in this change, whatever the call says.
			_, _ = issuer.JoinToken(t.Context(), "t")

			server.advance(time.Hour)
			server.repair()

			next := server.start(t)
			server.storeHasSigningKey(t, next)
			server.checkAuthorityKept(t, authority)

			// The row that signs is the newest, and no row stays for good.
			current := server.signs(t, next)
			if rows := server.rows(t); len(rows) == 0 || rows[0] != current {
				t.Errorf("rows %q, and %q signs", rows, current)
			}

			server.advance(identity.TokenKeyGrace)

			after := server.signs(t, next)

			want := []string{after}
			if after != current {
				want = []string{after, current}
			}

			if !slices.Equal(server.rows(t), want) {
				t.Errorf("rows %q, want %q", server.rows(t), want)
			}
		})
	}
}

// The first start of a database stops too.
func TestStoppedFirstKey(t *testing.T) {
	t.Parallel()

	for _, stop := range stops()[:5] {
		t.Run(stop.name, func(t *testing.T) {
			t.Parallel()

			server := newServer(t)
			server.start(t)
			server.forgetTokenKeys(t) // A database with an authority and no key.
			stop.on(server)

			err := server.issuer().Start(t.Context())
			if err == nil {
				t.Fatal("the start didn't stop")
			}

			server.repair()
			server.storeHasSigningKey(t, server.start(t))
		})
	}
}

// otherKey is a private key that no row has.
func otherKey(t *testing.T) []byte {
	t.Helper()

	key, err := pki.PKI{}.NewKey()
	if err != nil {
		t.Fatal(err)
	}

	return key.Reveal()
}

// A row whose private key is gone, or isn't its own, gets a successor and a warning. Its
// tokens still pass.
func TestMissingTokenKey(t *testing.T) {
	t.Parallel()

	for name, value := range map[string]func(*testing.T) []byte{
		"gone":        nil,
		"garbage":     func(*testing.T) []byte { return []byte("made-up") },
		"another key": otherKey,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkMissingKey(t, value)
		})
	}
}

// checkMissingKey puts what value returns in place of the signing key, or nothing, and
// starts again.
func checkMissingKey(t *testing.T, value func(*testing.T) []byte) {
	t.Helper()

	server := newServer(t)
	issuer := server.start(t)
	before := server.join(t, issuer)
	first := keyID(t, before)

	err := server.keys.Delete(t.Context(), tokenItem+first)
	if err == nil && value != nil {
		_, err = server.keys.Put(t.Context(), tokenItem+first, value(t))
	}

	if err != nil {
		t.Fatal(err)
	}

	server.advance(time.Second)

	next := server.start(t)
	server.storeHasSigningKey(t, next)

	if server.signs(t, next) == first || !signedByOneOf(t, tokenKeys(t, next), before) {
		t.Error("no new key, or the old one's tokens fail")
	}

	log := server.log.String()
	if !strings.Contains(log, "level=WARN") || !strings.Contains(log, first) {
		t.Error("no warning:", log)
	}
}

// A store that doesn't answer for the token key makes no other.
func TestTokenKeyOutOfReach(t *testing.T) {
	t.Parallel()

	for failure, want := range map[error]error{
		secrets.ErrSecretStoreLocked:      identity.ErrKeyLocked,
		secrets.ErrSecretStoreUnavailable: identity.ErrKeyUnavailable,
		secrets.ErrSecretStoreUnanswered:  identity.ErrKeyUnavailable,
		secrets.ErrSecretStoreDenied:      identity.ErrKeyBroken,
	} {
		t.Run(failure.Error(), func(t *testing.T) {
			t.Parallel()

			server := newServer(t)
			first := server.signs(t, server.start(t))
			made := len(*server.pki.made)
			// The authority's key comes, and the token key doesn't.
			server.keys.FailAfter(1, failure)

			err := server.issuer().Start(t.Context())
			if !errors.Is(err, want) || len(*server.pki.made) != made {
				t.Errorf("Start() = %v, with %d new keys", err, len(*server.pki.made)-made)
			}

			server.keys.Fail(nil)

			if server.signs(t, server.start(t)) != first {
				t.Error("another key after the store's return")
			}
		})
	}
}

// A database that can't list its keys isn't one without any.
func TestTokenKeysOutOfReach(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	server.start(t)
	made := len(*server.pki.made)
	server.records.keyFetch = errCrash

	err := server.issuer().Start(t.Context())
	if !errors.Is(err, errCrash) || len(*server.pki.made) != made {
		t.Errorf("Start() = %v", err)
	}
}

// A change that fails leaves the current key to sign. The server tries again at most once
// a minute, and after a second day with the same key it says why it can't.
func TestChangeThatFails(t *testing.T) {
	t.Parallel()

	for _, stop := range stops()[:5] {
		if stop.name == "the lock lost in the store" {
			continue // Without the lock, nothing signs.
		}

		t.Run(stop.name, func(t *testing.T) {
			t.Parallel()

			server := newServer(t)
			issuer := server.start(t)
			first := server.signs(t, issuer)

			server.advance(day)
			stop.on(server)
			checkTriesAgain(t, server, issuer, first)
			checkSecondDay(t, server, issuer, first)
		})
	}
}

// checkTriesAgain expects the first key to sign on, with one try in each minute.
func checkTriesAgain(t *testing.T, server *server, issuer *app.Issuer, first string) {
	t.Helper()

	made := len(*server.pki.made)

	for _, step := range []time.Duration{0, time.Minute - time.Second, time.Second} {
		server.advance(step)

		if server.signs(t, issuer) != first {
			t.Fatal("another key after a change that failed")
		}
	}

	if tries := len(*server.pki.made) - made; tries != 2 {
		t.Errorf("%d tries in a minute and a bit", tries)
	}

	// The store never has more than one key of a change that failed.
	if !strings.Contains(server.log.String(), "level=WARN") || len(server.items(t)) > 3 {
		t.Errorf("no warning, or the store has %q", server.items(t))
	}
}

// checkSecondDay expects the error from the end of the second day until a change works.
func checkSecondDay(t *testing.T, server *server, issuer *app.Issuer, first string) {
	t.Helper()

	*server.now = noon().Add(2*day - time.Second)

	if server.signs(t, issuer) != first {
		t.Error("another key before the end of the second day")
	}

	server.advance(time.Second)

	for range 2 { // Also without another try.
		_, err := issuer.JoinToken(t.Context(), "t")
		if !errors.Is(err, errCrash) {
			t.Error("after the second day:", err)
		}
	}

	server.repair()
	server.advance(time.Minute)
	server.storeHasSigningKey(t, issuer)

	if server.signs(t, issuer) == first {
		t.Error("no new key once the change works")
	}
}

// A row whose write got no answer goes at the next try. It would otherwise end the grace
// of the key that went on to sign, before that key was replaced.
func TestRowWithoutReply(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.start(t)
	first := server.signs(t, issuer)

	server.advance(day)

	server.records.keyCommit = errCrash
	server.signs(t, issuer)

	// The next tries stop before they get to a new row.
	server.records.keyCommit, server.keys.refused = nil, errCrash
	wait := min(identity.TokenKeyGrace, day) - time.Minute
	server.advance(wait)

	token, err := issuer.WorkloadToken(t.Context(),
		wanted(workload, 1, identity.AudienceWorkloadAPI, server.now.Unix()))
	if err != nil || keyID(t, token) != first {
		t.Fatal("the first key didn't go on:", err)
	}

	server.repair()
	server.advance(time.Minute)
	server.signs(t, issuer)
	server.advance(identity.TokenKeyGrace - wait + time.Minute)

	if !signedByOneOf(t, tokenKeys(t, server.start(t)), token) {
		t.Error("a token fails before its end")
	}
}

// signings asks for each thing that the authority signs.
func signings(t *testing.T, issuer *app.Issuer) map[string]func() error {
	t.Helper()

	ctx := t.Context()
	asked := plainRequest(t)

	return map[string]func() error{
		"a join token": func() error {
			_, err := issuer.JoinToken(ctx, "t")

			return err
		},
		"a workload's token": func() error {
			_, err := issuer.WorkloadToken(ctx,
				wanted(workload, 1, identity.AudienceAPI, noZeroTime))

			return err
		},
		"a worker's certificate": func() error {
			_, err := issuer.WorkerCertificate(ctx, worker, asked)

			return err
		},
		"a workload's certificate": func() error {
			_, err := issuer.WorkloadCertificate(ctx, workload, asked)

			return err
		},
		"the server's certificate": func() error {
			_, err := issuer.ServerCertificate(ctx)

			return err
		},
	}
}

// A server that lost its lock signs nothing, also when it lost it during a change.
func TestNoSignatureWithoutTheLock(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.start(t)
	signed := server.lock.signed

	for _, lost := range []error{ownership.ErrUnavailable, ownership.ErrServerLockLost} {
		server.lock.err = lost

		for name, sign := range signings(t, issuer) {
			err := sign()
			if !errors.Is(err, lost) || server.lock.signed != signed {
				t.Errorf("%s with %v: %v", name, lost, err)
			}
		}
	}

	server.lock.err = nil
	server.advance(day)
	server.keys.waiting = func() { server.lock.err = ownership.ErrServerLockLost }

	_, err := issuer.JoinToken(t.Context(), "t")
	if !errors.Is(err, ownership.ErrServerLockLost) || server.lock.signed != signed ||
		len(server.rows(t)) != 1 {
		t.Errorf("a token after the lock went during a change: %v", err)
	}
}

// Each signature has a check of the lock of its own, after whatever the store did. The
// certificate that the server already has needs none.
func TestEachSignatureChecksTheLock(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.start(t)

	for range 3 {
		for name, sign := range signings(t, issuer) {
			err := sign()
			if err != nil {
				t.Error(name, err)
			}
		}

		server.advance(day) // The next round changes the key.
	}

	if server.lock.unchecked != 0 || server.lock.signed < 3*4 {
		t.Errorf("%d of %d signatures without a check", server.lock.unchecked, server.lock.signed)
	}

	_, err := issuer.ServerCertificate(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	server.lock.err = ownership.ErrServerLockLost

	_, err = issuer.ServerCertificate(t.Context())
	if err != nil {
		t.Error("the certificate that exists:", err)
	}
}

// What the database keeps of a token key is its public half.
func TestTokenKeyRow(t *testing.T) {
	t.Parallel()

	server := newServer(t)
	issuer := server.start(t)
	rows, err := server.records.Records.ReadTokenKeys(t.Context())

	if err != nil || len(rows) != 1 || !rows[0].MadeAt.Equal(noon()) {
		t.Fatalf("rows %+v, %v", rows, err)

		return // For the nil analyzer.
	}

	public, ok := tokenKeys(t, issuer)[rows[0].ID].(interface {
		Equal(other crypto.PublicKey) bool
	})
	if !ok || !public.Equal(parsedKey(t, rows[0].PublicKey)) {
		t.Error("the row has another public key")
	}
}
