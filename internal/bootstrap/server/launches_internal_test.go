// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
)

// The launch that the route accepts is in Temporal's history, without the provider's
// credential, and its execution timeout cuts no limit of AgentLauncher.
func TestLaunchHistory(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	state, values := stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)
	send, stop := startSignIns(t, &logs, state, values, nil, nil, nil)

	launch := `{"worker":"beta","harness":"claude","llm_profile":"claude-code:try",` +
		`"image_digest":"sha256:` + strings.Repeat("a", 64) + `","prompt":"- Reply with READY"}`
	status, body := send("POST /api/v1/agent-launch-requests", launch)

	if status != http.StatusAccepted {
		t.Errorf("agent launch got %d %s", status, body)
	}

	requireOK(t, stop())

	// The listener has stopped, but the built-in Temporal service still holds its history.

	accepted := regexp.MustCompile(`temporal=(\S+) namespace=(\S+) launch_id=(\w+) worker=beta`)
	fields := accepted.FindStringSubmatch(logs.String())

	if len(fields) == 0 {
		t.Fatal("the accepted launch lacks Temporal coordinates")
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
	executionLimit := start.GetWorkflowExecutionTimeout().AsDuration()

	if start.GetTaskQueue().GetName() != "agents/beta" ||
		start.GetWorkflowType().GetName() != "AgentLauncher" ||
		executionLimit != time.Hour+time.Minute || start.GetRetryPolicy() != nil {
		t.Fatal("Temporal recorded different start options")
	}

	if strings.Contains(event.String()+logs.String(), routeValue) {
		t.Error("the provider credential left the gateway")
	}
}
