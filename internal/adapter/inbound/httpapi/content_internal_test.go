// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/app/workload/content"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// emptyDigest is the digest of no bytes.
const emptyDigest = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// contentFake is a database and an object store whose writes fail with fails.
type contentFake struct {
	content.Records
	content.Objects

	fails     error
	stored    []byte
	completed int
}

func (*contentFake) DeploymentID(context.Context) (string, error) { return "deployment", nil }

func (f *contentFake) BeginContent(context.Context, workload.Content) error { return f.fails }

func (f *contentFake) CompleteContent(context.Context, string, string, time.Time) error {
	f.completed++

	return nil
}

func (f *contentFake) Put(_ context.Context, _ string, data []byte) (string, error) {
	f.stored = bytes.Clone(data)

	return "nuid", nil
}

func (f *contentFake) Get(context.Context, string, string, int64) ([]byte, error) {
	return f.stored, nil
}

func contentOver(fake *contentFake) *content.Service {
	service := content.New(fake, "project", time.Now)
	service.Connect(fake)

	return service
}

// deaf loses every answer, as a connection does that breaks after the request.
type deaf struct{ *httptest.ResponseRecorder }

func (deaf) Write([]byte) (int, error) { return 0, errors.ErrUnsupported }

func TestUpload(t *testing.T) {
	t.Parallel()

	fake := &contentFake{nil, nil, nil, nil, 0}
	server := new(Server)
	server.Content = contentOver(fake)
	mux := http.NewServeMux()
	server.registerContent(t.Context(), mux, slog.New(slog.DiscardHandler), 0)

	post := func(writer http.ResponseWriter, query, body string) {
		ctx := context.WithValue(t.Context(), callerKey{}, 0)
		mux.ServeHTTP(writer, httptest.NewRequestWithContext(ctx, http.MethodPost,
			"/api/v1/workload-inputs"+query, strings.NewReader(body)))
	}
	query := func(size, body string) string {
		return "?size=" + size + "&digest=" + workload.Digest([]byte(body))
	}

	recorder := httptest.NewRecorder()
	post(recorder, query("5", "input"), "input")

	body := recorder.Body.String()
	if recorder.Code != http.StatusCreated || !strings.Contains(body, `"size":5`) ||
		!strings.Contains(body, `"digest":"`+workload.Digest([]byte("input"))+`"`) {
		t.Errorf("got %d %s", recorder.Code, body)
	}

	for target, code := range map[string]string{
		query("4", "input"):                  "content-size-mismatch",
		query("5", "other"):                  "content-digest-mismatch",
		query("8388609", "input"):            "content-too-large",
		"":                                   badRequest,
		"?size=5":                            badRequest,
		query("-1", "input"):                 badRequest,
		"?size=5&digest=sha256:ABC":          badRequest,
		query("5", "input") + "&size=5":      badRequest,
		query("5", "input") + "&dry_run=yes": badRequest,
		"?size=%zz&digest=x":                 badRequest,
	} {
		recorder = httptest.NewRecorder()
		post(recorder, target, "input")

		if recorder.Code < http.StatusBadRequest ||
			!strings.Contains(recorder.Body.String(), `"code":"`+code+`"`) {
			t.Errorf("%s: got %d %s, want %s", target, recorder.Code, recorder.Body, code)
		}
	}

	// The caller never learns the reference, and the content still is complete.
	post(deaf{httptest.NewRecorder()}, query("0", ""), "")

	if fake.completed != 2 {
		t.Errorf("got %d complete inputs, want 2", fake.completed)
	}
}
