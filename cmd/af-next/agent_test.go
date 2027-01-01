// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverclient"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/callerstest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

const (
	socketOption = "--" + serverclient.SocketFlag
	shortName    = "af"
)

// skipWhileCallersAreRefused skips a test whose command calls the server. On Windows, the
// client can't name the user at the other end of a socket yet, so it sends nothing.
func skipWhileCallersAreRefused(t *testing.T) {
	t.Helper()

	if !callerstest.Named {
		t.Skip("tbhb-dev/afakt#2500: the client refuses every server on Windows")
	}
}

func invoke(t *testing.T, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	status := run(t.Context(), cli.Process{
		Args: args, Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
		LookupEnv: func(string) (string, bool) { return "", false }, Version: e2eVersion,
		Program: "af-next",
	})

	return status, stdout.String(), stderr.String()
}

func writeJSONResp(writer http.ResponseWriter, status int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)

		return
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = writer.Write(data)
}

// serve runs handler on a Unix socket in a new folder.
func serve(t *testing.T, handler http.Handler) string {
	t.Helper()

	folder, err := testutil.ShortFolder(shortName)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	socketPath := filepath.Join(folder, "server.sock")

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socketPath)
	if err != nil {
		panic(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	srv := new(http.Server)
	srv.Handler = handler
	srv.ReadHeaderTimeout = 5 * time.Second

	go func() { _ = srv.Serve(listener) }()

	t.Cleanup(func() { _ = srv.Close() })

	return socketPath
}

func mustInvoke(t *testing.T, socket, wantOut, wantErr string, args ...string) {
	t.Helper()

	code, stdout, stderr := invoke(t, append([]string{socketOption, socket}, args...)...)
	if code != 0 || stdout != wantOut || stderr != wantErr {
		t.Fatalf("%v: exit %d, out %q, err %q", args, code, stdout, stderr)
	}
}

// serveAgent runs a stand-in server for agent launch submission and result reads.
func serveAgent(t *testing.T) string {
	t.Helper()

	const (
		submitPath   = "/api/v1/agent-launch-requests"
		resultPath   = "/api/v1/agent-launches/" + e2eLaunchID + "/result"
		launchHeader = `{"launchID":"` + e2eLaunchID + `"`
	)

	var reads int

	return serve(t, http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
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
	}))
}

// TestAgentEndToEnd exercises agent run and agent result over a Unix socket stand-in server.
func TestAgentEndToEnd(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	const agentWord, runWord, resultWord = "agent", "run", "result"

	socket := serveAgent(t)

	mustInvoke(t, socket, e2eLaunchID+"\n", "",
		agentWord, runWord, "--harness", "claude",
		"--llm-profile", "claude-code:primary", "--image", e2eDigest, "--effort", "high",
		"-p", "hello")

	code, out, errOut := invoke(t, socketOption, socket, agentWord, resultWord, e2eLaunchID)
	if code != 1 || out != "" ||
		!strings.Contains(errOut, "af-next --socket ") ||
		!strings.Contains(errOut, " agent result "+e2eLaunchID) {
		t.Errorf("running: exit %d, out %q, err %q", code, out, errOut)
	}

	mustInvoke(t, socket, "answer\n", "", agentWord, resultWord, e2eLaunchID)
}
