// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// serveAgent runs a stand-in server for agent launch submission and result reads.
func serveAgent(t *testing.T) string {
	t.Helper()

	return serve(t, agentHandler())
}

func agentHandler() http.HandlerFunc {
	const (
		submitPath   = "/api/v1/agent-launch-requests"
		resultPath   = "/api/v1/agent-launches/" + e2eLaunchID + "/result"
		launchHeader = `{"launchID":"` + e2eLaunchID + `"`
	)

	var reads int

	return func(writer http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodPost && req.URL.Path == submitPath:
			writer.Header().Set("Location", resultPath)
			writeJSONResp(writer, http.StatusAccepted, json.RawMessage(launchHeader+`}`))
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
	}
}

// TestAgentEndToEnd exercises agent run and agent result over a Unix socket stand-in server.
func TestAgentEndToEnd(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	const runWord, resultWord = "run", "result"

	socket := serveAgent(t)

	mustInvoke(t, socket, e2eLaunchID+"\n", "",
		agentWord, runWord, "--harness", "claude",
		"--llm-profile", "claude-code:primary", testImageFlag, e2eDigest, "--effort", "high",
		"-p", "hello")

	code, out, errOut := invoke(t, socketOption, socket, agentWord, resultWord, e2eLaunchID)
	if code != 1 || out != "" ||
		!strings.Contains(errOut, "af-next --socket ") ||
		!strings.Contains(errOut, " agent result "+e2eLaunchID) {
		t.Errorf("running: exit %d, out %q, err %q", code, out, errOut)
	}

	mustInvoke(t, socket, "answer\n", "", agentWord, resultWord, e2eLaunchID)
}
