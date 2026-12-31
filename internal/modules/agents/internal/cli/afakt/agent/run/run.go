// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package run queues a run of an agent that nobody steers. It sends the request that
// starts the agent once.
package run

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/platform/cli"
	wire "go.tbhb.dev/afakt/sdk/go/agents"
)

const (
	// submitLimit is the deadline of the request that starts a launch. The API gives the
	// server up to 50 seconds for its work and 55 for the whole answer.
	submitLimit = 65 * time.Second

	idPrefix   = "agent_launch"
	location   = "/api/v1/agent-launches/"
	resultPath = "/result"
)

// Server is what the command asks the server. The client of the API group agents has it.
type Server interface {
	SubmitAgentLaunch(
		ctx context.Context, body wire.SubmitAgentLaunchJSONRequestBody,
		editors ...wire.RequestEditorFn,
	) (*http.Response, error)
}

// Streams is where and how the command writes.
type Streams struct {
	Format      string // Of the output.
	Out, ErrOut io.Writer
	// Invocation is the start of a command line that reaches the same server.
	Invocation func() string
}

// Request is one new launch.
type Request struct {
	Launch  wire.AgentLaunchRequest
	Streams Streams
}

// Run starts the launch once, and then prints its ID.
func Run(ctx context.Context, server Server, request Request) error {
	launch, err := submit(ctx, server, request)
	if err != nil {
		return err
	}

	err = printID(request.Streams, launch)
	if err != nil {
		return fmt.Errorf("write the ID of the launch %s: %w", launch, err)
	}

	return nil
}

func printID(streams Streams, launch string) error {
	if streams.Format == cli.ModeJSON {
		return errors.Join(cli.WriteJSON(streams.Out, map[string]any{
			"schema_version": "v1", "launch": wire.AgentLaunchAccepted{LaunchID: launch},
		}))
	}

	_, err := fmt.Fprintln(streams.Out, launch)

	return errors.Join(err)
}
