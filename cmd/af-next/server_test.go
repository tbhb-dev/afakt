// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverclient"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/callerstest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

const (
	e2eWorkloadID   = "workload_01j00000000000000000000001"
	e2eInstanceID   = "workload_instance_01j00000000000000000000001"
	e2eLaunchID     = "agent_launch_01kc000000e008000000000001"
	e2eStateKey     = "state"
	e2eCreatedAtKey = "createdAt"
	e2eTimestamp    = "2026-12-30T00:00:00Z"
	e2eVersion      = "v1.2.3"
	versionKey      = "version"
	workloadWord    = "workload"
	runWord         = "run"
	socketOption    = "--" + serverclient.SocketFlag
	shortName       = "af"
	e2eDigest       = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	e2eImage        = "example.test/agent@" + e2eDigest

	oldVersion, newVersion = "v1.0.0", "v2.0.0"
	olderAdvice            = "The running afakt server (v1.0.0) is older than this afakt " +
		"(v1.2.3). Stop the server, which is process 4711, and start it again: " +
		"afakt-server-next --data-dir DIR"
	newerAdvice = "This afakt (v1.2.3) is older than the running afakt server (v2.0.0). " +
		"Update it."
	cannotRead = "The afakt server gave an answer that this afakt can't read."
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

type recordedRequest struct {
	method string
	path   string
}

type standInServer struct {
	mu          sync.Mutex
	requests    []recordedRequest
	workload    map[string]any
	instance    map[string]any
	stdoutReads int
}

func (s *standInServer) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	bodyBytes, _ := io.ReadAll(req.Body)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.requests = append(s.requests, recordedRequest{method: req.Method, path: req.URL.Path})

	if s.handleRecord(writer, req.Method, req.URL.Path, bodyBytes) ||
		s.handleAction(writer, req) {
		return
	}

	http.Error(writer, "unexpected request: "+req.Method+" "+req.URL.Path, http.StatusNotFound)
}

func (s *standInServer) handleRecord(
	writer http.ResponseWriter, method, path string, body []byte,
) bool {
	workloadPath := "/api/v1/workloads/" + e2eWorkloadID
	instancePath := workloadPath + "/instances/" + e2eInstanceID

	switch {
	case method == http.MethodPost && path == "/api/v1/workloads":
		s.createWorkload(writer, body)
	case method == http.MethodGet && path == "/api/v1/workloads":
		writeJSONResp(writer, http.StatusOK, map[string]any{
			"total": 1, "workloads": []map[string]any{{
				"id": e2eWorkloadID, "image": e2eImage, "phase": "Active",
				e2eCreatedAtKey: e2eTimestamp,
			}},
		})
	case method == http.MethodGet && path == workloadPath:
		writeJSONResp(writer, http.StatusOK, s.workload)
	case method == http.MethodGet && path == instancePath:
		writeJSONResp(writer, http.StatusOK, s.instance)
	default:
		return false
	}

	return true
}

func (s *standInServer) handleAction(writer http.ResponseWriter, req *http.Request) bool {
	switch {
	case req.Method == http.MethodGet && strings.HasSuffix(req.URL.Path, "/output/Stdout"):
		s.serveStdout(writer, req.URL.Query().Get("offset"))
	case req.Method == http.MethodGet && strings.HasSuffix(req.URL.Path, "/output/Stderr"):
		s.serveStderr(writer, req.URL.Query().Get("offset"))
	case req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/stop"):
		s.instance[e2eStateKey] = "Ended"
		s.workload[e2eStateKey] = "Terminated"
		writeJSONResp(writer, http.StatusOK, s.instance)
	default:
		return false
	}

	return true
}

func (s *standInServer) reads() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.stdoutReads
}

func (s *standInServer) createWorkload(writer http.ResponseWriter, body []byte) {
	var spec map[string]any

	_ = json.Unmarshal(body, &spec)
	s.workload = map[string]any{
		"id": e2eWorkloadID, "firstInstanceID": e2eInstanceID, "spec": spec, e2eStateKey: "Running",
	}
	s.instance = map[string]any{
		"id": e2eInstanceID, "workloadID": e2eWorkloadID, e2eCreatedAtKey: e2eTimestamp,
		"command": []string{"/bin/agent", "--hello"}, "exclusive": false,
		e2eStateKey: "Claimed", "stdout": "Open", "stderr": "Open", "outputMissing": false,
	}

	writeJSONResp(writer, http.StatusCreated, s.workload)
}

func (s *standInServer) serveStdout(writer http.ResponseWriter, offset string) {
	s.stdoutReads++

	switch offset {
	case "0":
		writeChunk(writer, "hello ", 6, "Open")
	case "6":
		writeChunk(writer, "world\n", 12, "Complete")
	default:
		writeChunk(writer, "", 12, "Complete")
	}
}

func (s *standInServer) serveStderr(writer http.ResponseWriter, offset string) {
	if offset == "0" {
		writeChunk(writer, "note\n", 5, "Complete")
	} else {
		writeChunk(writer, "", 5, "Complete")
	}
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

func writeChunk(writer http.ResponseWriter, body string, end int64, state string) {
	writer.Header().Set("Content-Type", "application/octet-stream")
	writer.Header().Set("Afakt-Output-End", strconv.FormatInt(end, 10))
	writer.Header().Set("Afakt-Output-State", state)
	writer.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(writer, body)
}

func startStandIn(t *testing.T) (*standInServer, string) {
	t.Helper()

	standIn := new(standInServer)

	return standIn, serve(t, standIn)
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

type otherServer struct {
	version string
	answer  http.HandlerFunc
}

func (s otherServer) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	if req.URL.Path == "/api/v1/system/status" {
		writeJSONResp(writer, http.StatusOK, map[string]any{
			versionKey: s.version, "pid": 4711, "requests": 0,
		})

		return
	}

	_, _ = io.Copy(io.Discard, req.Body)
	s.answer(writer, req)
}

func unknownRoute(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "application/problem+json")
	writer.WriteHeader(http.StatusNotFound)
	_, _ = io.WriteString(writer, `{"code":"NotFound","detail":"no such route"}`)
}

