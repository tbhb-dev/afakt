// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af_test

import (
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	login    = "POST /v1/auth/login"
	mintedID = "af_token_01kd2y8m3zf5s9q7v4x6n0t1ab"

	created      = "201 "
	badRequest   = "400 InvalidRequest"
	invalidToken = "401 InvalidToken"
)

// loginBody is a right body of a login.
func loginBody(request spiffe.Secret) string {
	body, err := json.Marshal(map[string]string{
		"id": idA, "computer": computer, "certificateRequest": request.Reveal(),
	})
	if err != nil {
		panic(err)
	}

	return string(body)
}

// bearer is the Authorization header of a token.
func bearer(token spiffe.Secret) string { return spiffetest.Bearer(token).Reveal() }

// A login hands the use case what the token and the body say, and answers with the
// certificate, its end and the trust bundle.
func TestLogin(t *testing.T) {
	t.Parallel()

	server := listen(t)
	request := spiffetest.NewCertificateRequest(t)
	got, answer := server.ask(server.client(nil), login,
		strings.NewReader(loginBody(request)), bearer(server.ca.AFToken(t, mintedID)))

	if got != created || len(server.logins) != 1 {
		t.Fatalf("%s, %d logins", got, len(server.logins))
	}

	sent := server.logins[0]
	if sent.TokenID != mintedID || sent.AFID != idA || sent.Computer != computer ||
		sent.Address != "127.0.0.1" || string(sent.Request.Reveal()) != request.Reveal() {
		t.Errorf("the login %+v", sent)
	}

	hasCertificate(t, server.stand, answer)
}

// hasCertificate checks the certificate, its end and the trust bundle of an answer.
func hasCertificate(t *testing.T, server *stand, answer map[string]any) {
	t.Helper()

	text, _ := answer["certificate"].(string)
	block, _ := pem.Decode([]byte(text))

	if block == nil {
		t.Fatalf("no certificate: %v", answer)

		return // For the nil analyzer.
	}

	certificate, err := x509.ParseCertificate(block.Bytes)
	trust, marshalled := json.Marshal(answer["trustBundle"])
	bundle, parsed := spiffe.ParseBundle(server.ca.Domain, trust)

	if certificate == nil || errors.Join(err, marshalled, parsed) != nil {
		t.Fatalf("the answer %v: %v, %v, %v", answer, err, marshalled, parsed)

		return // For the nil analyzer.
	}

	until := certificate.NotAfter.UTC().Format(time.RFC3339)
	if bundle.Sequence() != 1 || answer["expiresAt"] != until {
		t.Errorf("the answer %v", answer)
	}
}

// A login takes a sign-in token and nothing else, and says no before the body is
// there. The use case never runs.
func TestLoginProof(t *testing.T) {
	t.Parallel()

	server := listen(t)
	token := bearer(server.ca.AFToken(t, mintedID))
	anonymous := server.client(nil)
	join := bearer(server.ca.JoinToken(t, "t"))
	workload := bearer(server.ca.WorkloadToken(t, "w", spiffe.ServiceWorkloadAPI))

	for name, row := range map[string]struct {
		client  *http.Client
		headers []string
		want    string
	}{
		"no token":         {anonymous, nil, invalidToken},
		"two headers":      {anonymous, []string{token, token}, invalidToken},
		"a join token":     {anonymous, []string{join}, invalidToken},
		"a workload token": {anonymous, []string{workload}, invalidToken},
		"a certificate":    {server.signIn(idA), []string{token}, notSignedIn},
	} {
		body, writer := io.Pipe() // No byte of it ever arrives.
		start := time.Now()
		got, _ := server.ask(row.client, login, body, row.headers...)

		_ = writer.Close()

		if took := time.Since(start); got != row.want || took > time.Second {
			t.Errorf("%s: %s after %s", name, got, took)
		}
	}

	if len(server.logins) != 0 || len(server.records()) != 5 {
		t.Errorf("%d logins, records %+v", len(server.logins), server.records())
	}
}

// Each failure of the use case has its answer, and a body that doesn't fit never
// reaches it.
func TestLoginAnswers(t *testing.T) {
	t.Parallel()

	server := listen(t)
	token := bearer(server.ca.AFToken(t, mintedID))
	body := loginBody(spiffetest.NewCertificateRequest(t))
	send := func(body, want string) map[string]any {
		got, answer := server.ask(server.client(nil), login, strings.NewReader(body), token)
		if got != want {
			t.Errorf("%s, want %s", got, want)
		}

		return answer
	}

	for err, want := range map[error]string{
		identity.ErrAFRequest:      badRequest,
		identity.ErrAFTokenRefused: invalidToken,
		errBroken:                  noDatabase,
	} {
		server.loginError = fmt.Errorf("sign af in: %w", err)

		send(body, want)
	}

	server.loginError = identity.ErrAFTokenUsed
	answer := send(body, "409 TokenUsed")

	if detail, _ := answer["detail"].(string); !strings.Contains(detail, mintedID) {
		t.Errorf("the detail %q", detail)
	}

	server.loginError = nil
	used := len(server.logins)

	for _, wrong := range []string{"", "{}", `{"id": 1}`, body[:len(body)-1] + `,"x":1}`} {
		send(wrong, badRequest)
	}

	send(strings.Repeat(" ", 64<<10)+body, "413 RequestTooLarge")

	server.database = errBroken

	send(body, noDatabase)

	if len(server.logins) != used {
		t.Errorf("%d logins reached the use case", len(server.logins)-used)
	}
}
