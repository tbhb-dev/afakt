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
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

const (
	e2eSecretsPath  = "/api/v1/secrets"
	e2eProfilesPath = "/api/v1/models/llm-profiles"
	e2eWorkloadID   = "workload_01j00000000000000000000001"
	e2eStartID      = "workload_start_01j00000000000000000000001"
	e2eStateKey     = "state"
	e2eTimestamp    = "2026-12-30T00:00:00Z"
	e2eImage        = "example.test/agent@sha256:" +
		"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

// started runs one command line in this process, without an environment.
func started(t *testing.T, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	status := run(t.Context(), cli.Process{
		Args: args, Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
		LookupEnv: func(string) (string, bool) { return "", false }, Version: "v1.2.3",
	})

	return status, stdout.String(), stderr.String()
}

func TestStart(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		args           string
		status         int
		stdout, stderr string
	}{
		{"--version", 0, "v1.2.3\n", ""},
		{"version", 0, "v1.2.3\n", ""},
		{"version --json", 0, `{"schema_version":"v1","version":"v1.2.3"}` + "\n", ""},
		{"--wrong", 1, "", "error: usage: unknown flag: --wrong\n"},
		{"wrong", 1, "", `error: usage: unknown command "wrong" for "afakt"` + "\n"},
	} {
		status, stdout, stderr := started(t, strings.Fields(test.args)...)
		if status != test.status || stdout != test.stdout || stderr != test.stderr {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", test.args, status, stdout, stderr)
		}
	}
}

// The socket has no default, and comes from the flag before the variable.
func TestSocket(t *testing.T) {
	t.Parallel()

	const relative, absolute, refused = "server.sock", "/run/server.sock", "socket-not-absolute"

	for _, test := range []struct{ flag, variable, code string }{
		{"", "", "socket-required"},
		{relative, "", refused},
		{"", relative, refused},
		{relative, absolute, refused},
		{absolute, relative, ""},
		{"", absolute, ""},
	} {
		var process cli.Process

		process.LookupEnv = func(key string) (string, bool) {
			return test.variable, key == "AFAKT_SOCKET" && test.variable != ""
		}

		flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
		addFlags(flags)

		if test.flag != "" {
			err := flags.Set("socket", test.flag)
			if err != nil {
				t.Fatal(err)
			}
		}

		_, err := connections(process, flags)()
		if code, _ := cli.ErrorCode(err); code != test.code || (err != nil) != (test.code != "") {
			t.Errorf("--socket %q and %q: %v", test.flag, test.variable, err)
		}
	}
}

// shortFolder returns a folder for a Unix socket. Bazel's test folder can be too long for one.
func shortFolder() (string, error) { return os.MkdirTemp("/tmp", "afakt") }

// A request can hold a secret, so it goes only to a process of the same user.
func TestSameUser(t *testing.T) {
	t.Parallel()

	folder, err := shortFolder()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", filepath.Join(folder, "s"))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = listener.Close() })

	at := &net.UnixAddr{Name: listener.Addr().String(), Net: "unix"}

	conn, err := net.DialUnix(at.Net, nil, at)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = conn.Close() })

	err = sameUser(conn)
	if err != nil {
		t.Errorf("refused a socket of the same user: %v", err)
	}
}

type recordedRequest struct {
	method string
	path   string
	body   string
}

type standInServer struct {
	mu          sync.Mutex
	requests    []recordedRequest
	secrets     []map[string]any
	profiles    []map[string]any
	workload    map[string]any
	start       map[string]any
	stdoutReads int
	stderrReads int
}

func (s *standInServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	bodyBytes, _ := io.ReadAll(r.Body)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.requests = append(s.requests, recordedRequest{
		method: r.Method, path: r.URL.Path, body: string(bodyBytes),
	})

	if s.handleMeta(w, r, bodyBytes) {
		return
	}

	if s.handleWorkload(w, r, bodyBytes) {
		return
	}

	http.Error(w, "unexpected request: "+r.Method+" "+r.URL.Path, http.StatusNotFound)
}

func (s *standInServer) handleMeta(w http.ResponseWriter, r *http.Request, body []byte) bool {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == e2eSecretsPath:
		s.createSecret(w, body)
	case r.Method == http.MethodGet && r.URL.Path == e2eSecretsPath:
		writeJSONResp(w, http.StatusOK, map[string]any{"secrets": s.secrets})
	case r.Method == http.MethodGet && r.URL.Path == e2eProfilesPath:
		writeJSONResp(w, http.StatusOK, map[string]any{"profiles": s.profiles})
	case r.Method == http.MethodPost && r.URL.Path == e2eProfilesPath:
		s.createProfile(w, body)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, e2eProfilesPath+"/"):
		writeJSONResp(w, http.StatusOK, s.profiles[0])
	default:
		return false
	}

	return true
}

