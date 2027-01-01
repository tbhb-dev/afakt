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
	"go.tbhb.dev/afakt/internal/platform/cli/shellword"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/callerstest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
	clitest "go.tbhb.dev/afakt/internal/platform/testutil/cli"
)

const (
	e2eStorePath    = "/api/v1/secrets"
	e2eProfilesPath = "/api/v1/models/llm-profiles"
	e2eStateKey     = "state"
	e2eCreatedAtKey = "createdAt"
	e2eTimestamp    = "2026-12-30T00:00:00Z"
	e2eVersion      = "v1.2.3"
	e2eVersionLine  = e2eVersion + "\n"
	versionWord     = "version"
	createWord      = "create"
	versionFlag     = "--" + versionWord
	socketOption    = "--" + serverclient.SocketFlag
	broken          = "broken"
	shortName       = "afakt"
)

// started runs one command line in this process, without an environment.
func started(t *testing.T, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	status := run(t.Context(), cli.Process{
		Args: args, Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
		LookupEnv: func(string) (string, bool) { return "", false }, Version: e2eVersion,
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
		{versionFlag, 0, e2eVersionLine, ""},
		{versionWord, 0, e2eVersionLine, ""},
		{"version --json", 0, `{"schema_version":"v1","version":"v1.2.3"}` + "\n", ""},
		{"--wrong", 1, "", "error: usage: unknown flag: --wrong\n"},
		{"wrong", 1, "", `error: usage: unknown command "wrong" for "afakt"` + "\n"},
		{"workload list", 1, "", `error: usage: unknown command "workload" for "afakt"` + "\n"},
		{"agent run", 1, "", `error: usage: unknown command "agent" for "afakt"` + "\n"},
	} {
		status, stdout, stderr := started(t, strings.Fields(test.args)...)
		if status != test.status || stdout != test.stdout || stderr != test.stderr {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", test.args, status, stdout, stderr)
		}
	}
}

// Each command of the program has a name from the vocabulary of go-cli-007.
func TestCommandNames(t *testing.T) {
	t.Parallel()

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	root, output := newRoot(process)

	var with shared

	with.process, with.output = process, output

	err := build(root, with)
	if err != nil {
		t.Fatal(err)
	}

	clitest.CheckTree(t, root)
}

// The variables of this program start with AFAKT_NEXT_, those of the present afakt
// change nothing, and no variable changes what a version query prints.
func TestVariables(t *testing.T) {
	t.Parallel()

	const (
		output      = "AFAKT_NEXT_OUTPUT"
		socket      = "AFAKT_NEXT_SOCKET"
		versionJSON = `{"schema_version":"v1","version":"v1.2.3"}` + "\n"
		listed      = "worker list"
	)

	for _, test := range []struct {
		env    map[string]string
		args   string
		status int
		stdout string
		stderr string // The start of it.
	}{
		{map[string]string{output: broken}, versionFlag, 0, e2eVersionLine, ""},
		{map[string]string{output: broken}, versionWord, 0, e2eVersionLine, ""},
		{map[string]string{output: broken}, "version --json", 0, versionJSON, ""},
		{map[string]string{socket: "relative"}, versionFlag, 0, e2eVersionLine, ""},
		{map[string]string{output: "json"}, versionWord, 0, e2eVersionLine, ""},
		{map[string]string{output: "json"}, versionFlag, 0, e2eVersionLine, ""},
		{map[string]string{"CLAUDECODE": "1"}, versionWord, 0, e2eVersionLine, ""},
		{map[string]string{"AI_AGENT": "1"}, versionFlag, 0, e2eVersionLine, ""},
		{map[string]string{output: broken}, "version --format=yaml", 1, "", "error: usage: --format: "},
		{map[string]string{output: broken}, listed, 1, "", "error: usage: " + output + ": "},
		{
			map[string]string{"AFAKT_OUTPUT": broken, "AFAKT_SOCKET": "/present.sock"},
			listed, 1, "", "error: socket-required: ",
		},
	} {
		var stdout, stderr strings.Builder

		status := run(t.Context(), cli.Process{
			Args: strings.Fields(test.args), Stdin: strings.NewReader(""),
			Stdout: &stdout, Stderr: &stderr, Version: e2eVersion,
			LookupEnv: func(key string) (string, bool) {
				value, set := test.env[key]

				return value, set
			},
		})
		if status != test.status || stdout.String() != test.stdout ||
			!strings.HasPrefix(stderr.String(), test.stderr) ||
			(test.stderr == "") != (stderr.Len() == 0) {
			t.Errorf("%v %s: exit %d, stdout %q, stderr %q",
				test.env, test.args, status, &stdout, &stderr)
		}
	}
}

// skipWhileCallersAreRefused skips a test whose command calls the server. On Windows, the
// client can't name the user at the other end of a socket yet, so it sends nothing.
func skipWhileCallersAreRefused(t *testing.T) {
	t.Helper()

	if !callerstest.Named {
		t.Skip("tbhb-dev/afakt#2500: the client refuses every server on Windows")
	}
}

// A command that a hint names reaches the same server, so it has the --socket that the
// person gave. The variable reaches it without one.
func TestHintsHaveTheSocket(t *testing.T) {
	t.Parallel()

	// The server drops each request without an answer.
	drop := func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }
	socketPath := serve(t, shortName, http.HandlerFunc(drop))
	word := shellword.Quote(socketPath) // Windows can need it quoted.
	create := strings.Fields("worker token create")

	for _, test := range []struct {
		args     []string
		variable string
		hint     string
	}{
		{
			append([]string{socketOption, socketPath}, create...), "",
			shortName + " " + socketOption + " " + word + " worker token list",
		},
		{
			append(slices.Clone(create), socketOption+"="+socketPath), "",
			shortName + " " + socketOption + " " + word + " worker token list",
		},
		{create, socketPath, shortName + " worker token list"},
	} {
		var stdout, stderr strings.Builder

		status := run(t.Context(), cli.Process{
			Args: test.args, Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
			Version: e2eVersion, LookupEnv: func(key string) (string, bool) {
				if key != "AFAKT_NEXT_SOCKET" || test.variable == "" {
					return "", false
				}

				return test.variable, true
			},
		})
		if status != 1 || !strings.HasSuffix(stderr.String(), "run: "+test.hint+"\n") {
			t.Errorf("%q: exit %d, stderr %q", test.args, status, &stderr)
		}
	}
}

