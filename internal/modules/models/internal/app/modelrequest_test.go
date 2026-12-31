// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
)

const (
	project     = "project"
	secretID    = "secret"
	profileName = "test"
	named       = "claude-code:" + profileName
	codexName   = "codex:" + profileName
	pauseText   = "after one minute"
	final       = "||false" // The harness ends its turn.
	again       = "|5|"     // It tries again after 5 seconds.
	deleted     = "403|secret-not-found" + final
	missing     = "403|secret-missing" + final
	rotate      = "403|secret-needs-rotation" + final
	locked      = "503|secret-store-locked" + again
	denied      = "503|secret-store-denied" + again
	unheard     = "503|secret-store-unanswered" + again
	lost        = "503|secret-store-unavailable" + again
	noData      = "503|database-unavailable" + again
	noAudit     = "503|audit-unavailable" + again
)

var errDatabase = fmt.Errorf("%w: disk I/O error", secrets.ErrDatabaseUnavailable)

// backing has one LLM profile and its secret. It stands in for the database, the
// audit log, and the server's lock.
type backing struct {
	app.Store
	*secretstest.Fake

	profiles                        *app.Service
	kind                            secrets.Type  // The secret's.
	atProfile, atSecret             secrets.State // As the read of each record finds it.
	profileErr, secretErr, auditErr error
	grants                          int    // The audit entries.
	moved                           uint64 // How far the secret's version has moved.
	stallProfile, stallOnRenewal    bool
}

func newBacking(t *testing.T) *backing {
	t.Helper()

	var back backing

	back.Fake = secretstest.NewFake(0)
	back.atProfile, back.atSecret = secrets.Ready, secrets.Ready
	back.kind = secrets.ClaudeCodeOAuthToken
	service := secretstest.NewService(&back, &back, slog.New(slog.DiscardHandler))
	back.profiles = app.New(&back, profileSecrets{&back}, service)

	_, err := back.Put(t.Context(), secretstest.Key(secretID, 1), item(back.kind, token))
	if err != nil {
		t.Fatal(err)
	}

	return &back
}

// item is what the store keeps for a secret of the type with this value.
func item(kind secrets.Type, value string) []byte {
	encoded, _ := secrets.TextData(kind.Field(), value).Encode()

	return encoded
}

func (b *backing) ReadLLMProfile(
	ctx context.Context, projectID string, key models.Lookup,
) (models.Profile, error) {
	var profile models.Profile

	if b.stallProfile {
		<-ctx.Done()

		return profile, errDatabase
	}

	if projectID != project || key.Ref.Name != profileName ||
		key.Ref.Provider.SecretType() != b.kind {
		return profile, models.ErrNotFound
	}

	profile.ID, profile.Ref, profile.SecretID = "profile", key.Ref, secretID

	return profile, b.profileErr
}

// profileSecrets are the secret records as a profile's read finds them, before a grant.
type profileSecrets struct{ *backing }

func (p profileSecrets) ReadSecret(context.Context, string) (secrets.Secret, error) {
	var record secrets.Secret

	record.ID, record.Type = secretID, p.kind
	record.Version, record.State = 1+p.moved, p.atProfile

	return record, nil
}

func (p profileSecrets) GetSecretsByIDs(
	ctx context.Context, ids []string,
) (map[string]secrets.Secret, error) {
	return p.backing.GetSecretsByIDs(ctx, ids)
}

func (b *backing) ReadSecret(context.Context, string) (secrets.Secret, error) {
	var record secrets.Secret

	record.ID, record.Type = secretID, b.kind
	record.Version, record.State = 1+b.moved, b.atSecret

	return record, b.secretErr
}

func (b *backing) GetSecretsByIDs(
	ctx context.Context, ids []string,
) (map[string]secrets.Secret, error) {
	record, err := b.ReadSecret(ctx, secretID)
	if err != nil {
		return nil, err
	}

	found := make(map[string]secrets.Secret, len(ids))
	for _, id := range ids {
		if id == secretID {
			found[id] = record
		}
	}

	return found, nil
}

func (b *backing) AppendSecretAudit(context.Context, audit.Entry) error {
	if b.auditErr == nil {
		b.grants++
	}

	return b.auditErr
}

func (*backing) Held(context.Context) error { return nil }

func (b *backing) SetSecretState(
	_ context.Context, _ secrets.Secret, next secrets.State, _ string,
) error {
	b.atProfile, b.atSecret = next, next

	return nil
}

// An item from before a secret had data counts as missing, and the answer says to sign in
// again.
func TestGatewayOldItem(t *testing.T) {
	t.Parallel()

	back, key := newBacking(t), secretstest.Key(secretID, 1)
	gone := back.Delete(t.Context(), key)

	_, err := back.Put(t.Context(), key, []byte(token))
	if gone != nil || err != nil {
		t.Fatal(gone, err)
	}

	for _, paused := range []bool{true, false} {
		_, body, _ := back.ask(t, nil, named, post(credential, ""), missing)
		if !strings.Contains(body, "sign in again") || strings.Contains(body, pauseText) != paused {
			t.Errorf("answer %q", body)
		}
	}
}

