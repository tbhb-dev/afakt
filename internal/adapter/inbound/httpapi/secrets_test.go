// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	listRecords = "GET /api/v1/secrets"
	viewRecord  = listRecords + "/"
	noStore     = "no-store"
)

// fakeSecrets has the same answer for each call, and keeps the ID that a view asks for.
type fakeSecrets struct {
	records []secret.Secret
	err     error
	viewed  string
}

func (f *fakeSecrets) List(context.Context) ([]secret.Secret, error) { return f.records, f.err }

func (f *fakeSecrets) View(_ context.Context, secretID string) (secret.Secret, error) {
	f.viewed = secretID

	return storedSecret("claude"), f.err
}

func storedSecret(name string) secret.Secret {
	var record secret.Secret

	record.ID, record.ProjectID, record.Name = secretID, "project_"+suffix, name
	record.Type, record.State = secret.ClaudeCodeOAuthToken, secret.Unchecked
	record.Version, record.Revision, record.Expiry = 1, 1, secret.ExpiryUnknown
	record.CreatedAt = time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)

	return record
}

func startSecrets(t *testing.T, network string, uid int, service httpapi.SecretService) *server {
	t.Helper()

	return serve(t, network, func(_ context.Context, mux *http.ServeMux, log *slog.Logger) error {
		httpapi.RegisterSecrets(mux, log, service, uid)

		return nil
	})
}

func TestSecretAnswers(t *testing.T) {
	t.Parallel()

	const (
		missing = `"code":"secret-not-found"`
		whole   = `"name":"claude","revision":1,"state":"unchecked","type":"claude-code-oauth-token"`
	)

	checker, err := wirecheck.New(serverv1.Schemas)
	requireOK(t, err)

	var causes []string // Only the log has them.

	service := new(fakeSecrets)
	srv := startSecrets(t, unixNetwork, os.Geteuid(), service)
	two := []secret.Secret{storedSecret("second"), storedSecret("first")}

	for _, test := range []struct {
		target  string
		records []secret.Secret
		err     error
		status  int
		want    []string
	}{
		{listRecords, nil, nil, 200, []string{`{"secrets":[]}`}},
		{listRecords, two, nil, 200, []string{`"name":"second"`, `"name":"first"`}},
		{listRecords, two, io.ErrUnexpectedEOF, 500, []string{internal}},
		{viewRecord + secretID, nil, nil, 200, []string{whole}},
		{viewRecord + secretID, nil, secret.ErrNotFound, 404, []string{missing}},
		{viewRecord + "nonsense", nil, typeid.ErrID, 404, []string{missing}},
		{viewRecord + secretID, nil, io.ErrUnexpectedEOF, 500, []string{internal}},
	} {
		service.records, service.err, service.viewed = test.records, test.err, ""
		status, header, body := send(srv.dial(t), test.target, 0, "")
		_, asked, _ := strings.Cut(test.target, viewRecord)

		if status != test.status || !holds(body, test.want...) || service.viewed != asked ||
			strings.Contains(body, "EOF") || header.Get("Cache-Control") != noStore {
			t.Errorf("%+v: got %d %v %s for %q", test, status, header, body, service.viewed)
		}

		definition := map[bool]string{true: "SecretList", false: "Secret"}[asked == ""]
		trace := checkAnswer(t, checker, definition, status, strings.TrimSuffix(body, "<nil>"))

		if status == http.StatusInternalServerError {
			causes = append(causes, `error="unexpected EOF" trace_id=`+trace)
		}
	}

	requireOK(t, srv.stop())

	if !holds(srv.logs.String(), causes...) || len(causes) != 2 {
		t.Errorf("want %q in the log: %s", causes, &srv.logs)
	}
}

// A call of the service would panic here, because it's nil.
func TestSecretsRefuseOthers(t *testing.T) {
	t.Parallel()

	for _, srv := range []*server{
		startSecrets(t, tcpNetwork, os.Geteuid(), nil),
		startSecrets(t, unixNetwork, os.Geteuid()+1, nil),
	} {
		for _, target := range []string{listRecords, viewRecord + secretID} {
			status, _, body := send(srv.dial(t), target, 0, "")
			if status != http.StatusForbidden || !strings.Contains(body, notAllowed) {
				t.Errorf("%s over %s: got %d %s", target, srv.network, status, body)
			}
		}

		requireOK(t, srv.stop())
	}
}