type recordedRequest struct {
	method string
	path   string
	body   string
}

type standInServer struct {
	mu         sync.Mutex
	requests   []recordedRequest
	secrets    []map[string]any
	profiles   []map[string]any
	loseAnswer bool // It saves the next secret, and drops the connection without an answer.
}

func (s *standInServer) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	bodyBytes, _ := io.ReadAll(req.Body)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.requests = append(s.requests, recordedRequest{
		method: req.Method, path: req.URL.Path, body: string(bodyBytes),
	})

	if s.handleMeta(writer, req, bodyBytes) {
		return
	}

	http.Error(writer, "unexpected request: "+req.Method+" "+req.URL.Path, http.StatusNotFound)
}

func (s *standInServer) secretCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.secrets)
}

func (s *standInServer) handleMeta(
	writer http.ResponseWriter, req *http.Request, body []byte,
) bool {
	if req.URL.Path == e2eStorePath {
		s.handleSecretRoute(writer, req, body)

		return true
	}

	if req.URL.Path == e2eProfilesPath || strings.HasPrefix(req.URL.Path, e2eProfilesPath+"/") {
		s.handleProfileRoute(writer, req.Method, req.URL.Path, body)

		return true
	}

	return false
}

func (s *standInServer) handleSecretRoute(
	writer http.ResponseWriter, req *http.Request, body []byte,
) {
	if req.Method == http.MethodPost {
		s.createSecret(writer, body, req.URL.Query().Has("dryRun"))

		return
	}

	writeJSONResp(writer, http.StatusOK, map[string]any{"secrets": s.secrets})
}

func (s *standInServer) handleProfileRoute(
	writer http.ResponseWriter, method, path string, body []byte,
) {
	switch {
	case method == http.MethodPost:
		s.createProfile(writer, body)
	case strings.HasPrefix(path, e2eProfilesPath+"/"):
		writeJSONResp(writer, http.StatusOK, s.profiles[0])
	default:
		writeJSONResp(writer, http.StatusOK, map[string]any{"profiles": s.profiles})
	}
}

