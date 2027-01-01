// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afremote exchanges an af sign-in with the remote server.
package afremote

import (
	"context"
	"crypto/tls"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/af"
)

// Computer cleans the hostname for the af API.
func Computer(hostname string) string {
	name := invalidComputer.ReplaceAllString(strings.ToLower(hostname), "")
	if name == "" {
		return "unknown"
	}

	const maxName = 63

	return name[:min(len(name), maxName)]
}

var invalidComputer = regexp.MustCompile(`[^a-z0-9.-]+`)

// Exchange verifies the server, then exchanges a one-time token for a verified sign-in.
func Exchange(
	ctx context.Context, join joinstring.JoinString, clientID, computer string, key spiffe.Key,
) (identity.LocalSignIn, error) {
	var none identity.LocalSignIn

	domain, err := spiffe.ParseTrustDomain(join.TrustDomain)
	if err != nil || !joinstring.ValidAddress(join.Address) {
		return none, identity.ErrAFBundle
	}

	trust, err := spiffe.ParseBundle(domain, join.TrustBundle)
	if err != nil {
		return none, identity.ErrAFBundle
	}

	wanted, err := spiffe.AFID(domain, clientID)
	if err != nil {
		return none, err
	}

	request, err := spiffe.NewCertificateRequest(key)
	if err != nil {
		return none, err
	}

	client, closeClient, err := connect(join.Address, trust, nil)
	if err != nil {
		return none, identity.ErrAFNoAnswer
	}

	defer closeClient()

	answer, err := login(ctx, client, join.JoinToken, af.LoginRequest{
		CertificateRequest: request.Reveal(), Computer: Computer(computer), Id: clientID,
	})
	if err != nil {
		return none, err
	}

	return verify(ctx, join.Address, wanted, trust, answer, key)
}

func connect(
	address string, trust spiffe.Bundle, certificate *tls.Certificate,
) (*af.Client, func(), error) {
	var source spiffe.CertificateSource
	if certificate != nil {
		source = func() (*tls.Certificate, error) { return certificate, nil }
	}

	const (
		maxAnswer = 64 << 10
		timeout   = 30 * time.Second
	)

	client, err := sdk.New(sdk.Config{
		Address: address, Socket: "", CheckPeer: nil, Timeout: timeout, MaxAnswer: maxAnswer,
		TLS: spiffe.ClientConfig(func() spiffe.Bundle { return trust }, source),
	})
	if err != nil {
		return nil, nil, err
	}

	generated, err := af.NewClient(address, af.WithHTTPClient(client))

	return generated, client.CloseIdleConnections, err
}

func login(
	ctx context.Context, client *af.Client, token spiffe.Secret, body af.LoginRequest,
) (af.LoginAnswer, error) {
	var none af.LoginAnswer

	const attempts = 3

	uncertain := false

	for range attempts {
		var sent, answered atomic.Bool

		trace := new(httptrace.ClientTrace)
		trace.WroteHeaders = func() { sent.Store(true) }
		trace.GotFirstResponseByte = func() { answered.Store(true) }

		response, err := client.Login(httptrace.WithClientTrace(ctx, trace), body,
			func(_ context.Context, request *http.Request) error {
				request.Header.Set("Authorization", "Bearer "+token.Reveal())

				return nil
			})
		if err == nil {
			answer, err := loginAnswer(response)
			_ = response.Body.Close()

			return answer, err
		}

		uncertain = uncertain || sent.Load()
		switch {
		case answered.Load():
			return none, refused(err)
		case !sent.Load(), ctx.Err() != nil:
			if uncertain {
				return none, identity.ErrAFUncertain
			}

			if _, untrusted := errors.AsType[*spiffe.RefusalError](err); untrusted {
				return none, identity.ErrAFUntrusted
			}

			return none, identity.ErrAFNoAnswer
		}
	}

	return none, identity.ErrAFUncertain
}

func refused(err error) error {
	answer, isAnswer := errors.AsType[*sdk.Error](err)
	if !isAnswer {
		return identity.ErrAFAnswer
	}

	switch answer.Status {
	case http.StatusUnauthorized:
		return identity.ErrAFRemoteToken
	case http.StatusConflict:
		return identity.ErrAFRemoteTokenUsed
	default:
		return identity.ErrAFRemoteRefused
	}
}

func loginAnswer(response *http.Response) (af.LoginAnswer, error) {
	var answer af.LoginAnswer

	// A decoder or read error may quote the response. Keep it out of diagnostics.
	const limit = 64 << 10

	if response.StatusCode != http.StatusCreated ||
		json.UnmarshalRead(io.LimitReader(response.Body, limit), &answer) != nil {
		return af.LoginAnswer{}, identity.ErrAFAnswer
	}

	return answer, nil
}

func verify(
	ctx context.Context, address string, wanted spiffe.ID, trust spiffe.Bundle,
	answer af.LoginAnswer, key spiffe.Key,
) (identity.LocalSignIn, error) {
	var none identity.LocalSignIn

	domain := trust.TrustDomain()

	next, err := spiffe.ParseBundle(domain, answer.TrustBundle)
	if err != nil {
		return none, identity.ErrAFAnswer
	}

	if next.Sequence() >= trust.Sequence() {
		trust = next
	}

	der, err := spiffe.Issued(answer.Certificate, trust, wanted, key)
	if err != nil {
		return none, identity.ErrAFAnswer
	}

	cert := new(tls.Certificate)
	cert.Certificate, cert.PrivateKey = [][]byte{der}, key.Reveal()

	client, closeClient, err := connect(address, trust, cert)
	if err != nil {
		return none, identity.ErrAFWhoami
	}

	defer closeClient()

	who, err := client.GetWhoami(ctx)
	if err != nil {
		return none, identity.ErrAFWhoami
	}

	defer func() { _ = who.Body.Close() }()

	var verified af.Whoami

	const limit = 64 << 10

	if who.StatusCode != http.StatusOK ||
		json.UnmarshalRead(io.LimitReader(who.Body, limit), &verified) != nil ||
		verified.Id != wanted.Part() {
		return none, identity.ErrAFWhoami
	}

	bundle, err := trust.Marshal()
	if err != nil {
		return none, identity.ErrAFAnswer
	}

	return identity.LocalSignIn{
		Address: address, TrustDomain: domain.String(), TrustBundle: bundle,
		KeyInFile: false, ClientID: verified.Id, Certificate: string(pem.EncodeToMemory(&pem.Block{
			Type: "CERTIFICATE", Headers: nil, Bytes: der,
		})),
	}, nil
}
