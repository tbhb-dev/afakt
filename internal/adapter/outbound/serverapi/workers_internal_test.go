// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

const (
	workerID  = "worker_01kc000000e008000000000001"
	workerTag = `"` + workerID + `:1"`
	attic     = `{"id":"` + workerID + `","name":"attic"}`
)

// standIn answers each request with the next of its answers, and keeps the method, the
// path, If-Match and the body of each.
type standIn struct {
	answers []response
	asked   []string
}

type response struct {
	status    int
	tag, body string
}

func (s *standIn) serve(t *testing.T) *Client {
	t.Helper()

	done := make(chan struct{}, 1)
	done <- struct{}{}

	client, _ := serve(t, func(conn net.Conn) {
		<-done
		defer func() { done <- struct{}{} }()

		request, err := http.ReadRequest(bufio.NewReader(conn))
		if err != nil || len(s.answers) == 0 {
			return
		}

		body, _ := io.ReadAll(request.Body)
		s.asked = append(s.asked, strings.TrimSpace(strings.Join([]string{
			request.Method, request.RequestURI, request.Header.Get("If-Match"), string(body),
		}, " ")))

		next := s.answers[0]
		s.answers = s.answers[1:]

		tag := ""
		if next.tag != "" {
			tag = "ETag: " + next.tag + "\r\n"
		}

		_, _ = fmt.Fprintf(conn, "HTTP/1.1 %d Text\r\n%sContent-Length: %d\r\n\r\n%s",
			next.status, tag, len(next.body), next.body)
	})

	return client
}

func TestWorkers(t *testing.T) {
	t.Parallel()

	stand := &standIn{[]response{{200, "", `{"workers":[` + attic + `]}`}}, nil}

	found, err := stand.serve(t).Workers(t.Context())
	requireOK(t, err)

	if len(found) != 1 || found[0].Name != "attic" ||
		!slices.Equal(stand.asked, []string{"GET /api/v1/workers"}) {
		t.Errorf("got %+v after %v", found, stand.asked)
	}
}

func TestWorkerAndDelete(t *testing.T) {
	t.Parallel()

	gone := `{"id":"` + workerID + `","name":"attic","workloads":{"total":0,"items":[]}}`
	stand := &standIn{[]response{{200, workerTag, attic}, {200, "", gone}, {200, "", gone}}, nil}
	client := stand.serve(t)

	found, tag, err := client.Worker(t.Context(), "attic")
	requireOK(t, err)
	_, err = client.DeleteWorker(t.Context(), found.Id, tag, false)
	requireOK(t, err)
	_, err = client.DeleteWorker(t.Context(), found.Id, tag, true)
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
		stand := &standIn{[]response{{200, tag, attic}}, nil}

		_, got, err := stand.serve(t).Worker(t.Context(), "attic")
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
		status int
		code   string
	}{
		{404, "worker-not-found"},
		{412, "revision-mismatch"},
		{428, "precondition-required"},
	} {
		body := `{"code":"` + serverv1.Value(test.code) + `","detail":"Said."}`
		stand := &standIn{[]response{{test.status, "", body}, {test.status, "", body}}, nil}
		client := stand.serve(t)

		_, _, err := client.Worker(t.Context(), workerID)
		requireCode(t, err, test.code+": Said.", "")
		_, err = client.DeleteWorker(t.Context(), workerID, workerTag, false)
		requireCode(t, err, test.code+": Said.", "")
	}

	for _, answer := range []response{{200, "", "{}"}, {204, "", ""}} {
		stand := &standIn{[]response{answer}, nil}

		var err error
		if answer.status == 204 {
			_, err = stand.serve(t).Workers(t.Context())
		} else {
			_, err = stand.serve(t).DeleteWorker(t.Context(), workerID, workerTag, false)
		}

		requireCode(t, err, "server-error: ", "")
	}
}

// A report's answer says whether somebody removed the worker.
func TestReportRemoved(t *testing.T) {
	t.Parallel()

	for body, want := range map[string]error{
		`{}`: nil, `{"removed":false}`: nil, `{"removed":true}`: worker.ErrRemoved,
	} {
		stand := &standIn{[]response{{200, "", body}}, nil}

		var report worker.Report

		err := stand.serve(t).Report(t.Context(), report)
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", body, err, want)
		}
	}
}

// A removal that the server refuses carries the workloads that it has there.
func TestDeleteWorkerWithWorkloads(t *testing.T) {
	t.Parallel()

	body := `{"code":"WorkerHasWorkloads","detail":"Said.","workloads":{"total":2,` +
		`"items":[{"id":"workload_1","name":"build","state":"Exited"},` +
		`{"id":"workload_2","state":"Running"}]}}`
	stand := &standIn{[]response{{409, "", body}}, nil}

	_, err := stand.serve(t).DeleteWorker(t.Context(), workerID, workerTag, false)

	held, is := errors.AsType[*worker.HasWorkloadsError](err)
	if !is || held.Held.Total != 2 || len(held.Held.Workloads) != 2 ||
		held.Held.Workloads[0].Name != "build" || held.Held.Workloads[1].Name != "" {
		t.Fatalf("got %v", err)
	}

	requireCode(t, err, "worker-has-workloads: Said.", "")
}

// A change of labels goes out with the tag, as a patch that keeps an empty value and
// gives a removal none.
func TestLabelWorker(t *testing.T) {
	t.Parallel()

	stand := &standIn{[]response{{200, "", attic}}, nil}

	changed, err := stand.serve(t).LabelWorker(t.Context(), workerID, workerTag,
		[]worker.LabelChange{
			{Op: worker.LabelAdd, Key: "network", Value: ""},
			{Op: worker.LabelRemove, Key: "room", Value: ""},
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

	stand := &standIn{[]response{{200, "", attic}, {200, "", attic}}, nil}
	client := stand.serve(t)

	for _, closed := range []bool{true, false} {
		_, err := client.CordonWorker(t.Context(), workerID, workerTag, closed)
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