func (s *standInServer) createSecret(writer http.ResponseWriter, body []byte, dryRun bool) {
	var payload map[string]any

	_ = json.Unmarshal(body, &payload)

	for _, saved := range s.secrets {
		if saved["name"] == payload["name"] {
			writeProblem(writer, http.StatusConflict, "SecretExists", "the name is taken")

			return
		}
	}

	if dryRun {
		writeJSONResp(writer, http.StatusOK, map[string]any{"tool": ""})

		return
	}

	id := "secret_01j000000000000000000000" + strconv.Itoa(len(s.secrets)+1)
	rec := map[string]any{
		"id": id, "name": payload["name"], "type": payload["type"], e2eStateKey: "Ready",
		"expiry": "None", "revision": 1, "version": 1, e2eCreatedAtKey: e2eTimestamp,
	}

	s.secrets = append(s.secrets, rec)

	if s.loseAnswer {
		s.loseAnswer = false

		panic(http.ErrAbortHandler)
	}

	writeJSONResp(writer, http.StatusCreated, rec)
}

func (s *standInServer) createProfile(writer http.ResponseWriter, body []byte) {
	var payload map[string]any

	_ = json.Unmarshal(body, &payload)
	provider, _ := payload["provider"].(string)
	name, _ := payload["name"].(string)
	secretID, _ := payload["secretID"].(string)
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
		e2eCreatedAtKey: e2eTimestamp, "updatedAt": e2eTimestamp,
	}

	s.profiles = append(s.profiles, prof)
	writeJSONResp(writer, http.StatusCreated, prof)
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
		Args:      append([]string{socketOption, e.socket}, args...),
		Stdin:     strings.NewReader(stdin),
		Stdout:    &stdout,
		Stderr:    &stderr,
		LookupEnv: func(string) (string, bool) { return "", false },
		Version:   e2eVersion,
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

	standIn := new(standInServer)

	return standIn, serve(t, shortName, standIn)
}

// serve runs handler on a Unix socket in a new folder, whose name starts with prefix.
func serve(t *testing.T, prefix string, handler http.Handler) string {
	t.Helper()

	folder, err := testutil.ShortFolder(prefix)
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

func assertNoLeak(t *testing.T, standIn *standInServer, runner *e2eRunner, values ...string) {
	t.Helper()

	standIn.mu.Lock()
	defer standIn.mu.Unlock()

	for _, value := range values {
		assertValueOnce(t, standIn.requests, runner, value)
	}
}

func assertValueOnce(t *testing.T, requests []recordedRequest, runner *e2eRunner, value string) {
	t.Helper()

	hits := 0

	for _, req := range requests {
		if !strings.Contains(req.body, value) {
			continue
		}

		hits++

		if req.method != http.MethodPost || req.path != e2eStorePath {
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

// TestEndToEnd exercises secret create and llm profile create against a stand-in server on
// a Unix socket and verifies that secret values only appear in the single secret-create
// request body.
func TestEndToEnd(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	standIn, socketPath := startStandIn(t)
	runner := &e2eRunner{t: t, socket: socketPath, output: strings.Builder{}, args: nil}

	firstVal := strings.Join([]string{"gh", "test-only-value-9876"}, "_")
	secondVal := strings.Join([]string{"cc", "test-only-value-5432"}, "_")

	runner.mustRun("work\n", "", firstVal+"\n", "secret", "create", "github-token", "work")
	runner.mustRun("primary-claude\n", "", secondVal+"\n",
		"secret", "create", "claude-code-oauth-token", "primary-claude")
	runner.mustRun("Profile claude-code:primary is ready.\n", "", "",
		"llm", "profile", "create", "claude-code", "primary", "--secret", "primary-claude")

	assertNoLeak(t, standIn, runner, firstVal, secondVal)
}

func TestCreateNextSignIn(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	const pasted = "afakt_af_example_string_to_paste"

	socket := serve(
		t,
		"auth",
		http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.Method != http.MethodPost || request.URL.Path != "/api/v1/auth/tokens" {
				t.Errorf("unexpected request %s %s", request.Method, request.URL.Path)
			}

			writer.Header().Set("Content-Type", "application/json")
			writer.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(writer, `{"id":"af_token_01mb7mge0qe4eb9yd34x0xpyg3",`+
				`"expiresAt":"2027-01-01T12:05:00Z","token":"`+pasted+`"}`)
		}),
	)

	var stdout, stderr strings.Builder

	status := run(t.Context(), cli.Process{
		Args:  []string{socketOption, socket, "auth", "token", "create", "--format=human"},
		Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr, Version: e2eVersion,
		LookupEnv: func(string) (string, bool) { return "", false }, Program: "afakt-next",
	})
	if status != 0 || stderr.Len() != 0 ||
		!strings.Contains(stdout.String(), "Run af-next auth login ") ||
		!strings.HasSuffix(stdout.String(), "\n"+pasted+"\n") {
		t.Errorf("exit %d, stdout %q, stderr %q", status, stdout.String(), stderr.String())
	}
}
