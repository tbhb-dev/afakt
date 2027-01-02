// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/audit/audittest"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/actions"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

func (w afWorld) create(t *testing.T) (identity.AFToken, identity.Token) {
	t.Helper()

	token, signed, err := w.signIns.CreateToken(t.Context(), operator)
	if err != nil {
		t.Fatal(err)
	}

	return token, signed
}

// holds checks the tokens that are left, and what the log got.
func (w afWorld) holds(t *testing.T, records int, want ...identity.AFToken) {
	t.Helper()

	got, err := w.signIns.ListTokens(t.Context())
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ListTokens() = %+v, %v, want %+v", got, err, want)
	}

	if len(w.log.Records()) != records {
		t.Errorf("%d audit records: %+v", records, w.log.Records())
	}
}

func tokenRecord(action audit.Action, token identity.AFToken) audit.Record {
	var record audit.Record

	record.Action, record.Actor = action, operator
	record.AFTokenID, record.ExpiresAt = token.ID, token.ExpiresAt

	return record
}

// slowLog is a log whose write takes a while, as the clock moves on a server between the
// write of a token's row and its signature.
type slowLog struct {
	*audittest.Logger

	server *server
}

func (l slowLog) Log(ctx context.Context, record audit.Record) error {
	l.server.advance(3 * time.Second)

	return l.Logger.Log(ctx, record)
}

func TestCreateAFToken(t *testing.T) {
	t.Parallel()

	world := newAFWorld(t)
	*world.server.now = time.Now() // The check of the token reads the computer's clock.
	want := time.Unix(world.server.now.Add(identity.AFTokenLifetime).Unix(), 0).UTC()
	signIns := app.NewAFSignIns(world.store, world.issuer, slowLog{world.log, world.server})

	token, signed, err := signIns.CreateToken(t.Context(), operator)
	domain, domainErr := spiffe.ParseTrustDomain(trustDomain)
	checked, checkErr := spiffe.CheckAFToken(
		bearer(t, signed, err), domain, tokenKeyFinder(t, world.issuer),
	)

	if errors.Join(domainErr, checkErr) != nil || checked.Subject.Part() != token.ID {
		t.Errorf("the token %s says %+v: %v", token.ID, checked, checkErr)
	}

	if !token.ExpiresAt.Equal(want) || !signed.ExpiresAt.Equal(want) || !token.UsedAt.IsZero() {
		t.Errorf("the row ends at %v and the token at %v, want %v", token.ExpiresAt,
			signed.ExpiresAt, want)
	}

	world.holds(t, 1, token)

	record := tokenRecord(actions.AFTokenCreated(), token)
	if got := world.log.Records(); !reflect.DeepEqual(got, []audit.Record{record}) {
		t.Errorf("the audit records: %+v", got)
	}
}

// Without its record there's no token, and without a signature no string.
func TestCreateAFTokenFails(t *testing.T) {
	t.Parallel()

	world := newAFWorld(t)
	signatures := world.server.lock.signed
	world.log.Err = errCrash

	_, signed, err := world.signIns.CreateToken(t.Context(), operator)
	if !errors.Is(err, errCrash) || len(signed.Value.Reveal()) != 0 ||
		world.server.lock.signed != signatures {
		t.Errorf("without a record: %v", err)
	}

	world.holds(t, 1)

	world.log.Err, world.server.lock.err = nil, ownership.ErrServerLockLost

	_, signed, err = world.signIns.CreateToken(t.Context(), operator)
	if !errors.Is(err, ownership.ErrServerLockLost) || len(signed.Value.Reveal()) != 0 {
		t.Errorf("without a signature: %v", err)
	}

	tokens, err := world.signIns.ListTokens(t.Context())
	if err != nil || len(tokens) != 1 || !tokens[0].UsedAt.IsZero() {
		t.Errorf("the row of the token that wasn't signed: %+v, %v", tokens, err)
	}
}

func TestDeleteAFToken(t *testing.T) {
	t.Parallel()

	world := newAFWorld(t)
	ctx := t.Context()
	used, _ := world.create(t)
	world.server.advance(time.Second)
	unused, _ := world.create(t)

	used.UsedAt, used.AFID = used.CreatedAt, signInA
	used.KeySHA256, used.Computer = strings.Repeat("0", 2*sha256.Size), "studio-2"

	err := world.store.UseAFToken(ctx, used)
	if err != nil {
		t.Fatal(err)
	}

	err = world.signIns.DeleteToken(ctx, operator, used.ID)
	if !errors.Is(err, identity.ErrAFTokenUsed) || !strings.Contains(fmt.Sprint(err), used.ID) {
		t.Errorf("a used token: %v", err)
	}

	world.log.Err = errCrash

	err = world.signIns.DeleteToken(ctx, operator, unused.ID)
	if !errors.Is(err, errCrash) {
		t.Errorf("without a record: %v", err)
	}

	world.holds(t, 3, used, unused)

	world.log.Err = nil

	err = world.signIns.DeleteToken(ctx, operator, unused.ID)
	if err != nil {
		t.Error(err)
	}

	err = world.signIns.DeleteToken(ctx, operator, unused.ID)
	if !errors.Is(err, identity.ErrAFTokenNotFound) {
		t.Errorf("a token that's gone: %v", err)
	}

	world.holds(t, 4, used)

	want := tokenRecord(actions.AFTokenDeleted(), unused)
	if got := world.log.Records(); !reflect.DeepEqual(got[len(got)-1], want) {
		t.Errorf("the record of the deletion: %+v", got[len(got)-1])
	}
}

// Neither a signed token nor a hash of it is in a table, a log, an error or an audit
// record, also when somebody gives one where an ID belongs.
func TestAFTokensStayOutOfText(t *testing.T) {
	t.Parallel()

	world := newAFWorld(t)
	ctx := t.Context()
	token, signed := world.create(t)
	value := signed.Value.Reveal()
	pasted := string(value)
	signature := []byte(pasted[strings.LastIndex(pasted, ".")+1:])

	if len(signature) == 0 || len(signature) == len(pasted) {
		t.Fatal("the token has no signature to search for")
	}

	errs := []error{
		world.signIns.DeleteToken(ctx, operator, pasted),
		world.signIns.DeleteSignIn(ctx, operator, pasted),
	}

	world.signIn(t, signInA)

	signIns, err := world.signIns.ListSignIns(ctx)
	tokens, tokensErr := world.signIns.ListTokens(ctx)

	if errors.Join(err, tokensErr, world.signIns.DeleteSignIn(ctx, operator, signInA),
		world.signIns.DeleteToken(ctx, operator, token.ID)) != nil {
		t.Fatal(err, tokensErr)
	}

	whole, last := sha256.Sum256(value), sha256.Sum256(signature)
	values := [][]byte{value, signature, whole[:], last[:]}

	text := inText(t, errs, signed, signIns, tokens, world.log.Records())
	search(t, "the text", text, values)
	search(t, "the server's log", world.server.log.Bytes(), values)

	for _, file := range databaseFiles(t, world.server.path, world.server.authority(t).Raw) {
		search(t, "the database", file, values)
	}
}
