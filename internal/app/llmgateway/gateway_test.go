// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	project   = "project"
	secretID  = "secret"
	named     = "claude-code:test"
	pauseText = "after one minute"
	lost      = "503|secret-store-unavailable"
)

var errDatabase = errors.New("database is down")

// backing has one LLM profile and its secret. It stands in for the database, the
// audit log, and the server's lock.
type backing struct {
	port.SecretStore
	port.LLMProfileStore
	port.SecretAuditLog
	*secretstoretest.Fake

	atProfile, atSecret             secret.State // As the read of each record finds it.
	profileErr, secretErr, auditErr error
	grants                          int
}

func newBacking(t *testing.T) *backing {
	t.Helper()

	var back backing

	back.Fake = secretstoretest.NewFake(0)
	back.atProfile, back.atSecret = secret.Ready, secret.Ready

	err := back.Put(t.Context(), port.SecretKey("d1", secretID, 1), []byte(token))
	if err != nil {
		t.Fatal(err)
	}

	return &back
}

func (b *backing) ReadLLMProfile(
	_ context.Context, projectID string, key llmprofile.Lookup,
) (llmprofile.Record, error) {
	var record llmprofile.Record

	if projectID != project || key.Ref.String() != named {
		return record, llmprofile.ErrNotFound
	}

	record.Profile.ID, record.Profile.Ref, record.Profile.SecretID = "profile", key.Ref, secretID
	record.SecretVersion, record.SecretState = 1, b.atProfile

	return record, b.profileErr
}

func (b *backing) ReadSecret(context.Context, string) (secret.Secret, error) {
	var record secret.Secret

	record.ID, record.Type = secretID, secret.ClaudeCodeOAuthToken
	record.Version, record.State = 1, b.atSecret

	return record, b.secretErr
}

func (b *backing) AppendSecretAudit(context.Context, secret.AuditEntry) error {
	b.grants++

	return b.auditErr
}

func (*backing) Held(context.Context) error { return nil }

func (*backing) Release() error { return nil }

// ask sends message through a gateway, and expects the verdict. It returns the
// answer's header, its body, and the log line.
func (b *backing) ask(
	t *testing.T, upstream port.ModelProvider, profile, message, want string,
) (http.Header, string, string) {
	t.Helper()

	var logged bytes.Buffer

	log := slog.New(slog.NewTextHandler(&logged, nil))
	gateway := llmgateway.NewGateway(
		llmprofiles.New(b, b, secrets.New(b, b, b, b, log, "d1")),
		llmgateway.NewForwarder(upstream, log), project,
	)

	got, header, body := uploadAll(t, func(w http.ResponseWriter, r *http.Request) {
		gateway.Serve(r.Context(), w, r.Body, "workload", profile)
	}, message)
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	line := logged.String()
	if strings.Count(line, "\n") != 1 || !strings.Contains(line, "workload_id=workload ") {
		t.Errorf("unexpected request log %q", line)
	}

	for _, private := range []string{token, errDatabase.Error()} {
		if strings.Contains(line+body, private) {
			t.Errorf("%q is in the answer %q or the log %q", private, body, line)
		}
	}

	return header, body, line
}

// wantRefusal expects a message about the pause if the load failed, and otherwise
// no grant.
func (b *backing) wantRefusal(t *testing.T, profile, message, want string, paused bool) {
	t.Helper()

	// Without a provider, sending would panic.
	_, body, line := b.ask(t, nil, profile, message, want+"||false")
	_, code, _ := strings.Cut(want, "|")

	logged := profile
	if code == "profile-invalid" {
		logged = `""`

		if strings.Contains(body, profile) {
			t.Errorf("a name that didn't parse is in %q", body)
		}
	}

	if !strings.Contains(line, " profile="+logged+" ") ||
		!strings.Contains(line, " reason="+code+" outcome=refused ") {
		t.Errorf("log %q", line)
	}

	if strings.Contains(body, pauseText) != paused || (!paused && b.grants != 0) {
		t.Errorf("paused is %t, but %d grants and %q", paused, b.grants, body)
	}
}