func unreadable(writer http.ResponseWriter, req *http.Request) {
	status := http.StatusOK
	if req.Method == http.MethodPost {
		status = http.StatusCreated
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = io.WriteString(writer, `{"id":5}`)
}

func mustInvoke(t *testing.T, socket, wantOut, wantErr string, args ...string) {
	t.Helper()

	code, stdout, stderr := invoke(t, append([]string{socketOption, socket}, args...)...)
	if code != 0 || stdout != wantOut || stderr != wantErr {
		t.Fatalf("%v: exit %d, out %q, err %q", args, code, stdout, stderr)
	}
}

// TestWorkloadEndToEnd exercises workload create/list/view/logs/stop over a Unix socket.
func TestWorkloadEndToEnd(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	standIn, socket := startStandIn(t)

	mustInvoke(t, socket, e2eWorkloadID+"\n", "",
		workloadWord, "create", "--image", e2eImage,
		"--llm-profile", "claude-code:primary", "--github-token", "work", "--", "/bin/agent")

	code, listOut, listErr := invoke(t, socketOption, socket, workloadWord, "list", "--plain")
	if code != 0 || !strings.Contains(listOut, e2eWorkloadID) || listErr != "" {
		t.Fatalf("list: exit %d, out %q, err %q", code, listOut, listErr)
	}

	code, viewOut, viewErr := invoke(t, socketOption, socket,
		workloadWord, "view", "--json", e2eWorkloadID)
	if code != 0 || !strings.Contains(viewOut, `"llmProfile":"claude-code:primary"`) ||
		viewErr != "" {
		t.Fatalf("view: exit %d, out %q, err %q", code, viewOut, viewErr)
	}

	mustInvoke(t, socket, "hello world\n", "note\n", workloadWord, "logs", e2eWorkloadID)

	if standIn.reads() < 2 {
		t.Fatalf("expected stdout in at least 2 reads, got %d", standIn.reads())
	}

	mustInvoke(t, socket, e2eWorkloadID+" (Ended)\n", "", workloadWord, "stop", e2eWorkloadID)
}

// TestWorkloadRunEndToEnd exercises workload run over a Unix socket stand-in server.
func TestWorkloadRunEndToEnd(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	standIn := new(standInServer)
	socket := serve(
		t,
		http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
			if req.Method == http.MethodGet &&
				req.URL.Path == "/api/v1/workloads/"+e2eWorkloadID+"/instances/"+e2eInstanceID {
				writeJSONResp(writer, http.StatusOK, map[string]any{
					"id": e2eInstanceID, "workloadID": e2eWorkloadID, e2eCreatedAtKey: e2eTimestamp,
					"command": []string{"/bin/agent"}, "exclusive": false, e2eStateKey: "Ended",
					"outcome": "Failed", "exitCode": 7, "stdout": "Complete", "stderr": "Complete",
					"outputMissing": false,
				})

				return
			}

			standIn.ServeHTTP(writer, req)
		}),
	)

	status, stdout, stderr := invoke(t,
		socketOption, socket, workloadWord, runWord, "--image", e2eImage, "--", "/bin/agent")
	if status != 7 || stdout != "hello world\n" || stderr != "note\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

// A failed workload command says both versions and what to do if the versions differ.
func TestOtherServerVersion(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	const unknown = "error: not-found: no such route. " + olderAdvice

	view := []string{workloadWord, "view", e2eWorkloadID}
	create := []string{workloadWord, "create", "--image", e2eImage}
	notRead := "error: version-mismatch: " + cannotRead + " " + newerAdvice

	for _, test := range []struct {
		server otherServer
		args   []string
		want   string
	}{
		{otherServer{oldVersion, unknownRoute}, view, unknown},
		{otherServer{oldVersion, unknownRoute}, create, unknown},
		{otherServer{newVersion, unreadable}, view, notRead},
		{otherServer{newVersion, unreadable}, create, notRead},
		{otherServer{e2eVersion, unknownRoute}, view, "error: not-found: no such route"},
	} {
		socket := serve(t, test.server)
		status, stdout, stderr := invoke(t,
			slices.Concat([]string{socketOption, socket}, test.args)...)

		if status != 1 || stdout != "" || stderr != test.want+"\n" {
			t.Errorf("%s %v: exit %d, stdout %q, stderr %q",
				test.server.version, test.args, status, stdout, stderr)
		}
	}
}

// A version mismatch on workload run preserves af's exit status 125.
func TestOtherVersionWorkloadRun(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	socket := serve(t, otherServer{oldVersion, unknownRoute})

	status, stdout, stderr := invoke(t,
		socketOption, socket, workloadWord, runWord, "--image", e2eImage, "--", "agent")
	want := "error: not-found: no such route. " + olderAdvice + "\n"

	if status != 125 || stdout != "" || stderr != want {
		t.Errorf("exit %d, stdout %q, stderr %q", status, stdout, stderr)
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

	const agentWord, resultWord = "agent", "result"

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
