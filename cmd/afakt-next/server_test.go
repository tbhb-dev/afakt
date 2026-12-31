// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/shell/shelltest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder"
)

const e2eProgram = "afakt-next"

func writeProblem(writer http.ResponseWriter, status int, code, detail string) {
	writer.Header().Set("Content-Type", "application/problem+json")
	writer.WriteHeader(status)
	_, _ = io.WriteString(writer, `{"code":"`+code+`","detail":"`+detail+`"}`)
}

// invoke runs one command line of the program, as a person typed it.
func invoke(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	status := run(t.Context(), cli.Process{
		Args: args, Stdin: strings.NewReader(stdin), Stdout: &stdout, Stderr: &stderr,
		LookupEnv: func(string) (string, bool) { return "", false }, Version: e2eVersion,
		Program: e2eProgram,
	})

	return status, stdout.String(), stderr.String()
}

// pasted returns the words that a shell reads from a line that a person pastes, without
// the program's name, which has to be this program's.
func pasted(t *testing.T, line string) []string {
	t.Helper()

	out, err := shelltest.Read(t.Context(), e2eProgram, line).Output()
	if err != nil {
		t.Fatalf("a shell can't read %q: %v", line, err)
	}

	words := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if words[0] != e2eProgram {
		t.Fatalf("%q runs %q, not this program", line, words[0])
	}

	return words[1:]
}

// The start of each recommended command runs this program against the same server when a
// person pastes it. Nothing connects, so this runs on Windows too.
func TestInvocation(t *testing.T) {
	t.Parallel()

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }
	process.Program = e2eProgram

	// A shell has to get the socket as one word.
	socket := filepath.Join(t.TempDir(), "afakt it's $HOME", "server.sock")
	flags := pflag.NewFlagSet(e2eProgram, pflag.ContinueOnError)
	addFlags(flags)

	err := flags.Set(socketFlag, socket)
	if err != nil {
		t.Fatal(err)
	}

	line := invocation(process, flags)()

	words := pasted(t, line)
	if !slices.Equal(words, []string{socketOption, socket}) {
		t.Errorf("%s: a shell reads %q", line, words)
	}
}

// The answer of a finished secret create gets lost. Each command that the message
// recommends reaches the same server when a person pastes it.
func TestRecommendedCommands(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	const value = "made-up-value-for-this-test"

	standIn := new(standInServer)
	standIn.loseAnswer = true
	// A shell has to get the socket as one word.
	socket := serve(t, "afakt it's ", standIn)

	status, _, stderr := invoke(t, value, socketOption, socket,
		"secret", "create", "claude-code-oauth-token", "work")

	_, use, found := strings.Cut(strings.TrimSuffix(stderr, "\n"), "use the secret: ")
	_, rest, ran := strings.Cut(stderr, "no such secret, run ")
	again, _, ends := strings.Cut(rest, " once more.")

	if status != 1 || !found || !ran || !ends || standIn.secretCount() != 1 {
		t.Fatalf("exit %d, %q", status, stderr)
	}

	status, stdout, stderr := invoke(t, "", pasted(t, use)...)
	if status != 0 || stdout != "Profile claude-code:work is ready.\n" {
		t.Errorf("%s: exit %d, out %q, err %q", use, status, stdout, stderr)
	}

	status, _, stderr = invoke(t, value, pasted(t, again)...)
	if status != 1 || !strings.HasPrefix(stderr, "error: secret-exists: ") {
		t.Errorf("%s: exit %d, %q", again, status, stderr)
	}
}

// otherServer is a server of another version, which fails each request as answer says.
type otherServer struct {
	version string
	answer  http.HandlerFunc
}

func (s otherServer) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	if req.URL.Path == "/api/v1/system/status" {
		writeJSONResp(writer, http.StatusOK, map[string]any{
			"version": s.version, "pid": 4711, "requests": 0,
		})

		return
	}

	_, _ = io.Copy(io.Discard, req.Body)
	s.answer(writer, req)
}

const (
	oldVersion, newVersion = "v1.0.0", "v2.0.0"
	olderAdvice            = "The running afakt server (v1.0.0) is older than this afakt " +
		"(v1.2.3). Stop the server, which is process 4711, and start it again: " +
		"afakt-server-next --data-dir DIR"
	newerAdvice = "This afakt (v1.2.3) is older than the running afakt server (v2.0.0). " +
		"Update it."
	cannotRead = "The afakt server gave an answer that this afakt can't read."
)

// unknownRoute is what the new server says for a route that it doesn't have.
func unknownRoute(writer http.ResponseWriter, _ *http.Request) {
	writeProblem(writer, http.StatusNotFound, "NotFound", "no such route")
}