func (s *standInServer) createSecret(w http.ResponseWriter, body []byte) {
	var req map[string]any

	_ = json.Unmarshal(body, &req)
	id := "secret_01j000000000000000000000" + strconv.Itoa(len(s.secrets)+1)
	rec := map[string]any{
		"id": id, "name": req["name"], "type": req["type"], e2eStateKey: "Ready",
		"expiry": "None", "revision": 1, "version": 1, "createdAt": e2eTimestamp,
	}

	s.secrets = append(s.secrets, rec)
	writeJSONResp(w, http.StatusCreated, rec)
}

func (s *standInServer) createProfile(w http.ResponseWriter, body []byte) {
	var req map[string]any

	_ = json.Unmarshal(body, &req)
	provider, _ := req["provider"].(string)
	name, _ := req["name"].(string)
	secretID, _ := req["secretID"].(string)
	secretName := ""

	for _, sec := range s.secrets {
		if sec["id"] == secretID {
			secretName, _ = sec["name"].(string)
		}
	}

	prof := map[string]any{
		"id": "llm_profile_01j0000000000000000000001", "provider": provider, "name": name,
		"ref": provider + ":" + name, "secretID": secretID, "secretName": secretName,
		"revision": 1, e2eStateKey: "Ready",
		"createdAt": e2eTimestamp, "updatedAt": e2eTimestamp,
	}

	s.profiles = append(s.profiles, prof)
	writeJSONResp(w, http.StatusCreated, prof)
}

func (s *standInServer) handleWorkload(w http.ResponseWriter, r *http.Request, body []byte) bool {
	workloadPath := "/api/v1/workloads/" + e2eWorkloadID
	startPath := workloadPath + "/starts/" + e2eStartID

	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/workloads":
		s.createWorkload(w, body)
	case r.Method == http.MethodGet && r.URL.Path == workloadPath:
		writeJSONResp(w, http.StatusOK, s.workload)
	case r.Method == http.MethodGet && r.URL.Path == startPath:
		writeJSONResp(w, http.StatusOK, s.start)
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/output/Stdout"):
		s.serveStdout(w, r.URL.Query().Get("offset"))
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/output/Stderr"):
		s.serveStderr(w, r.URL.Query().Get("offset"))
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/stop"):
		s.start[e2eStateKey] = "Ended"
		s.workload[e2eStateKey] = "Terminated"
		writeJSONResp(w, http.StatusOK, s.start)
	default:
		return false
	}

	return true
}

func (s *standInServer) createWorkload(w http.ResponseWriter, body []byte) {
	var spec map[string]any

	_ = json.Unmarshal(body, &spec)
	s.workload = map[string]any{
		"id": e2eWorkloadID, "firstStartID": e2eStartID, "spec": spec, e2eStateKey: "Running",
	}
	s.start = map[string]any{
		"id": e2eStartID, "workloadID": e2eWorkloadID, "createdAt": e2eTimestamp,
		"command": []string{"/bin/agent", "--hello"}, "exclusive": false,
		e2eStateKey: "Claimed", "stdout": "Open", "stderr": "Open", "outputMissing": false,
	}

	writeJSONResp(w, http.StatusCreated, s.workload)
}

func (s *standInServer) serveStdout(w http.ResponseWriter, offset string) {
	s.stdoutReads++

	switch offset {
	case "0":
		writeChunk(w, "hello ", 6, "Open")
	case "6":
		writeChunk(w, "world\n", 12, "Complete")
	default:
		writeChunk(w, "", 12, "Complete")
	}
}

func (s *standInServer) serveStderr(w http.ResponseWriter, offset string) {
	s.stderrReads++

	if offset == "0" {
		writeChunk(w, "note\n", 5, "Complete")
	} else {
		writeChunk(w, "", 5, "Complete")
	}
}

func writeJSONResp(w http.ResponseWriter, status int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeChunk(w http.ResponseWriter, body string, end int64, state string) {
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Afakt-Output-End", strconv.FormatInt(end, 10))
	w.Header().Set("Afakt-Output-State", state)
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, body)
}

type e2eRunner struct {
	t      *testing.T
	socket string
	output strings.Builder
	args   []string
}

