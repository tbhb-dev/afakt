// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package run_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/cli/afakt/agent/run"
	wire "go.tbhb.dev/afakt/sdk/go/agents"
)

const launchID = "agent_launch_01kc000000e008000000000001"

// server accepts a launch, and notes how long the command gives it.
type server struct {
	run.Server

	given time.Duration
}

func (s *server) SubmitAgentLaunch(
	ctx context.Context, _ wire.SubmitAgentLaunchJSONRequestBody, _ ...wire.RequestEditorFn,
) (*http.Response, error) {
	deadline, _ := ctx.Deadline()
	s.given = time.Until(deadline)

	response := new(http.Response)
	response.StatusCode = http.StatusAccepted
	response.Body = io.NopCloser(strings.NewReader(`{"launchID":"` + launchID + `"}`))

	return response, nil
}

// The API gives a server 55 seconds to answer a submission, so the request allows more.
func TestSubmitDeadline(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	asked := new(server)

	var request run.Request

	request.Streams = run.Streams{
		Format: "plain", Out: &out, ErrOut: &out,
		Invocation:         func() string { return "afakt-next" },
		WorkloadInvocation: func() string { return "af-next" },
	}

	err := run.Run(t.Context(), asked, request)
	if err != nil || out.String() != launchID+"\n" || asked.given <= 55*time.Second {
		t.Errorf("%v, %q, %v", err, out.String(), asked.given)
	}
}
