// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/store"
	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// silent is a log of which these checks read nothing.
type silent struct{}

func (silent) Log(context.Context, audit.Record) error { return nil }

// afServer is one server's sign-ins of af, over records that the checks can wrap.
type afServer struct {
	issuer  *app.Issuer
	signIns *app.AFSignIns
}

// afServer is a server over one of the pools. Its authority lists certificates through
// listing, which is over the same pool.
func (checked world) afServer(
	t *testing.T, records *store.Store, listing app.Records, now *time.Time,
) afServer {
	t.Helper()

	issuer := checked.issuer(listing, now)
	mustOK(t, issuer.Start(t.Context()))

	return afServer{issuer, app.NewAFSignIns(records, issuer, silent{})}
}

// afRequest is a certificate request with a new key.
func (checked world) afRequest(t *testing.T) secrets.Bytes {
	t.Helper()

	key, err := checked.pki.NewKey()
	mustOK(t, err)
	signer, err := checked.pki.Signer(key)
	mustOK(t, err)

	var (
		template x509.CertificateRequest
		block    pem.Block
	)

	block.Type = "CERTIFICATE REQUEST"
	block.Bytes, err = x509.CreateCertificateRequest(rand.Reader, &template, signer)
	mustOK(t, err)

	return secrets.NewBytes(pem.EncodeToMemory(&block))
}

func (s afServer) token(t *testing.T) string {
	t.Helper()

	token, _, err := s.signIns.CreateToken(t.Context(), "uid:501")
	mustOK(t, err)

	return token.ID
}

func (s afServer) login(
	t *testing.T, tokenID, afID string, request secrets.Bytes,
) (*x509.Certificate, error) {
	t.Helper()

	var login identity.AFLogin

	login.TokenID, login.AFID, login.Request = tokenID, afID, request
	login.Computer, login.Address = "2-studio", "192.0.2.1"
	certificate, _, err := s.signIns.Login(t.Context(), login)

	return certificate, err
}

// afIssued is a certificate, and whether it still has to pass the check.
type afIssued struct {
	certificate *x509.Certificate
	id          string
	good        bool
}

// afModel is what a sequence of logins and deletions should have left.
type afModel struct {
	server  afServer
	now     *time.Time
	tokens  []string             // In the order of their making.
	ends    map[string]time.Time // Of each token.
	used    map[string]string    // The ID and key that used a token.
	current map[string]string    // The key of each sign-in.
	issued  []afIssued
}

// forget ends the certificates of a sign-in.
func (m *afModel) forget(id string) {
	for index := range m.issued {
		m.issued[index].good = m.issued[index].good && m.issued[index].id != id
	}
}

// expect says which error a login of caller gets from a token.
func (m *afModel) expect(token, signInID, key string) error {
	used := m.used[token]

	switch {
	case used != "" && used != signInID+" "+key:
		return identity.ErrAFTokenUsed
	case !m.now.Before(m.ends[token]):
		return identity.ErrAFTokenRefused
	case used != "" && m.current[signInID] != key:
		return identity.ErrAFTokenUsed
	default:
		return nil
	}
}

func (m *afModel) login(t *testing.T, draw *rapid.T, signInID string, requests []secrets.Bytes) {
	t.Helper()

	if len(m.tokens) == 0 {
		return
	}

	token := rapid.SampledFrom(m.tokens).Draw(draw, "token")
	key := rapid.IntRange(0, len(requests)-1).Draw(draw, "key")
	keyName := strconv.Itoa(key)
	want := m.expect(token, signInID, keyName)

	certificate, err := m.server.login(t, token, signInID, requests[key])
	if !errors.Is(err, want) {
		draw.Fatalf("login: %v, want %v", err, want)
	}

	if want != nil {
		return
	}

	if m.used[token] == "" {
		if m.current[signInID] != keyName {
			m.forget(signInID)
		}

		m.used[token], m.current[signInID] = signInID+" "+keyName, keyName
	}

	m.issued = append(m.issued, afIssued{certificate, signInID, true})
}

func (m *afModel) remove(t *testing.T, draw *rapid.T, signInID string) {
	t.Helper()

	var want error
	if m.current[signInID] == "" {
		want = identity.ErrAFSignInNotFound
	}

	err := m.server.signIns.DeleteSignIn(t.Context(), "uid:501", signInID)
	if !errors.Is(err, want) {
		draw.Fatalf("delete: %v, want %v", err, want)
	}

	delete(m.current, signInID)
	m.forget(signInID)
}

// check asks about every certificate that a login ever returned.
func (m *afModel) check(t *testing.T, draw *rapid.T) {
	t.Helper()

	for index, one := range m.issued {
		caller, err := m.server.signIns.CheckRequest(t.Context(), one.id, one.certificate)
		passes := err == nil && caller.ID == one.id

		if passes != one.good || !passes && !errors.Is(err, identity.ErrAFNotSignedIn) {
			draw.Fatalf("certificate %d of %s: %v, and good is %v", index, one.id, err, one.good)
		}
	}
}

