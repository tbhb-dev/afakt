// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway_test

import (
	"bytes"
	"context"
	"fmt"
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
	final     = "||false" // The harness ends its turn.
	again     = "|5|"     // It tries again after 5 seconds.
	deleted   = "403|secret-not-found" + final
	missing   = "403|secret-missing" + final
	rotate    = "403|secret-needs-rotation" + final
	locked    = "503|secret-store-locked" + again
	denied    = "503|secret-store-denied" + again
	lost      = "503|secret-store-unavailable" + again
	noData    = "503|database-unavailable" + again
	noAudit   = "503|audit-unavailable" + again
)

var errDatabase = fmt.Errorf("%w: disk I/O error", port.ErrDatabaseUnavailable)

// backing has one LLM profile and its secret. It stands in for the database, the
// audit log, and the server's lock.
type backing struct {
	port.SecretStore
	port.LLMProfileStore
	port.SecretAuditLog
	*secretstoretest.Fake

	profiles                        *llmprofiles.Service
	atProfile, atSecret             secret.State // As the read of each record finds it.
	profileErr, secretErr, auditErr error
	grants                          int // The audit entries.
}

func newBacking(t *testing.T) *backing {
	t.Helper()

	var back backing

	back.Fake = secretstoretest.NewFake(0)
	back.atProfile, back.atSecret = secret.Ready, secret.Ready
	service := secrets.New(&back, &back, &back, &back, slog.New(slog.DiscardHandler), "d1")
	back.profiles = llmprofiles.New(&back, &back, service)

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
	if b.auditErr == nil {
		b.grants++
	}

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
	gateway := llmgateway.NewGateway(b.profiles, llmgateway.NewForwarder(upstream, log), project)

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
		if strings.Contains(body, private) || strings.Contains(line, token) {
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
	_, body, line := b.ask(t, nil, profile, message, want)
	code := strings.Split(want, "|")[1]

	logged := profile
	if code == "profile-invalid" {
		logged = `""`

		if strings.Contains(body, profile) {
			t.Errorf("a name that didn't parse is in %q", body)
		}
	}

	// Only a refusal that's afakt's own failure has its cause in the log.
	if strings.Contains(line, " error=") != strings.HasPrefix(want, "503") ||
		!strings.Contains(line, " profile="+logged+" ") ||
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
	store := func(err error) func(*backing) { return func(b *backing) { b.Fail(err) } }
	// What reading the profile's record says, and then the secret's in the load.
	first := func(state secret.State, err error) func(*backing) {
		return func(b *backing) { b.atProfile, b.profileErr = state, err }
	}
	load := func(state secret.State, err error) func(*backing) {
		return func(b *backing) { b.atSecret, b.secretErr = state, err }
	}

	for name, test := range map[string]struct {
		profile string
		change  func(*backing)
		want    string // The status, the code, Retry-After, and X-Should-Retry.
		paused  bool   // The load failed, and its error stays for the pause.
	}{
		"no name":           {"nonsense", nil, "403|profile-invalid" + final, false},
		"unknown provider":  {"other:test", nil, "403|profile-invalid" + final, false},
		"other provider":    {"openai-api:test", nil, "403|provider-unsupported" + final, false},
		"unknown profile":   {"claude-code:other", nil, "403|profile-not-found" + final, false},
		"deleted":           {named, first(secret.Deleted, nil), deleted, false},
		"deleted in load":   {named, load("", secret.ErrNotFound), deleted, true},
		"to rotate":         {named, first(secret.NeedsRotation, nil), rotate, false},
		"to rotate in load": {named, load(secret.NeedsRotation, nil), rotate, true},
		"missing":           {named, first(secret.Missing, nil), missing, false},
		"missing in load":   {named, store(port.ErrSecretNotFound), missing, true},
		"locked":            {named, store(port.ErrSecretStoreLocked), locked, true},
		"denied":            {named, store(port.ErrSecretStoreDenied), denied, true},
		"unavailable":       {named, store(port.ErrSecretStoreUnavailable), lost, true},
		"database":          {named, first(secret.Ready, errDatabase), noData, false},
		"database in load":  {named, load(secret.Ready, errDatabase), noData, false},
		"no audit":          {named, func(b *backing) { b.auditErr = errDatabase }, noAudit, false},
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

// A locked store isn't asked again within the minute, and the agent still goes on.
func TestGatewayRepeatsFailure(t *testing.T) {
	t.Parallel()

	back := newBacking(t)
	back.Fail(port.ErrSecretStoreLocked)

	for range 2 {
		back.wantRefusal(t, named, harness(), locked, true)
	}

	if back.grants != 1 {
		t.Errorf("the store was asked %d times, want once", back.grants)
	}
}

// Only a 401 from the provider is replaced, and the log keeps its status.
func TestGatewayAnswers(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]string{
		http.StatusOK:              "200|||",
		http.StatusTooManyRequests: "429|||",
		http.StatusUnauthorized:    "403|secret-refused||false",
	} {
		upstream := provider(func(
			ctx context.Context, sent port.ModelRequest,
		) (port.ModelResponse, error) {
			if sent.Header[0].Value != "Bearer "+token {
				t.Errorf("sent %+v", sent.Header)
			}

			header := http.Header{"X-Limit": {"5h"}}
			got, err := answers(header, strings.NewReader("theirs"))(ctx, sent)
			got.Status = status

			return got, err
		})
		header, body, line := newBacking(t).ask(t, upstream, named, harness(), want)

		reason, passed := `""`, header.Get("X-Limit") == "5h" && body == "theirs"
		if status == http.StatusUnauthorized {
			reason = "secret-refused"
			passed = header.Get("X-Limit") == "" && strings.Contains(body, named)
		}

		logged := fmt.Sprintf(" status=%d reason=%s ", status, reason)
		if !passed || !strings.Contains(line, logged) ||
			!strings.Contains(line, " profile="+named+" secret_id=secret secret_version=1 ") {
			t.Errorf("status %d: header %v, body %q, log %q", status, header, body, line)
		}
	}
}
