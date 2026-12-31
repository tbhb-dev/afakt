// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	workerID  = "worker_01kc000000e008000000000001"
	workerTag = `"` + workerID + `:1"`
	attic     = `{"id":"` + workerID + `","name":"attic"}`
)

// standIn answers each request with the next of its answers, and keeps the method, the
// path, If-Match and the body of each.
type standIn struct {
	mu      sync.Mutex
	answers []response
	asked   []string
}

type response struct {
	status    int
	tag, body string
}

func (s *standIn) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	body, _ := io.ReadAll(request.Body)
	s.asked = append(s.asked, strings.TrimSpace(strings.Join([]string{
		request.Method, request.RequestURI, request.Header.Get("If-Match"), string(body),
	}, " ")))

	if len(s.answers) == 0 {
		writer.WriteHeader(http.StatusTeapot)

		return
	}

	next := s.answers[0]
	s.answers = s.answers[1:]

	if next.tag != "" {
		writer.Header().Set("ETag", next.tag)
	}

	kind := "application/json"
	if next.status >= http.StatusBadRequest {
		kind = "application/problem+json"
	}

	writer.Header().Set("Content-Type", kind)
	writer.WriteHeader(next.status)
	_, _ = io.WriteString(writer, next.body)
}

func serving(t *testing.T, answers ...response) (server, *standIn) {
	t.Helper()

	stand := new(standIn)
	stand.answers = answers
	listening := httptest.NewServer(stand)
	t.Cleanup(listening.Close)

	asks, err := connect(func() (*sdk.Client, error) {
		return sdk.New(sdk.Config{
			Address: listening.URL, Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: 0,
		})
	})
	if err != nil {
		t.Fatal(err)
	}

	return asks, stand
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func requireCode(t *testing.T, err error, code string) {
	t.Helper()

	if got, _ := cli.ErrorCode(err); got != code {
		t.Errorf("code %q of %v, want %q", got, err, code)
	}
}

func TestWorkers(t *testing.T) {
	t.Parallel()

	asks, stand := serving(t, response{200, "", `{"workers":[` + attic + `]}`})

	found, err := asks.Workers(t.Context())
	requireOK(t, err)

	if len(found) != 1 || found[0].Name != "attic" ||
		!slices.Equal(stand.asked, []string{"GET /api/v1/workers"}) {
		t.Errorf("got %+v after %v", found, stand.asked)
	}
}

func TestWorkerAndDelete(t *testing.T) {
	t.Parallel()

	gone := `{"id":"` + workerID + `","name":"attic","workloads":{"total":0,"items":[]}}`
	asks, stand := serving(t, response{200, workerTag, attic}, response{200, "", gone},
		response{200, "", gone})

	found, tag, err := asks.Worker(t.Context(), "attic")
	requireOK(t, err)
	_, err = asks.DeleteWorker(t.Context(), found.Id, tag, false)
	requireOK(t, err)
	_, err = asks.DeleteWorker(t.Context(), found.Id, tag, true)
	requireOK(t, err)

	want := []string{
		"GET /api/v1/workers/attic",
		"DELETE /api/v1/workers/" + workerID + " " + workerTag,
		"DELETE /api/v1/workers/" + workerID + "?force=true " + workerTag,
	}
	if !slices.Equal(stand.asked, want) {
		t.Errorf("asked %q, want %q", stand.asked, want)
	}
}

// Safety: a tag that's missing, weak, unquoted or of another ID is refused.
func TestWorkerTag(t *testing.T) {
	t.Parallel()

	for _, tag := range []string{
		"", "W/" + workerTag, workerID + ":1", `"` + workerID + `"`, `"` + workerID + `:x"`,
		`"worker_01kc000000e008000000000002:1"`,
	} {
		asks, _ := serving(t, response{200, tag, attic})

		_, got, err := asks.Worker(t.Context(), "attic")
		if got != "" || err == nil || !strings.Contains(err.Error(), "ETag") {
			t.Errorf("%q: %q, %v", tag, got, err)
		}
	}
}

// The errors of the server reach the caller with their codes. Only an answer about the
// same worker counts for a removal, and no other call takes a 204.
func TestWorkerAnswers(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		status        int
		problem, code string
	}{
		{404, "WorkerNotFound", "worker-not-found"},
		{412, "RevisionMismatch", "revision-mismatch"},
		{428, "PreconditionRequired", "precondition-required"},
		{503, "WorkersUnavailable", "workers-unavailable"},
	} {
		refusal := response{test.status, "", `{"code":"` + test.problem + `","detail":"Said."}`}
		asks, _ := serving(t, refusal, refusal)

		_, _, err := asks.Worker(t.Context(), workerID)
		requireCode(t, err, test.code)
		_, err = asks.DeleteWorker(t.Context(), workerID, workerTag, false)
		requireCode(t, err, test.code)
	}

	asks, _ := serving(t, response{200, "", "{}"}, response{204, "", ""})

	_, err := asks.DeleteWorker(t.Context(), workerID, workerTag, false)
	requireCode(t, err, "server-error")
	_, err = asks.Workers(t.Context())
	requireCode(t, err, "server-answer")
}

