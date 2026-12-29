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
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// standIn answers each request with the next of its answers, and keeps the method, the
// path and If-Match of each.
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

		_, _ = io.Copy(io.Discard, request.Body)
		s.asked = append(s.asked, strings.TrimSpace(request.Method+" "+request.RequestURI+" "+
			request.Header.Get("If-Match")))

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

	asked := make(chan string, 1)
	client, _ := serve(t, func(conn net.Conn) {
		asked <- reply(conn, 200, `{"workers":[{"id":"worker_1","name":"attic"}]}`)
	})

	found, err := client.Workers(t.Context())
	requireOK(t, err)

	if len(found) != 1 || found[0].Name != "attic" {
		t.Errorf("got %+v", found)
	}

	if got := <-asked; got != "GET /api/v1/workers " {
		t.Errorf("asked %q", got)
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