// In any order of logins, repeats, other keys, deletions and time, a token gives one
// sign-in, and only a certificate of a current one passes.
func checkAFLogins(t *testing.T, checked world) {
	t.Helper()

	now := noon()
	server := checked.afServer(t, checked.first, checked.first, &now)
	requests := []secrets.Bytes{checked.afRequest(t), checked.afRequest(t)}
	sequence := 0

	rapid.Check(t, func(draw *rapid.T) {
		// Each sequence has two sign-ins of its own.
		ids := make([]string, 0, len(requests))
		for range requests {
			sequence++
			ids = append(ids, fmt.Sprintf("0b6f0a57-6a2d-5c4e-9d3b-%012d", sequence))
		}

		model := afModel{
			server: server, now: &now, tokens: nil, ends: map[string]time.Time{},
			used: map[string]string{}, current: map[string]string{}, issued: nil,
		}
		anyID := func() string { return rapid.SampledFrom(ids).Draw(draw, "id") }

		draw.Repeat(map[string]func(*rapid.T){
			"token": func(*rapid.T) {
				token := server.token(t)
				model.tokens = append(model.tokens, token)
				model.ends[token] = now.Add(identity.AFTokenLifetime)
			},
			"login":  func(draw *rapid.T) { model.login(t, draw, anyID(), requests) },
			"delete": func(draw *rapid.T) { model.remove(t, draw, anyID()) },
			"later":  func(*rapid.T) { now = now.Add(halfLife) },
			"":       func(draw *rapid.T) { model.check(t, draw) },
		})
	})
}

// Of 100 callers at once, on two servers and with keys of their own, one signs in.
func checkAFLoginOnce(t *testing.T, checked world) {
	t.Helper()

	const callers = 100

	now := noon()
	servers := [serverCount]afServer{
		checked.afServer(t, checked.first, checked.first, &now),
		checked.afServer(t, checked.second, checked.second, &now),
	}
	token := servers[0].token(t)
	start, done := make(chan struct{}), make(chan error)

	for index := range callers {
		request := checked.afRequest(t)

		go func() {
			<-start

			_, err := servers[index%serverCount].login(t, token,
				fmt.Sprintf("0b6f0a57-6a2d-5c4e-9d3b-%012d", index), request)
			done <- err
		}()
	}

	close(start)

	won := 0

	for range callers {
		err := <-done
		if err == nil {
			won++
		} else if !errors.Is(err, identity.ErrAFTokenUsed) {
			t.Error(err)
		}
	}

	signIns, err := checked.first.ListAFSignIns(t.Context())
	if err != nil || won != 1 || len(signIns) != 1 {
		t.Errorf("%d callers won, with %d sign-ins: %v", won, len(signIns), err)
	}
}

// halfLife lets a token end after two steps.
const halfLife = identity.AFTokenLifetime / 2

// waiting is how long a check gives a deletion that mustn't finish.
const waiting = 200 * time.Millisecond

// pausing runs a function right before a certificate gets listed.
type pausing struct {
	app.Records

	before func()
}

func (p *pausing) ListCertificate(
	ctx context.Context, entry identity.ListedCertificate, now time.Time,
) error {
	if p.before != nil {
		p.before()
	}

	return p.Records.ListCertificate(ctx, entry, now)
}

// A deletion at the same moment as a login or its repeat waits for it, and so takes the
// new certificate along.
func checkAFDeletionWaits(t *testing.T, checked world) {
	t.Helper()

	now := noon()
	records := &pausing{Records: checked.first, before: nil}
	server := checked.afServer(t, checked.first, records, &now)
	other := checked.afServer(t, checked.second, checked.second, &now)
	request := checked.afRequest(t)

	for _, repeat := range []bool{false, true} {
		token := server.token(t)
		_, err := server.login(t, token, signInA, request)
		mustOK(t, err)

		if !repeat {
			token = server.token(t)
		}

		deleted := make(chan error, 1)
		records.before = func() {
			go func() { deleted <- other.signIns.DeleteSignIn(t.Context(), "uid:501", signInA) }()

			select {
			case err := <-deleted:
				deleted <- err

				t.Error("a deletion didn't wait for the login:", err)
			case <-time.After(waiting):
			}
		}

		certificate, err := server.login(t, token, signInA, request)
		records.before = nil

		mustOK(t, err)
		mustOK(t, <-deleted)
		wantIs(t, server.issuer.CheckAFCertificate(t.Context(), signInA, certificate),
			identity.ErrCertificateUnknown)
	}
}
