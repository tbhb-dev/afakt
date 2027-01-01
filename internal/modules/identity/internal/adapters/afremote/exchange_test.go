// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afremote_test

import (
	"context"
	"crypto"
	"crypto/tls"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afremote"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
	"go.tbhb.dev/afakt/sdk/go/af"
)

const (
	trialRefused  = "refused"
	trialWrongKey = "wrong-key"
	trialWhoami   = "whoami"
	trialSpent    = "used-token-id"
	clientID      = "9d00a6a6-2a67-516f-a002-8c11ecd4c4c0"
	domain        = "example.test"
	sampleProof   = "made-up-sign-in-token"
	spentID       = "af_token_01kc000000e008000000000001"
)

func TestExchange(t *testing.T) {
	t.Parallel()

	for _, trial := range []exchangeTrial{
		{"success", nil, 1},
		{"retry", nil, 3},
		{"lost", identity.ErrAFUncertain, 3},
		{"interrupted", identity.ErrAFUncertain, 1},
		{"redirect", identity.ErrAFRemoteRefused, 1},
		{trialRefused, identity.ErrAFRemoteTokenUsed, 1},
		{trialSpent, identity.ErrAFRemoteTokenUsed, 1},
		{"partial", identity.ErrAFAnswer, 1},
		{trialWrongKey, identity.ErrAFAnswer, 1},
		{trialWhoami, identity.ErrAFWhoami, 1},
		{"issuer", identity.ErrAFUntrusted, 0},
		{"subject", identity.ErrAFUntrusted, 0},
		{"no-certificate", identity.ErrAFNoAnswer, 0},
	} {
		t.Run(trial.name, func(t *testing.T) {
			t.Parallel()

			authority := spiffetest.NewAuthority(t, domain)
			key, public := spiffetest.NewKey(t)

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			server, requests := serve(t, authority, public, trial.name, cancel)
			bundle := bundleAt(t, authority, 2)
			saved, err := afremote.Exchange(ctx, joinstring.JoinString{
				Address: server.URL, TrustDomain: domain, TrustBundle: bundle,
				JoinToken: spiffe.NewSecret(sampleProof),
			}, clientID, "Lab.\n\x1b[2J-Desk", key)

			checkExchange(t, trial, saved, err, requests.Load())
		})
	}
}

type exchangeTrial struct {
	name     string
	want     error
	requests int32
}

func checkExchange(
	t *testing.T, trial exchangeTrial, saved identity.LocalSignIn, err error, attempts int32,
) {
	t.Helper()

	if !errors.Is(err, trial.want) || attempts != trial.requests {
		t.Fatalf("exchange result %v, attempts %d, want %v and %d",
			err, attempts, trial.want, trial.requests)
	}

	if err != nil && strings.Contains(err.Error(), sampleProof) {
		t.Fatal("the error contains the sent token")
	}

	if trial.name == trialSpent {
		checkSpentID(t, err)
	}

	if err == nil && (saved.ClientID != clientID ||
		!strings.Contains(string(saved.TrustBundle), `"spiffe_sequence":2`)) {
		t.Fatal("exchange did not keep the sign-in ID and the newer bundle")
	}
}

func checkSpentID(t *testing.T, err error) {
	t.Helper()

	used, ok := errors.AsType[*identity.AFUsedTokenError](err)
	if !ok || used.ID != spentID {
		t.Fatal("the refusal omitted the public token ID")
	}
}

func serve(
	t *testing.T, authority *spiffetest.Authority, public crypto.PublicKey, trial string,
	cancel func(),
) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var requests atomic.Int32

	bundle := bundleAt(t, authority, 1)

	party, err := spiffe.AFID(authority.Domain, clientID)
	if err != nil {
		t.Fatal(err)
	}

	certificate := issueCertificate(t, authority, public, party, trial)

	handler := http.HandlerFunc(func(out http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/v1/auth/whoami" {
			if trial == "interrupted" {
				cancel()

				return
			}

			whoami(out, request, trial)

			return
		}

		attempt := requests.Add(1)

		receiveLogin(t, request)
		reply(t, out, request, trial, attempt, bundle, certificate)
	})
	server := httptest.NewUnstartedServer(handler)
	server.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	server.EnableHTTP2 = true
	shown := authority.Server(t)

	switch trial {
	case "issuer":
		shown = spiffetest.NewAuthority(t, domain).Server(t)
	case "subject":
		shown = authority.Issue(t, []string{party.String()})
	}

	server.TLS = spiffe.AFAPIConfig(authority.Trust(t), spiffetest.Source(shown))

	server.TLS.Certificates = []tls.Certificate{*shown}
	if trial == "no-certificate" {
		server.TLS.Certificates[0].PrivateKey = nil
		server.TLS.GetCertificate = nil
	}

	server.StartTLS()
	t.Cleanup(server.Close)

	return server, &requests
}

func issueCertificate(
	t *testing.T, authority *spiffetest.Authority, public crypto.PublicKey,
	party spiffe.ID, trial string,
) []byte {
	t.Helper()

	if trial == trialWrongKey {
		_, public = spiffetest.NewKey(t)
	}

	leaf := authority.IssueFor(t, public, []string{party.String()})

	return pem.EncodeToMemory(
		&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: leaf.Raw},
	)
}

func whoami(out http.ResponseWriter, request *http.Request, trial string) {
	if trial == trialWhoami || len(request.TLS.PeerCertificates) == 0 {
		out.WriteHeader(http.StatusUnauthorized)

		return
	}

	_, _ = io.WriteString(out, `{"id":"`+clientID+`"}`)
}

func receiveLogin(t *testing.T, request *http.Request) {
	t.Helper()

	var body af.LoginRequest

	if json.UnmarshalRead(request.Body, &body) != nil || body.Id != clientID ||
		body.Computer != "lab.2j-desk" || request.Header.Get("Authorization") != "Bearer "+sampleProof {
		t.Error("wrong login request")
	}
}

func reply(
	t *testing.T, out http.ResponseWriter, request *http.Request, trial string,
	attempt int32, bundle, certificate []byte,
) {
	t.Helper()

	switch {
	case trial == "redirect":
		http.Redirect(out, request, "/another", http.StatusTemporaryRedirect)
	case trial == trialRefused:
		out.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(out, sampleProof)
	case trial == trialSpent:
		out.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(out, `{"code":"TokenUsed","detail":`+
			`"another sign-in has used the token `+spentID+`"}`)
	case trial == "partial":
		out.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(out, `{"certificate":"`+sampleProof)
	case trial == "lost" || trial == "retry" && attempt < 3:
		panic(http.ErrAbortHandler)
	default:
		out.WriteHeader(http.StatusCreated)

		err := json.MarshalWrite(out, af.LoginAnswer{
			Certificate: string(certificate), TrustBundle: bundle, ExpiresAt: "",
		})
		if err != nil {
			t.Error(err)
		}
	}
}

func bundleAt(t *testing.T, authority *spiffetest.Authority, sequence uint64) []byte {
	t.Helper()

	bundle, err := spiffe.NewBundle(authority.Domain, sequence, authority.Certificate)
	if err != nil {
		t.Fatal(err)
	}

	raw, err := bundle.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	return raw
}

func TestComputer(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"Lab.\n-Desk":           "lab.-desk",
		"!#_":                   "unknown",
		strings.Repeat("a", 70): strings.Repeat("a", 63),
	} {
		got := afremote.Computer(name)
		if got != want {
			t.Errorf("computer name = %q, want %q", got, want)
		}
	}
}
