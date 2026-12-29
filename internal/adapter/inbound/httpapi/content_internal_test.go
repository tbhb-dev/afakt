// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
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

// OutputParts has one stored part on standard output: the bytes of stored.
func (f *contentFake) OutputParts(
	_ context.Context, asked workload.OutputQuery,
) (workload.Output, []workload.StoredPart, error) {
	var output workload.Output

	if asked.Stream != workload.Stdout || len(f.stored) == 0 {
		return output, nil, f.fails
	}

	size := int64(len(f.stored))
	output.Size = size

	return output, []workload.StoredPart{
		{
			Offset:     0,
			Size:       size,
			Digest:     workload.Digest(f.stored),
			ObjectName: "name",
			ObjectNUID: "nuid",
		},
	}, f.fails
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

// The bytes of a guest come back as they are, with a type that no browser may
// guess over, and never into a log.
func TestReadOutput(t *testing.T) {
	t.Parallel()

	const script = "<script>alert(1)</script>\x00\xff"

	var logged strings.Builder

	fake := &contentFake{nil, nil, nil, []byte(script), 0}
	server := new(Server)
	server.Content, server.Project = contentOver(fake), testProject
	mux := http.NewServeMux()
	server.registerContent(t.Context(), mux, slog.New(slog.NewTextHandler(&logged, nil)), 0)

	get := func(path string) *httptest.ResponseRecorder {
		ctx := context.WithValue(t.Context(), callerKey{}, 0)
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequestWithContext(ctx, http.MethodGet,
			"/api/v1/workloads/"+parentID+"/starts/"+startID+"/output/"+path, nil))

		return recorder
	}

	recorder := get("stdout?offset=1&size=1048576")
	headers := recorder.Header()

	for name, want := range map[string]string{
		"Content-Type": "application/octet-stream", "X-Content-Type-Options": "nosniff",
		"Afakt-Output-End": strconv.Itoa(len(script)), "Afakt-Output-State": "open",
		"Cache-Control": "no-store",
	} {
		if headers.Get(name) != want {
			t.Errorf("%s: got %q, want %q", name, headers.Get(name), want)
		}
	}

	if recorder.Code != http.StatusOK || recorder.Body.String() != script[1:] {
		t.Errorf("got %d %q", recorder.Code, recorder.Body)
	}

	for _, path := range []string{
		"stdin?offset=0&size=1", "stdout", "stdout?offset=0", "stdout?size=1",
		"stdout?offset=-1&size=1", "stdout?offset=0&size=0", "stdout?offset=0&size=1048577",
		"stdout?offset=0&size=1&size=1", "stdout?offset=0&size=1&more=1", "stdout?offset=%zz&size=1",
	} {
		if refused := get(path); refused.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d %s", path, refused.Code, refused.Body)
		}
	}

	// A part that isn't what its record says never reaches the caller.
	fake.fails = errors.ErrUnsupported

	if failed := get("stdout?offset=0&size=1"); failed.Code != http.StatusInternalServerError {
		t.Errorf("got %d %s", failed.Code, failed.Body)
	}

	if strings.Contains(logged.String(), "script") {
		t.Errorf("a log line has the output: %s", logged.String())
	}
}

var errDatabase = errors.New("a database's words, because")

// The log says why the content store failed, and nothing of another cause.
func TestContentCauseInTheLog(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		err    error
		logged bool
	}{
		{fmt.Errorf("%w: because", workload.ErrContentStoreFull), true},
		{fmt.Errorf("%w: because", workload.ErrContentStoreUnavailable), true},
		{fmt.Errorf("%w: because", workload.ErrContentDamaged), true},
		{errDatabase, false},
	} {
		got := loggable("read", row.err).Error()
		if strings.Contains(got, "because") != row.logged {
			t.Errorf("%v: got %q", row.err, got)
		}
	}
}
