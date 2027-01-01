// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/actions"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets"
)

const (
	address = "192.0.2.1"
	// The actor of the records of a sign-in of af.
	superuser = "superuser"
)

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

	want[0].Actor, want[0].Serial = superuser, first.SerialNumber.Text(16)
	want[1].Actor, want[1].Serial = superuser, again.SerialNumber.Text(16)

	for index := range want[:2] {
		want[index].AFKind, want[index].Proof = superuser, "sign-in-token"
		want[index].Route = "POST /v1/auth/login"
	}

	for index := range want {
		want[index].KeySHA256 = signIns[0].KeySHA256
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("records = %+v, want %+v", got, want)
	}
}

// The certificate has the sign-in's ID and nothing that the request names. A worker's
// certificate doesn't pass, also with the same ID and key.
func TestAFLoginCertificateNames(t *testing.T) {
	t.Parallel()

	world := newAFWorld(t)
	token, _ := world.create(t)

	var named x509.CertificateRequest

	named.Subject.CommonName = signInB
	named.DNSNames = []string{"afakt.example.com"}
	uri, err := url.Parse("spiffe://" + trustDomain + "/worker/" + worker)
	named.URIs = []*url.URL{must(t, uri, err)}
	asked := request(t, named, newKey(t))
	certificate, _, err := world.login(t, afLogin(token.ID, signInA, asked))
	certificate = must(t, certificate, err)
	want := []string{"spiffe://" + trustDomain + "/af/" + signInA}

	if !slices.Equal(uris(certificate), want) || len(certificate.DNSNames) != 0 ||
		certificate.Subject.CommonName != "" {
		t.Errorf("the certificate names %v, %v", uris(certificate), certificate.Subject)
	}

	caller, err := world.signIns.CheckRequest(t.Context(), signInA, certificate)
	if err != nil || caller != (identity.AFCaller{
		ID: signInA, Computer: computer, Kind: superuser, CertificateUntil: certificate.NotAfter,
	}) {
		t.Errorf("CheckRequest() = %+v, %v", caller, err)
	}

	other, err := world.issuer.WorkerCertificate(t.Context(), signInA, asked)
	other = must(t, other, err)

	_, err = world.signIns.CheckRequest(t.Context(), signInA, other)
	if !errors.Is(err, identity.ErrAFNotSignedIn) {
		t.Errorf("a worker's certificate: %v", err)
	}
}

// A login that fails leaves the token unused, and the earlier sign-in as it was.
func TestAFLoginFails(t *testing.T) {
	t.Parallel()

	world, _, earlier := loggedIn(t)
	before := world.listSignIns(t, signInA)
	token, _ := world.create(t)
	login := afLogin(token.ID, signInA, plainRequest(t))

	for name, fault := range map[string]*error{
		"the record": &world.log.Err, "the list": &world.server.records.list,
		"the old certificates": &world.server.records.forget,
	} {
		*fault = errCrash
		_, _, err := world.login(t, login)
		*fault = nil

		_, checked := world.signIns.CheckRequest(t.Context(), signInA, earlier)
		tokens, listed := world.signIns.ListTokens(t.Context())

		unused := slices.ContainsFunc(tokens, func(one identity.AFToken) bool {
			return one.ID == token.ID && one.UsedAt.IsZero()
		})

		if !errors.Is(err, errCrash) || errors.Join(checked, listed) != nil || !unused ||
			!slices.Equal(world.listSignIns(t, signInA), before) {
			t.Errorf("without %s: %v, %v, %+v", name, err, checked, tokens)
		}
	}

	_, _, err := world.login(t, login)
	world.server.records.read = errCrash

	_, unread := world.signIns.CheckRequest(t.Context(), signInA, earlier)
	if err != nil || !errors.Is(unread, errCrash) ||
		errors.Is(unread, identity.ErrAFNotSignedIn) {
		t.Errorf("then: %v, %v", err, unread)
	}
}

