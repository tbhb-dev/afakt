// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
)

const routeValue = "made-up-value-5e02"

// caller sends a body to a method and a path over one network and address, and returns
// the status and the answer.
func caller(t *testing.T, network, address string) func(target, sent string) (int, string) {
	t.Helper()

	var (
		dialer    net.Dialer
		transport http.Transport
	)

	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, address)
	}
	t.Cleanup(transport.CloseIdleConnections)

	return func(target, sent string) (int, string) {
		t.Helper()

		method, path, _ := strings.Cut(target, " ")
		req, err := http.NewRequestWithContext(
			t.Context(), method, "http://localhost"+path, strings.NewReader(sent),
		)
		requireOK(t, err)

		resp, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)

			return 0, ""
		}

		defer func() { _ = resp.Body.Close() }()

		body, err := io.ReadAll(resp.Body)
		requireOK(t, err)

		return resp.StatusCode, string(body)
	}
}

// serveAPI runs the API without its services until the test ends, and returns the TCP
// address. The socket can be empty.
func serveAPI(t *testing.T, log *slog.Logger, addresses <-chan string, socket string) string {
	t.Helper()

	cfg := listenerConfig("127.0.0.1", socket)
	ctx, stop := context.WithCancel(context.WithoutCancel(t.Context()))
	done := make(chan error, 1)

	api, err := newAPI(cfg, serverfiles.New(nil))
	requireOK(t, err)

	api.Webhook = webhook.Handler(ctx, log, nil)

	go func() { done <- api.Serve(ctx, log) }()

	t.Cleanup(func() {
		stop()
		requireOK(t, <-done)
	})

	var tcp string

	for range 1 + min(len(socket), 1) {
		select {
		case address := <-addresses:
			if address != socket {
				tcp = address
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no listeners")
		}
	}

	return tcp
}

// The launch that the route accepts is in Temporal's history, without the provider's
// credential, and its execution timeout cuts no limit of AgentLauncher.
func TestLaunchHistory(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	state, values := stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)
	send, stop := startSignIns(t, &logs, state, values, nil, noProvider())

	launch := `{"worker":"beta","harness":"claude","llm_profile":"claude-code:try",` +
		`"image_digest":"sha256:` + strings.Repeat("a", 64) + `","prompt":"- Reply with READY"}`
	status, body := send("POST /api/v1/agent-launch-requests", launch)

	requireOK(t, stop())

	// The server has stopped, but Temporal still holds its history.

	accepted := regexp.MustCompile(`temporal=(\S+) namespace=(\S+) launch_id=(\w+) worker=beta`)
	fields := accepted.FindStringSubmatch(logs.String())

	if status != http.StatusAccepted || len(fields) == 0 {
		t.Fatal("no accepted launch with Temporal coordinates:", status, body)
	}

	var opts client.Options

	opts.HostPort, opts.Namespace = fields[1], fields[2]

	conn, err := client.DialContext(t.Context(), opts)
	if err != nil {
		t.Fatal(err)

		return
	}

	defer conn.Close()

	events := conn.GetWorkflowHistory(t.Context(), "agent-launch/"+fields[3], "", false, 0)
	if !events.HasNext() {
		t.Fatal("the accepted workflow has no history")
	}

	event, err := events.Next()
	requireOK(t, err)

	start := event.GetWorkflowExecutionStartedEventAttributes()
	if start.GetTaskQueue().GetName() != "agents/beta" ||
		start.GetWorkflowType().GetName() != "AgentLauncher" || start.GetRetryPolicy() != nil ||
		!hasDefaultLimit(start.GetWorkflowExecutionTimeout().AsDuration(),
			string(start.GetInput().GetPayloads()[0].GetData())) {
		t.Fatal("Temporal recorded different start options")
	}

	if strings.Contains(event.String()+logs.String(), routeValue) {
		t.Error("the provider credential left the gateway")
	}
}

// hasDefaultLimit says whether a launch started with the 1800 seconds of a request that
// named no time limit, and with a workflow that lasts an hour and 2 minutes longer.
func hasDefaultLimit(timeout time.Duration, input string) bool {
	return timeout == time.Hour+32*time.Minute &&
		strings.Contains(input, `"time_limit_seconds":1800`)
}
