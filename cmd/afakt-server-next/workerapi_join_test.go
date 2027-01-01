// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// What a person sees of joins: the command, the running worker's own API, and the
// server, all as they're wired.

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/workloadstest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
	"go.tbhb.dev/afakt/sdk/go/workers"
	people "go.tbhb.dev/afakt/sdk/go/workloads"
)

// The codes of the two refusals that say much the same.
const (
	hasServer = "worker-has-server"
	tokenUsed = "worker-token-used"
)

// joinByCommand runs afakt-next worker join for a worker, with the string on its
// standard input, and returns the exit status and what it wrote to standard error.
func joinByCommand(t *testing.T, member *workerProgram, pasted, name string) (int, string) {
	t.Helper()

	path := testutil.Binary(t, os.Getenv("AFAKT_NEXT_TEST_BIN"))

	command := new(exec.Cmd)
	command.Path, command.Env = path, []string{"SystemRoot=" + os.Getenv("SystemRoot")}
	command.Args = []string{
		path, "worker", "join", "-", "--yes", "--data-dir", member.dir, "--name", name,
	}

	var stderr bytes.Buffer

	command.Stdin, command.Stderr = strings.NewReader(pasted), &stderr

	err := command.Run()

	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}

	return command.ProcessState.ExitCode(), stderr.String()
}

// usedToken is the ID of the worker token that a worker has used.
func (s *testServer) usedToken(workerID string) string {
	s.t.Helper()

	transport := workloadstest.OwnUser(s.t, s.apiSocket())

	client, err := workers.NewClientWithResponses(
		transport.URL(),
		workers.WithHTTPClient(transport),
	)
	if err != nil || client == nil {
		s.t.Fatal(err)

		return ""
	}

	got, err := client.ListWorkerTokensWithResponse(s.t.Context())
	if err != nil || got == nil || got.JSON200 == nil {
		s.t.Fatal("list the worker tokens: ", err)

		return ""
	}

	for _, token := range got.JSON200.Tokens {
		if token.UsedBy != nil && *token.UsedBy == workerID {
			return token.Id
		}
	}

	s.t.Fatalf("no token of %s: %s", workerID, got.Body)

	return ""
}

// wantRefused joins by the command, and wants it to fail with this code and detail,
// and not with the other code.
func wantRefused(
	t *testing.T, member *workerProgram, pasted, name, code, detail, other string,
) {
	t.Helper()

	status, said := joinByCommand(t, member, pasted, name)
	if status == 0 || !strings.Contains(said, code) || !strings.Contains(said, detail) ||
		strings.Contains(said, other) {
		t.Errorf("want %s with %s: %d %s", code, detail, status, said)
	}
}

// A person who joins a worker twice, or with a token that another worker has used,
// hears which of the two it was.
func TestWorkerAPIJoinRefusalsOfAProgram(t *testing.T) {
	t.Parallel()

	server := startReachable(t)
	first, second := server.workerProgram(), server.workerProgram()
	pasted := workloadstest.Token(t, server.apiSocket())

	status, said := joinByCommand(t, first, pasted, "studio")
	joined := first.joinedServer()

	if status != 0 || joined == nil || joined.WorkerID == nil {
		t.Fatalf("join: %d %s", status, said)

		return
	}

	// A new token doesn't help a worker that has a server.
	wantRefused(t, first, workloadstest.Token(t, server.apiSocket()), "studio",
		hasServer, joined.Address, tokenUsed)
	wantRefused(t, second, pasted, "laptop",
		tokenUsed, server.usedToken(*joined.WorkerID), hasServer)
}

// Never: a worker that takes workloads and can't run them, because its hypervisor is
// missing. It joins and reports, and gets no workload.
func TestWorkerAPIWithoutAHypervisor(t *testing.T) {
	t.Parallel()

	server := startReachable(t)
	member := server.noHypervisorProgram()
	workerID := member.join()
	member.ready()

	workload := server.createWorkload()
	// A new start of the program sends a report, at which a ready worker would get
	// the workload.
	member.stop()
	member.start()
	member.ready()

	if got := server.instance(workload); got.State != people.WorkloadInstanceStateWaiting {
		t.Errorf("the instance is %s", got.State)
	}

	got := server.admin("GET", workersPath+"/"+workerID)
	if !strings.Contains(string(got.body), `"reason":"TakesNoLaunchesYet"`) {
		t.Errorf("the worker: %s %s", got, got.body)
	}
}