func (e *e2eRunner) run(stdin string, args ...string) (int, string, string) {
	e.t.Helper()
	e.args = append(e.args, args...)

	var stdout, stderr strings.Builder

	code := run(e.t.Context(), cli.Process{
		Args:      append([]string{"--socket", e.socket}, args...),
		Stdin:     strings.NewReader(stdin),
		Stdout:    &stdout,
		Stderr:    &stderr,
		LookupEnv: func(string) (string, bool) { return "", false },
		Version:   "v1.2.3",
	})

	e.output.WriteString(stdout.String())
	e.output.WriteString(stderr.String())

	return code, stdout.String(), stderr.String()
}

func (e *e2eRunner) mustRun(wantOut, wantErr, stdin string, args ...string) string {
	e.t.Helper()

	code, stdout, stderr := e.run(stdin, args...)
	if code != 0 || stdout != wantOut || stderr != wantErr {
		e.t.Fatalf("%v: exit %d, out %q, err %q", args, code, stdout, stderr)
	}

	return stdout
}

func startStandIn(t *testing.T) (*standInServer, string) {
	t.Helper()

	folder, err := shortFolder()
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

	standIn := new(standInServer)
	srv := new(http.Server)
	srv.Handler = standIn
	srv.ReadHeaderTimeout = 5 * time.Second

	go func() { _ = srv.Serve(listener) }()

	t.Cleanup(func() { _ = srv.Close() })

	return standIn, socketPath
}

func assertNoLeak(t *testing.T, standIn *standInServer, runner *e2eRunner, values ...string) {
	t.Helper()

	standIn.mu.Lock()
	defer standIn.mu.Unlock()

	if standIn.stdoutReads < 2 {
		t.Errorf("expected stdout to be read in at least 2 parts, got %d", standIn.stdoutReads)
	}

	for _, value := range values {
		hits := 0

		for _, req := range standIn.requests {
			if !strings.Contains(req.body, value) {
				continue
			}

			hits++

			if req.method != http.MethodPost || req.path != e2eSecretsPath {
				t.Errorf("value leaked in %s %s", req.method, req.path)
			}
		}

		if hits != 1 {
			t.Errorf("expected value in exactly 1 request body, got %d", hits)
		}

		if strings.Contains(runner.output.String(), value) {
			t.Errorf("value leaked in command output/stderr")
		}

		if strings.Contains(strings.Join(runner.args, " "), value) {
			t.Errorf("value leaked in command arguments")
		}
	}
}

// TestEndToEnd exercises secret create, llm profile create, and workload create/view/logs/stop
// against a stand-in server on a Unix socket and verifies that secret values only appear in
// the single secret-create request body.
func TestEndToEnd(t *testing.T) {
	t.Parallel()

	standIn, socketPath := startStandIn(t)
	runner := &e2eRunner{t: t, socket: socketPath, output: strings.Builder{}, args: nil}

	firstVal := strings.Join([]string{"gh", "test-only-value-9876"}, "_")
	secondVal := strings.Join([]string{"cc", "test-only-value-5432"}, "_")

	runner.mustRun("work\n", "", firstVal+"\n", "secret", "create", "github-token", "work")
	runner.mustRun("primary-claude\n", "", secondVal+"\n",
		"secret", "create", "claude-code-oauth-token", "primary-claude")
	runner.mustRun("Profile claude-code:primary is ready.\n", "", "",
		"llm", "profile", "create", "claude-code", "primary", "--secret", "primary-claude")
	runner.mustRun(e2eWorkloadID+"\n", "", "",
		"workload", "create",
		"--image", e2eImage,
		"--llm-profile", "claude-code:primary",
		"--github-token", "work",
		"--", "/bin/agent", "--hello")

	code, viewOut, viewErr := runner.run("", "workload", "view", "--json", e2eWorkloadID)
	if code != 0 ||
		!strings.Contains(viewOut, `"schema_version":"v1"`) ||
		!strings.Contains(viewOut, `"llmProfile":"claude-code:primary"`) {
		t.Fatalf("workload view: exit %d, out %q, err %q", code, viewOut, viewErr)
	}

	runner.mustRun("hello world\n", "note\n", "", "workload", "logs", e2eWorkloadID)
	runner.mustRun(e2eWorkloadID+" (Ended)\n", "", "", "workload", "stop", e2eWorkloadID)

	assertNoLeak(t, standIn, runner, firstVal, secondVal)
}
