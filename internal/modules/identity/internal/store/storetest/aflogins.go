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
	"testing"
	"time"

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