// unreadable is a newer server's answer, with a number where this program reads a text.
func unreadable(writer http.ResponseWriter, req *http.Request) {
	status := http.StatusOK
	if req.Method == http.MethodPost {
		status = http.StatusCreated
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = io.WriteString(writer, `{"id":5,"profiles":5,"secrets":5}`)
}

// failsWith runs one command line against server, and returns what a person reads.
func failsWith(t *testing.T, server otherServer, stdin string, args ...string) string {
	t.Helper()

	socket := serve(t, shortName, server)

	status, stdout, stderr := invoke(t, stdin,
		slices.Concat([]string{socketOption, socket}, args)...)
	if status != 1 || stdout != "" {
		t.Errorf("%s %v: exit %d, stdout %q", server.version, args, status, stdout)
	}

	return stderr
}

// A failed command says both versions and what to do, if the versions differ.
func TestOtherServerVersion(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	const unknown = "error: not-found: no such route. " + olderAdvice

	view := []string{workloadWord, "view", e2eWorkloadID}
	create := []string{workloadWord, createWord, "--image", e2eImage}
	profile := []string{"llm", "profile", createWord, "claude-code", "primary", "--secret", "work"}
	secret := []string{"secret", createWord, "github-token", "work"}
	old := otherServer{oldVersion, unknownRoute}
	updated := otherServer{newVersion, unreadable}
	notRead := "error: version-mismatch: " + cannotRead + " " + newerAdvice

	for _, test := range []struct {
		server otherServer
		args   []string
		want   string
	}{
		{old, view, unknown},
		{old, create, unknown},
		{old, profile, unknown},
		{old, secret, unknown},
		{
			otherServer{oldVersion, http.NotFound},
			view,
			"error: version-mismatch: the afakt server gave an answer with status 404 that " +
				"this client can't read. " + olderAdvice,
		},
		{updated, view, notRead},
		{updated, create, notRead},
		{updated, profile, notRead},
		{updated, secret, notRead},
		{otherServer{e2eVersion, unknownRoute}, view, "error: not-found: no such route"},
		{otherServer{e2eVersion, unreadable}, view, "error: server-answer: " + cannotRead},
	} {
		stderr := failsWith(t, test.server, "", test.args...)
		if stderr != test.want+"\n" {
			t.Errorf("%s %v: %q, want %q", test.server.version, test.args, stderr, test.want)
		}
	}
}

// accepted answers a dry run, and leaves every other request to then.
func accepted(then http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Query().Has("dryRun") {
			writeJSONResp(writer, http.StatusOK, map[string]any{"tool": ""})

			return
		}

		then(writer, req)
	}
}

// The command that goes on from an unread answer stays at the end.
func TestOtherVersionOfSecretCreate(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	stderr := failsWith(t, otherServer{newVersion, accepted(unreadable)}, "value",
		"secret", "create", "github-token", "work")

	want := "error: unknown-result: " + newerAdvice + " The server's answer can't be read, " +
		"so it may have the value, as the secret work."

	// A shell may need the path of the socket's folder quoted.
	folder := filepath.Join(shortfolder.Parent(os.TempDir(), shortName), shortName)
	stderr = strings.Replace(stderr, socketOption+" '", socketOption+" ", 1)

	start := "use the secret: " + e2eProgram + " " + socketOption + " " + folder
	end := " workload create --image IMAGE --github-token work\n"

	if !strings.HasPrefix(stderr, want) || !strings.Contains(stderr, start) ||
		!strings.HasSuffix(stderr, end) {
		t.Errorf("secret create: %q", stderr)
	}
}

// JSON output stays JSON.
func TestOtherVersionInJSON(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	stderr := failsWith(t, otherServer{oldVersion, unknownRoute}, "",
		"--json", workloadWord, "view", e2eWorkloadID)

	if !strings.Contains(stderr, `"code":"not-found"`) || !strings.Contains(stderr, olderAdvice) {
		t.Errorf("JSON: %q", stderr)
	}
}

// A version mismatch on workload run preserves afakt's exit status 125.
func TestOtherVersionWorkloadRun(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	socket := serve(t, shortName, otherServer{oldVersion, unknownRoute})

	status, stdout, stderr := invoke(t, "",
		socketOption, socket, workloadWord, "run", "--image", e2eImage, "--", "agent")
	want := "error: not-found: no such route. " + olderAdvice + "\n"

	if status != 125 || stdout != "" || stderr != want {
		t.Errorf("exit %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

// TestWorkloadRunEndToEnd exercises workload run over a Unix socket stand-in server.
func TestWorkloadRunEndToEnd(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	standIn := new(standInServer)
	socket := serve(
		t,
		shortName,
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

	status, stdout, stderr := invoke(t, "",
		socketOption, socket, workloadWord, "run", "--image", e2eImage, "--", "/bin/agent")
	if status != 7 || stdout != "hello world\n" || stderr != "note\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}
