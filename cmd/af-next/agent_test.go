// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// serveAgent runs a stand-in server for agent launch submission and result reads.
func serveAgent(t *testing.T) string {
	t.Helper()

	const (
		submitPath   = "/api/v1/agent-launch-requests"
		resultPath   = "/api/v1/agent-launches/" + e2eLaunchID + "/result"
		launchHeader = `{"launchID":"` + e2eLaunchID + `"`
		accepted     = launchHeader + `,"agentID":"` + e2eAgentID + `"}`
	)

	var reads int

	return serve(t, http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodPost && req.URL.Path == submitPath:
			writer.Header().Set("Location", resultPath)
			writeJSONResp(writer, http.StatusAccepted, json.RawMessage(accepted))
		case req.Method == http.MethodGet && req.URL.Path == resultPath:
			reads++
			if reads == 1 {
				writeJSONResp(writer, http.StatusAccepted,
					json.RawMessage(launchHeader+`,"outcome":"Running"}`))

				return
			}

			writeJSONResp(writer, http.StatusOK, json.RawMessage(
				launchHeader+`,"worker":"worker_01kc000000e008000000000003",`+
					`"workloadID":"`+e2eWorkloadID+`","outcome":"Succeeded","reason":"",`+
					`"exitCode":0,"stdout":"answer\n","stderr":""}`,
			))
		default:
			http.Error(writer, "unexpected request", http.StatusNotFound)
		}
	}))
}

// TestAgentEndToEnd exercises agent run and agent result over a Unix socket stand-in server.
func TestAgentEndToEnd(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	const agentWord, runWord, resultWord = "agent", "run", "result"

	socket := serveAgent(t)
	ask := []string{
		agentWord, runWord, "--harness", "claude", "--llm-profile", "claude-code:primary",
		imageOption, e2eDigest, "--effort", "high", "-p", "hello",
	}

	mustInvoke(t, socket, e2eLaunchID+"\n", "", ask...)

	asJSON := []string{socketOption, socket, "--" + cli.ModeJSON}

	status, answer, said := invoke(t, append(asJSON, ask...)...)
	if status != 0 || !strings.Contains(answer, `"agentID":"`+e2eAgentID+`"`) ||
		!strings.Contains(answer, `"launchID":"`+e2eLaunchID+`"`) {
		t.Errorf("run with JSON: exit %d, out %q, err %q", status, answer, said)
	}

	code, out, errOut := invoke(t, socketOption, socket, agentWord, resultWord, e2eLaunchID)
	if code != 1 || out != "" ||
		!strings.Contains(errOut, "af-next --socket ") ||
		!strings.Contains(errOut, " agent result "+e2eLaunchID) {
		t.Errorf("running: exit %d, out %q, err %q", code, out, errOut)
	}

	mustInvoke(t, socket, "answer\n", "", agentWord, resultWord, e2eLaunchID)
}