// ask sends message through a gateway, and expects the verdict. It returns the
// answer's header, its body, and the log line.
func (b *backing) ask(
	t *testing.T, upstream app.Provider, profile, message, want string,
) (http.Header, string, string) {
	t.Helper()

	var logged bytes.Buffer

	log := slog.New(slog.NewTextHandler(&logged, nil))
	forwarder := app.NewForwarder(upstream, log, ignoreTimeout)
	gateway := app.NewGateway(b.profiles, forwarder, project, nil)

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
func (b *backing) wantRefusal(
	t *testing.T, profile, message, want string, paused bool,
) string {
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

	return body
}

func TestGatewayRefuses(t *testing.T) {
	t.Parallel()

	upload := strings.Repeat("x", 5<<20)
	message := post(credential+beta+"Content-Length: "+strconv.Itoa(len(upload))+"\r\n", upload)
	store := func(err error) func(*backing) { return func(b *backing) { b.Fail(err) } }
	// What reading the profile's record says, and then the secret's in the load.
	first := func(state secrets.State, err error) func(*backing) {
		return func(b *backing) { b.atProfile, b.profileErr = state, err }
	}
	load := func(state secrets.State, err error) func(*backing) {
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
		"deleted":           {named, first(secrets.Deleted, nil), deleted, false},
		"deleted in load":   {named, load("", secrets.ErrNotFound), deleted, true},
		"to rotate":         {named, first(secrets.NeedsRotation, nil), rotate, false},
		"to rotate in load": {named, load(secrets.NeedsRotation, nil), rotate, true},
		"missing":           {named, first(secrets.Missing, nil), missing, false},
		"missing in load":   {named, store(secrets.ErrSecretNotFound), missing, true},
		"locked":            {named, store(secrets.ErrSecretStoreLocked), locked, true},
		"denied":            {named, store(secrets.ErrSecretStoreDenied), denied, true},
		"unanswered":        {named, store(secrets.ErrSecretStoreUnanswered), unheard, true},
		"unavailable":       {named, store(secrets.ErrSecretStoreUnavailable), lost, true},
		"database":          {named, first(secrets.Ready, errDatabase), noData, false},
		"database in load":  {named, load(secrets.Ready, errDatabase), noData, false},
		"no audit":          {named, func(b *backing) { b.auditErr = errDatabase }, noAudit, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			back := newBacking(t)
			if test.change != nil {
				test.change(back)
			}

			body := back.wantRefusal(t, test.profile, message, test.want, test.paused)

			// An agent reads this, and mustn't take the window for its own to answer.
			const window = "a person has to choose Always Allow there"
			if test.want == unheard && !strings.Contains(body, window) {
				t.Errorf("the refusal doesn't say what a person does: %q", body)
			}

			// An agent has to read why a locked or damaged database fails its request.
			const reason = "afakt can't read its database"
			if test.want == noData && !strings.Contains(body, reason) {
				t.Errorf("the refusal doesn't say that the database can't be read: %q", body)
			}
		})
	}
}

// A locked store isn't asked again within the minute, and the agent still goes on.
func TestGatewayRepeatsFailure(t *testing.T) {
	t.Parallel()

	back := newBacking(t)
	back.Fail(secrets.ErrSecretStoreLocked)

	for range 2 {
		back.wantRefusal(t, named, harness(), locked, true)
	}

	if back.grants != 1 {
		t.Errorf("the store was asked %d times, want once", back.grants)
	}
}

// The provider's answer passes as it is, whatever it says. The log and the profile's
// state tell a refused secret. A request without the placeholder needs no secret, so a
// locked store doesn't stop it, and its 401 says nothing about the secret.
func TestGatewayAnswers(t *testing.T) {
	t.Parallel()

	const (
		used    = ` secret_id=secret secret_version=1 route=/v1/messages status=%d reason="" outcome=`
		refused = " secret_id=secret secret_version=1 route=/v1/messages status=%d reason=secret-refused outcome="
		unused  = ` secret_id="" secret_version=0 route=/v1/messages status=%d reason="" outcome=`
		failed  = "upstream-error "
	)

	for _, test := range []struct {
		status         int
		fields, logged string
		grants         int
	}{
		{http.StatusOK, credential, used + "ok ", 1},
		{http.StatusTemporaryRedirect, credential, used + "ok ", 1},
		{http.StatusTooManyRequests, credential, used + failed, 1},
		{http.StatusUnauthorized, credential, refused + failed, 1},
		{http.StatusUnauthorized, "", unused + failed, 0},
		{http.StatusUnauthorized, "X-Api-Key: placeholder\r\n", unused + failed, 0},
	} {
		back, sent := newBacking(t), ""
		if test.grants == 0 {
			back.Fail(secrets.ErrSecretStoreLocked)
		}

		upstream := provider(func(
			ctx context.Context, request models.ModelRequest,
		) (models.ModelResponse, io.ReadCloser, error) {
			sent = fmt.Sprint(request.Header)
			header := http.Header{"X-Limit": {"5h"}, "Location": {"https://elsewhere.example/"}}
			got, body, err := answers(header, strings.NewReader("theirs"))(ctx, request)
			got.Status = test.status

			return got, body, err
		})
		header, body, line := back.ask(
			t, upstream, named, post(test.fields, ""), strconv.Itoa(test.status)+"|||",
		)

		if header.Get("X-Limit")+header.Get("Location") != "5hhttps://elsewhere.example/" ||
			body != "theirs" || !strings.Contains(line, fmt.Sprintf(test.logged, test.status)) {
			t.Errorf("%+v: got %v %q, log %q", test, header, body, line)
		}

		if strings.Count(sent, token) != test.grants || back.grants != test.grants {
			t.Errorf("%+v: sent %s after %d grants", test, sent, back.grants)
		}

		key, _ := models.ParseLookup(named)

		view, err := back.profiles.Get(t.Context(), project, key)
		if err != nil || (view.Reason == models.ReasonSecretRefused) !=
			strings.HasPrefix(test.logged, refused) {
			t.Errorf("%+v: profile %+v, %v", test, view, err)
		}
	}
}