// A malformed request spends nothing, and no error, record or log line quotes it.
func TestAFLoginMalformed(t *testing.T) {
	t.Parallel()

	world := newAFWorld(t)
	token, signed := world.create(t)
	good, secret := afLogin(token.ID, signInA, plainRequest(t)), string(signed.Value.Reveal())
	forged := decode(t, good.Request.Reveal()).Bytes
	forged[len(forged)-1]++
	long, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	long = must(t, long, err)

	var (
		empty x509.CertificateRequest
		text  bytes.Buffer
	)

	for name, spoil := range map[string]func(*identity.AFLogin){
		"no request": func(l *identity.AFLogin) { l.Request = secrets.NewBytes([]byte(secret)) },
		"a forged signature": func(l *identity.AFLogin) {
			l.Request = pemBytes("CERTIFICATE REQUEST", forged)
		},
		"another curve": func(l *identity.AFLogin) { l.Request = request(t, empty, long) },
		"a token as ID": func(l *identity.AFLogin) { l.AFID = secret },
		"capitals":      func(l *identity.AFLogin) { l.AFID = strings.ToUpper(signInA) },
		"version 4": func(l *identity.AFLogin) {
			l.AFID = "0b6f0a57-6a2d-4c4e-9d3b-1f2a3c4d5e6a"
		},
		"another variant": func(l *identity.AFLogin) {
			l.AFID = "0b6f0a57-6a2d-5c4e-1d3b-1f2a3c4d5e6a"
		},
		"a token as name": func(l *identity.AFLogin) { l.Computer = secret },
		"no name":         func(l *identity.AFLogin) { l.Computer = "" },
		"a long name":     func(l *identity.AFLogin) { l.Computer = strings.Repeat("a", 64) },
		"a sign":          func(l *identity.AFLogin) { l.Computer = "studio_2" },
	} {
		login := good
		spoil(&login)

		_, _, err := world.login(t, login)
		if !errors.Is(err, identity.ErrAFRequest) {
			t.Errorf("%s: %v", name, err)
		}

		records := world.log.Records()
		login.AFID, login.Computer = "", ""

		if !reflect.DeepEqual(records[len(records)-1], loginRecord(login, "request-malformed")) {
			t.Errorf("%s: the record %+v", name, records[len(records)-1])
		}

		text.Write(inText(t, []error{err}))
	}

	certificate, _, err := world.login(t, good)
	certificate = must(t, certificate, err)
	text.WriteString(written(t, world.log.Records()))

	text.Write(world.server.log.Bytes())
	search(t, "a text", text.Bytes(), [][]byte{
		signed.Value.Reveal(), good.Request.Reveal(), certificate.Raw,
	})
}

// hooked runs a function inside a login's transaction, before it issues.
type hooked struct {
	app.AFRecords

	write func()
}

func (h hooked) WriteAFSignIn(ctx context.Context, signIn identity.AFSignIn) error {
	h.write()

	return h.AFRecords.WriteAFSignIn(ctx, signIn)
}

// inserting says when a new token key's row is about to be written.
type inserting struct {
	app.Records

	now chan struct{}
}

func (i inserting) InsertTokenKey(ctx context.Context, key identity.TokenKey) error {
	close(i.now)

	return i.Records.InsertTokenKey(ctx, key)
}

// A change of the token key holds the issuer's mutex while it waits for SQLite's one
// connection, which a login holds. The login mustn't wait for that mutex.
func TestAFLoginBesideTokenKeyChange(t *testing.T) {
	t.Parallel()

	world := newAFWorld(t)
	token, _ := world.create(t)
	row, signed := make(chan struct{}), make(chan error, 1)
	world.server.records.Records = inserting{world.server.records.Records, row}
	records := hooked{world.store, func() {
		world.server.advance(identity.TokenKeyLifetime)

		go func() {
			// With this end, a deadlock ends as a key that didn't change.
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			_, err := world.issuer.JoinToken(ctx, "t")
			signed <- err
		}()

		<-row
	}}

	signIns := app.NewAFSignIns(records, world.issuer, world.log)
	_, _, err := signIns.Login(t.Context(), afLogin(token.ID, signInA, plainRequest(t)))
	err = errors.Join(err, <-signed)
	keys, unread := world.server.records.ReadTokenKeys(t.Context())

	if errors.Join(err, unread) != nil || len(keys) != 2 {
		t.Errorf("%d token keys: %v, %v", len(keys), err, unread)
	}
}

// A used token works for no other ID or key, also not for the current one of a sign-in,
// and a certificate of an earlier key stays refused when that key comes back.
func TestAFLoginReplaced(t *testing.T) {
	t.Parallel()

	world, first, earlier := loggedIn(t)
	other := plainRequest(t)
	signIn := func(afID string, request secrets.Bytes) {
		token, _ := world.create(t)

		_, _, err := world.login(t, afLogin(token.ID, afID, request))
		if err != nil {
			t.Fatal(err)
		}
	}

	signIn(signInA, other)
	signIn(signInB, first.Request)

	for _, login := range []identity.AFLogin{
		afLogin(first.TokenID, signInB, first.Request), afLogin(first.TokenID, signInA, other),
	} {
		_, _, err := world.login(t, login)
		if !errors.Is(err, identity.ErrAFTokenUsed) {
			t.Errorf("a used token: %v", err)
		}
	}

	signIn(signInA, first.Request)
	// Listed for the sign-in, and for another key than the sign-in has.
	stray, err := world.issuer.AFCertificate(t.Context(), signInA, other)
	stray = must(t, stray, err)

	for _, certificate := range []*x509.Certificate{earlier, stray} {
		_, err = world.signIns.CheckRequest(t.Context(), signInA, certificate)
		if !errors.Is(err, identity.ErrAFNotSignedIn) {
			t.Errorf("a certificate of another time or key: %v", err)
		}
	}
}
