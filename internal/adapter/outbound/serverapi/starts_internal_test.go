// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

const (
	takenStart   = "workload_start_01kc000000e008000000000001"
	databaseDown = "database-unavailable"
)

// startClient is a client of a server on link.sock that answers each request
// with status and body, and tells asked what it got.
func startClient(t *testing.T, status int, body string, asked chan<- string) *Client {
	t.Helper()

	listener := listen(t)
	client := NewLink(func() (string, error) { return listener.Addr().String(), nil })

	var server http.Server

	server.Protocols = client.protocols
	server.Handler = http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		sent, _ := io.ReadAll(req.Body)
		asked <- req.Method + " " + req.RequestURI + " " + string(sent)

		writer.WriteHeader(status)
		_, _ = io.WriteString(writer, body)
	})

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(func() { _ = server.Close() })

	return client
}

func theClaim() worker.Claim {
	return worker.Claim{StartID: takenStart, WorkerID: workerID, Run: 3, Reservation: 2}
}

func TestPreparationRequest(t *testing.T) {
	t.Parallel()

	asked := make(chan string, 1)
	client := startClient(t, http.StatusOK, `{"workloadID":"workload_01kc000000e008000000000001",
		"image":"example.test/tools:1","imageDigest":"sha256:ab",
		"resources":{"vcpus":2,"memory":"8GiB"},"disks":[
		{"name":"workspace","size":"32GiB"},{"name":"scratch","size":"64GiB"}]}`, asked)

	needs, err := client.Preparation(t.Context(), theClaim())
	want := worker.Preparation{
		WorkloadID: "workload_01kc000000e008000000000001", Image: "example.test/tools:1",
		ImageDigest: "sha256:ab", VCPUs: 2, Memory: "8GiB",
		WorkspaceBytes: 32 << 30, ScratchBytes: 64 << 30,
	}
	request := <-asked

	if err != nil || needs != want || request != "GET /v1/starts/"+takenStart+
		"/preparation?id="+workerID+"&reservation=2&run=3 " {
		t.Errorf("%q: %+v, %v", request, needs, err)
	}
}

func TestClaimRequest(t *testing.T) {
	t.Parallel()

	asked := make(chan string, 1)
	client := startClient(t, http.StatusOK, `{"receipt":{"control":7,"run":3,
		"claimedAt":"2026-12-30T01:00:00Z","deadline":"2026-12-30T02:00:00Z",
		"expiresAt":"2026-12-30T03:00:00Z","stopped":true,"command":["make","test"]}}`, asked)

	answer, err := client.Claim(t.Context(), theClaim())
	at := func(hour int) time.Time { return time.Date(2026, 12, 30, hour, 0, 0, 0, time.UTC) }
	want := worker.Receipt{
		Control: 7, Run: 3, ClaimedAt: at(1), Deadline: at(2), ExpiresAt: at(3), Stopped: true,
	}
	request := <-asked

	if err != nil || answer.Receipt != want || answer.Ended != nil ||
		!slices.Equal(answer.Command, []string{"make", "test"}) ||
		request != "POST /v1/starts/"+takenStart+"/claim "+
			`{"id":"`+workerID+`","reservation":2,"run":3}` {
		t.Errorf("%q: %+v, %v", request, answer, err)
	}
}

func TestClaimAnswers(t *testing.T) {
	t.Parallel()

	for body, want := range map[string]string{
		`{"ended":{"outcome":"failed","reason":"no-worker-fits"}}`: "no-worker-fits",
		`{"ended":{"outcome":"stopped"}}`:                          "",
	} {
		client := startClient(t, http.StatusOK, body, make(chan string, 1))

		answer, err := client.Claim(t.Context(), theClaim())
		if err != nil || answer.Ended == nil || answer.Ended.Reason != want {
			t.Errorf("%s: %+v, %v", body, answer, err)
		}
	}

	client := startClient(t, http.StatusOK, `{}`, make(chan string, 1))

	_, err := client.Claim(t.Context(), theClaim())
	if err == nil {
		t.Error("an empty answer is no receipt")
	}
}

// The server's last word comes back as one, and any other error can pass.
func TestStartLastWords(t *testing.T) {
	t.Parallel()

	refuse := func(client *Client, ctx context.Context) error {
		return client.Refuse(ctx, worker.Refusal{
			Claim: theClaim(), Reason: worker.DiskFull, Message: "full",
		})
	}
	claim := func(client *Client, ctx context.Context) error {
		_, err := client.Claim(ctx, theClaim())

		return err
	}
	prepare := func(client *Client, ctx context.Context) error {
		_, err := client.Preparation(ctx, theClaim())

		return err
	}

	for code, call := range map[string]func(*Client, context.Context) error{
		"claim-not-accepted":       claim,
		"refusal-not-accepted":     refuse,
		"preparation-not-accepted": prepare,
		"not-found":                claim,
		databaseDown:               claim,
	} {
		client := startClient(t, http.StatusConflict, `{"code":"`+code+`"}`, make(chan string, 1))
		err := call(client, t.Context())
		refusal, final := errors.AsType[worker.RefusalError](err)

		if err == nil || final == (code == databaseDown) ||
			final && refusal.Answer != code {
			t.Errorf("%s: %v", code, err)
		}
	}
}