func TestGatewayRefuses(t *testing.T) {
	t.Parallel()

	upload := strings.Repeat("x", 5<<20)
	message := post(credential+beta+"Content-Length: "+strconv.Itoa(len(upload))+"\r\n", upload)
	fails := func(err error) func(*backing) { return func(b *backing) { b.Fail(err) } }

	for name, test := range map[string]struct {
		profile string
		change  func(*backing)
		want    string // The status and the code.
		paused  bool   // The load failed, and its error stays for the pause.
	}{
		"no name":          {"nonsense", nil, "403|profile-invalid", false},
		"unknown provider": {"other:test", nil, "403|profile-invalid", false},
		"other provider":   {"openai-api:test", nil, "403|provider-unsupported", false},
		"unknown profile":  {"claude-code:other", nil, "403|profile-not-found", false},
		"deleted": {named, func(b *backing) {
			b.atProfile = secret.Deleted
		}, "403|secret-not-found", false},
		"deleted before the load": {named, func(b *backing) {
			b.secretErr = secret.ErrNotFound
		}, "403|secret-not-found", true},
		"to rotate": {named, func(b *backing) {
			b.atProfile = secret.NeedsRotation
		}, "403|secret-needs-rotation", false},
		"to rotate before the load": {named, func(b *backing) {
			b.atSecret = secret.NeedsRotation
		}, "403|secret-needs-rotation", true},
		"missing": {named, func(b *backing) {
			b.atProfile = secret.Missing
		}, "403|secret-missing", false},
		"no value":    {named, fails(port.ErrSecretNotFound), "403|secret-missing", true},
		"locked":      {named, fails(port.ErrSecretStoreLocked), "503|secret-store-locked", true},
		"denied":      {named, fails(port.ErrSecretStoreDenied), "503|secret-store-denied", true},
		"unavailable": {named, fails(port.ErrSecretStoreUnavailable), lost, true},
		"no audit": {named, func(b *backing) {
			b.auditErr = errDatabase
		}, "503|audit-unavailable", true},
		// The same error, before the load and in it.
		"no profile record": {named, func(b *backing) {
			b.profileErr = errDatabase
		}, lost, false},
		"no secret record": {named, func(b *backing) {
			b.secretErr = errDatabase
		}, lost, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			back := newBacking(t)
			if test.change != nil {
				test.change(back)
			}

			back.wantRefusal(t, test.profile, message, test.want, test.paused)
		})
	}
}

func TestGatewayAnswers(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		status             int
		want, body, logged string
	}{
		{http.StatusOK, "200|||", token[:9], "status=200 reason=\"\" outcome=ok"},
		{
			http.StatusTooManyRequests, "429|||", token[:9],
			"status=429 reason=\"\" outcome=upstream-error",
		},
		{
			http.StatusUnauthorized, "403|secret-refused||false", named,
			"status=401 reason=secret-refused outcome=refused",
		},
	} {
		answer := token[:9]
		if test.status == http.StatusUnauthorized {
			answer = token
		}

		upstream := provider(func(
			ctx context.Context, sent port.ModelRequest,
		) (port.ModelResponse, error) {
			if sent.Header[0].Value != "Bearer "+token {
				t.Errorf("sent %+v", sent.Header)
			}

			header := http.Header{"X-Limit": {"5h"}}
			got, err := answers(header, strings.NewReader(answer))(ctx, sent)
			got.Status = test.status

			return got, err
		})

		header, body, line := newBacking(t).ask(t, upstream, named, harness(), test.want)
		replaced := test.status == http.StatusUnauthorized

		if (header.Get("X-Limit") == "") != replaced || (body == answer) == replaced ||
			!strings.Contains(body, test.body) {
			t.Errorf("status %d: header %v, body %q", test.status, header, body)
		}

		if !strings.Contains(line, "profile=claude-code:test secret_id=secret secret_version=1 ") ||
			!strings.Contains(line, test.logged) {
			t.Errorf("status %d: log %q", test.status, line)
		}
	}
}
