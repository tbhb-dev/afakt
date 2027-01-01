// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"crypto/x509"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/actions"
	"go.tbhb.dev/afakt/internal/modules/secrets"
)

const address = "192.0.2.1"

func afLogin(tokenID, afID string, request secrets.Bytes) identity.AFLogin {
	var login identity.AFLogin

	login.TokenID, login.AFID, login.Request = tokenID, afID, request
	login.Computer, login.Address = computer, address

	return login
}

func (w afWorld) login(
	t *testing.T, login identity.AFLogin,
) (*x509.Certificate, identity.Bundle, error) {
	t.Helper()

	return w.signIns.Login(t.Context(), login)
}

func (w afWorld) refusal(t *testing.T, login identity.AFLogin) error {
	t.Helper()

	_, _, err := w.login(t, login)

	return err
}

// loggedIn is a world whose sign-in A has used a token.
func loggedIn(t *testing.T) (afWorld, identity.AFLogin, *x509.Certificate) {
	t.Helper()

	world := newAFWorld(t)
	token, _ := world.create(t)
	login := afLogin(token.ID, signInA, plainRequest(t))
	certificate, _, err := world.login(t, login)

	return world, login, must(t, certificate, err)
}

func loginRecord(login identity.AFLogin, rule string) audit.Record {
	var record audit.Record

	record.Action, record.Address = actions.AFSignedIn(), login.Address
	record.AFTokenID, record.AFID, record.Computer = login.TokenID, login.AFID, login.Computer
	record.Rule = rule

	return record
}

// A login, its repeat and each refusal have a record.
func TestAFLoginRecords(t *testing.T) {
	t.Parallel()

	world, login, first := loggedIn(t)
	world.server.advance(time.Minute)

	again, bundle, err := world.login(t, login)
	again = must(t, again, err)

	signIns := world.listSignIns(t, signInA)
	if len(signIns) != 1 {
		t.Fatal(signIns)

		return // For the nil analyzer.
	}

	if bundle.TrustDomain != trustDomain || !signIns[0].SignedInAt.Equal(noon()) ||
		!again.NotAfter.Equal(world.server.now.Add(identity.AFCertificateLifetime)) {
		t.Errorf("a repeat: %+v, %v, %+v", bundle, again.NotAfter, signIns)
	}

	used := login
	used.AFID = signInB
	usedErr := world.refusal(t, used)
	unknown := login
	unknown.TokenID = "af_token_01kd2y8m3zf5s9q7v4x6n0t1ab"
	_ = world.refusal(t, unknown) // The records say what these two got.
	late, _ := world.create(t)
	ended := afLogin(late.ID, signInA, login.Request)

	world.server.advance(identity.AFTokenLifetime)
	_ = world.refusal(t, ended)

	if !errors.Is(usedErr, identity.ErrAFTokenUsed) ||
		!strings.Contains(fmt.Sprint(usedErr), login.TokenID) {
		t.Errorf("a used token: %v", usedErr)
	}

	got := slices.DeleteFunc(world.log.Records(), func(record audit.Record) bool {
		return record.Action != actions.AFSignedIn()
	})
	want := []audit.Record{
		loginRecord(login, ""), loginRecord(login, ""), loginRecord(used, "token-used"),
		loginRecord(unknown, "token-refused"), loginRecord(ended, "token-refused"),
	}

	want[0].Actor, want[0].Serial = "superuser", first.SerialNumber.Text(16)
	want[1].Actor, want[1].Serial = "superuser", again.SerialNumber.Text(16)

	for index := range want {
		want[index].KeySHA256 = signIns[0].KeySHA256
	}

	if !slices.Equal(got, want) {
		t.Errorf("records = %+v, want %+v", got, want)
	}
}