// A removal that the server refuses carries the workloads that it has there.
func TestDeleteWorkerWithWorkloads(t *testing.T) {
	t.Parallel()

	body := `{"code":"WorkerHasWorkloads","detail":"Said.","workloads":{"total":2,` +
		`"items":[{"id":"workload_1","name":"build","status":{"phase":"Finished"}},` +
		`{"id":"workload_2","status":{"phase":"Active"}}]}}`
	asks, _ := serving(t, response{409, "", body})

	_, err := asks.DeleteWorker(t.Context(), workerID, workerTag, false)

	held, has := errors.AsType[*workloads.HasWorkloadsError](err)
	want := []workloads.HeldWorkload{
		{ID: "workload_1", Name: "build", Phase: workloads.WorkloadFinished},
		{ID: "workload_2", Name: "", Phase: workloads.WorkloadActive},
	}

	if !has || held.Held.Total != 2 || !slices.Equal(held.Held.Workloads, want) {
		t.Fatalf("got %v", err)
	}

	requireCode(t, err, "worker-has-workloads")
}

// A change of labels goes out with the tag, as a patch that keeps an empty value and
// gives a removal none.
func TestLabelWorker(t *testing.T) {
	t.Parallel()

	asks, stand := serving(t, response{200, workerTag, attic})

	changed, err := asks.LabelWorker(t.Context(), workerID, workerTag,
		[]workloads.LabelChange{
			{Op: workloads.LabelAdd, Key: "network", Value: ""},
			{Op: workloads.LabelRemove, Key: "room", Value: ""},
		})
	requireOK(t, err)

	want := []string{"PATCH /api/v1/workers/" + workerID + " " + workerTag +
		` [{"op":"add","path":"/labels/network","value":""},{"op":"remove","path":"/labels/room"}]`}
	if changed.Name != "attic" || !slices.Equal(stand.asked, want) {
		t.Errorf("got %+v after %q", changed, stand.asked)
	}
}

// Closing and opening a worker send the tag and no body.
func TestCordonWorker(t *testing.T) {
	t.Parallel()

	answered := response{200, workerTag, attic}
	asks, stand := serving(t, answered, answered)

	for _, closed := range []bool{true, false} {
		_, err := asks.CordonWorker(t.Context(), workerID, workerTag, closed)
		requireOK(t, err)
	}

	want := []string{
		"POST /api/v1/workers/" + workerID + "/cordon " + workerTag,
		"POST /api/v1/workers/" + workerID + "/uncordon " + workerTag,
	}
	if !slices.Equal(stand.asked, want) {
		t.Errorf("asked %q, want %q", stand.asked, want)
	}
}
