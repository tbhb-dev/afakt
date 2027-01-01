// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The whole way of a model request from a computer that isn't the server's: this
// server, the built worker, supervisor and proxy, a real virtual machine, and a
// provider of the test's own. It runs on request, because it needs /dev/kvm and
// gets the two images from their registry:
//
//	bazelisk test //cmd/afakt-server-next:afakt-server-next_test --test_output=all \
//	  --test_env=AFAKT_WHOLE_WAY_TEST=1m --test_arg=-test.v \
//	  --test_filter=TestModelFromAnotherComputer
//
// The value is how long the program in the machine runs at least. A token of the
// proxy lasts 5 minutes, so 12m covers two new ones. Such a run also needs
// --test_timeout=1800.
//
// It is part of the server's one test target. In a target of its own with only the
// harness files that it needs, golangci_lint_test finds what only the other tests
// call there unused.

package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/workloadstest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
	people "go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	wholeWayEnv = "AFAKT_WHOLE_WAY_TEST"
	// The published image of Alpine, which has bash and a wget that speaks TLS.
	programImage = "ghcr.io/tbhb-dev/afakt-base-alpine@sha256:" +
		"e6bf09f51e265d5db7c722ed8e95d954c43f95e48154de6c1f8e75e522ac9033"
	// A virtual machine starts within this, with its images already there or not.
	bootLimit = 5 * time.Minute

	wholeLine = " answered data: one data: two"
	failed    = " failed "
)

// asks sends a request every second with what its harness would send, and says what
// came of each.
const asks = `export SSL_CERT_FILE="$NODE_EXTRA_CA_CERTS"
env
n=0
while true; do
  n=$((n+1))
  if out=$(wget -q -T 30 -O - --header "Authorization: Bearer $CLAUDE_CODE_OAUTH_TOKEN" \
    --header 'Content-Type: application/json' --post-data '{"model":"claude-test","stream":true}' \
    "$ANTHROPIC_BASE_URL/v1/messages?beta=true" 2>&1); then
    echo "request $n answered" $out
  else
    echo "request $n failed" $out
  fi
  sleep 1
done`

// Safety and liveness: a program in a workload on another computer gets a streamed
// answer to each request, also after the server has started again. The provider
// sees the sign-in, and the workload only its placeholder.
func TestModelFromAnotherComputer(t *testing.T) {
	t.Parallel()

	long, err := time.ParseDuration(os.Getenv(wholeWayEnv))
	if err != nil {
		t.Skip("set " + wholeWayEnv + " to how long to run, such as 1m")
	}

	server, provider, _ := newModelServer(t)
	// A worker is ready only with its server's version, and the built one has none.
	server.version = "dev"
	served, others := new(atomic.Int64), new(atomic.Int64)
	stream := streams(served, others)
	provider.instead.Store(&stream)
	startWithBothOrigins(server)
	server.profile("primary", signInOne)

	dir := workloadstest.Folder(t)
	log := startBuiltWorker(t, dir)
	workloadstest.Join(t, server.apiSocket(), filepath.Join(dir, "worker.sock"), "studio")

	run := &programRun{
		t: t, dir: dir, log: log, server: server, workload: server.createProgram(),
	}
	run.await("the first answer", bootLimit, func(said []string) bool {
		return count(said, wholeLine) > 0
	})

	started := time.Now()

	time.Sleep(long / 2)

	// The server is away for a while, and the program goes on asking.
	before := run.said()

	server.stop()
	time.Sleep(10 * time.Second)
	server.start(server.args...)

	back := len(run.said())

	run.await("three answers after the server started again", time.Minute,
		func(said []string) bool { return count(said[back:], wholeLine) >= 3 })
	time.Sleep(time.Until(started.Add(long)))

	said := run.said()
	t.Logf("in %s: %d requests answered, %d failed; before the restart %d and %d",
		time.Since(started).Round(time.Second), count(said, wholeLine), count(said, failed),
		count(before, wholeLine), count(before, failed))
	t.Logf("the provider answered %d requests", served.Load())
	checkRequests(t, said, before, back)

	if others.Load() != 0 {
		t.Errorf("the provider saw %d requests without the sign-in", others.Load())
	}

	all := run.all()
	if !strings.Contains(all, "CLAUDE_CODE_OAUTH_TOKEN=placeholder") ||
		strings.Contains(all, signInOne) || strings.Contains(all, "eyJ") {
		t.Error("the workload has more than its placeholder: ", all)
	}
}

// streams is the provider: it answers a request with the sign-in in two pieces.
func streams(served, others *atomic.Int64) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer "+signInOne {
			others.Add(1)
			writer.WriteHeader(http.StatusUnauthorized)

			return
		}

		served.Add(1)
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(writer, "data: one\n\n")
		_ = http.NewResponseController(writer).Flush()

		time.Sleep(200 * time.Millisecond)

		_, _ = io.WriteString(writer, "data: two\n\n")
	}
}

// checkRequests wants each answer whole, and no failure while the server ran. back
// is how many lines there were when it had started again.
func checkRequests(t *testing.T, said, before []string, back int) {
	t.Helper()

	for _, line := range said {
		if strings.Contains(line, failed) {
			t.Log(strings.TrimSpace(line))
		}
	}

	if count(said, wholeLine) != count(said, " answered ") {
		t.Error("an answer wasn't whole: ", said)
	}

	// A request that was under way at the restart, or began before the proxy had a
	// connection again, may fail.
	settled := said[back:]
	for len(settled) != 0 && !strings.Contains(settled[0], wholeLine) {
		settled = settled[1:]
	}

	if count(before, failed)+count(settled, failed) != 0 {
		t.Error("requests failed while the server ran: ", said)
	}
}

// count is how many lines have part.
func count(lines []string, part string) int {
	found := 0

	for _, line := range lines {
		if strings.Contains(line, part) {
			found++
		}
	}

	return found
}

// startWithBothOrigins starts a server whose worker and workload APIs are reached
// where its settings say, on ports that stay the same when it starts again.
func startWithBothOrigins(server *testServer) {
	t := server.t
	t.Helper()

	workers, supervisors := freePort(t), freePort(t)
	server.start(
		"--secrets-key-file="+server.key,
		"--worker-api-origin=https://127.0.0.1:"+workers,
		"--worker-api-address=127.0.0.1",
		"--worker-api-port="+workers,
		"--workload-api-origin=https://127.0.0.1:"+supervisors,
		"--workload-api-address=127.0.0.1",
		"--workload-api-port="+supervisors,
	)
}

// createProgram makes the workload that runs asks with the primary LLM profile.
func (s *testServer) createProgram() people.Workload {
	s.t.Helper()

	var spec people.WorkloadSpec

	spec.Type = people.WorkloadSpecTypeJob
	spec.Resources = people.WorkloadResources{Vcpus: 2, Memory: "2GiB"}
	spec.Containers = []people.WorkloadContainer{{
		Name: mainContainer, Image: programImage, Command: []string{"bash", "-c", asks},
		StdinContent: nil,
	}}
	spec.LlmProfile = new(primary)

	content, err := json.Marshal(spec)
	if err != nil {
		s.t.Fatal(err)
	}

	got := s.adminWith(http.MethodPost, workloadsPath, content)

	var created people.Workload

	err = json.Unmarshal(got.body, &created)
	if err != nil || got.status != http.StatusCreated {
		s.t.Fatalf("create the workload: %s %s", got, got.body)
	}

	return created
}

// builtPrograms puts the built programs and the hypervisor into one folder, where
// each finds the next beside itself, and returns it.
func builtPrograms(t *testing.T) string {
	t.Helper()

	folder := t.TempDir()

	root, err := os.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)

		return "" // For the nil analyzer.
	}

	defer func() { _ = root.Close() }()

	for name, variable := range map[string]string{
		"afakt-worker-next":         "AFAKT_WORKER_NEXT_TEST_BIN",
		"afakt-workload-next":       "AFAKT_WORKLOAD_NEXT_TEST_BIN",
		"afakt-workload-proxy-next": "AFAKT_WORKLOAD_PROXY_NEXT_TEST_BIN",
		"cloud-hypervisor":          "AFAKT_HYPERVISOR_TEST_BIN",
	} {
		path := testutil.Binary(t, os.Getenv(variable))
		// A copy, because a program looks beside itself, and not beside a link.
		source := os.DirFS(filepath.Dir(path))

		content, readErr := fs.ReadFile(source, filepath.Base(path))

		info, err := fs.Stat(source, filepath.Base(path))
		if err != nil || readErr != nil || info == nil {
			t.Fatal(err, readErr)

			return "" // For the nil analyzer.
		}

		err = root.WriteFile(name, content, info.Mode().Perm())
		if err != nil {
			t.Fatal(err)
		}
	}

	return folder
}

// startBuiltWorker runs the built worker in dir, and returns its log. It gets no
// --link-socket. The test's end stops it, and waits for the processes of its
// workloads.
func startBuiltWorker(t *testing.T, dir string) *serverLog {
	t.Helper()

	programs, log := builtPrograms(t), new(serverLog)
	command := new(exec.Cmd) // Not exec.Command, which the linter refuses for a variable.
	command.Path = filepath.Join(programs, "afakt-worker-next")
	command.Args = []string{
		command.Path, "--data-dir=" + dir, "--key-in-file", "--health-address=127.0.0.1:0",
	}
	command.Env = []string{"HOME=" + t.TempDir(), "PATH=/usr/bin:/bin"}
	command.Stdout, command.Stderr = log, log

	err := command.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = command.Process.Signal(syscall.SIGTERM)
		_ = command.Wait()

		awaitNoProcess(t, dir)

		if t.Failed() {
			t.Log("the worker's log: ", log)
		}
	})

	eventually(t, "the worker has its own API", func() bool {
		_, err := os.Lstat(filepath.Join(dir, "worker.sock"))

		return err == nil
	})

	return log
}

// processesUnder are the processes that run in a folder under dir, as each
// supervisor does.
func processesUnder(dir string) []int {
	var found []int

	entries, _ := os.ReadDir("/proc")
	for _, entry := range entries {
		process, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}

		at, err := os.Readlink(filepath.Join("/proc", entry.Name(), "cwd"))
		if err == nil && strings.HasPrefix(at, dir) {
			found = append(found, process)
		}
	}

	return found
}

// awaitNoProcess waits until no process runs under dir, because each supervisor
// ends its machine once its worker is gone.
func awaitNoProcess(t *testing.T, dir string) {
	t.Helper()

	deadline := time.Now().Add(time.Minute)
	for len(processesUnder(dir)) != 0 && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}

	for _, process := range processesUnder(dir) {
		t.Errorf("process %d is left", process)

		_ = syscall.Kill(process, syscall.SIGKILL)
	}
}

// programRun is what the program in the machine has said so far.
type programRun struct {
	t        *testing.T
	dir      string
	log      *serverLog
	server   *testServer
	workload people.Workload
}

// files are the contents of the worker's files whose names match.
func (r *programRun) files(match func(path string) bool) string {
	var all strings.Builder

	root, err := os.OpenRoot(r.dir)
	if err != nil {
		r.t.Fatal(err)

		return "" // For the nil analyzer.
	}

	defer func() { _ = root.Close() }()

	_ = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && match(path) {
			content, readErr := root.ReadFile(path)
			if readErr == nil {
				all.Write(content)
			}
		}

		return nil // A folder that's gone or closed has no files.
	})

	return all.String()
}

// all is the standard output of the workload, as its worker keeps it.
func (r *programRun) all() string {
	return r.files(func(path string) bool { return filepath.Base(path) == "stdout" })
}

// said are the whole lines of the requests so far.
func (r *programRun) said() []string {
	said := []string{}

	for line := range strings.Lines(r.all()) {
		if strings.HasPrefix(line, "request ") && strings.HasSuffix(line, "\n") {
			said = append(said, line)
		}
	}

	return said
}

// await waits until the program's lines satisfy done.
func (r *programRun) await(what string, limit time.Duration, done func([]string) bool) {
	r.t.Helper()

	for deadline := time.Now().Add(limit); !done(r.said()); {
		if time.Now().After(deadline) {
			view, err := json.Marshal(r.server.instance(r.workload))
			logs := r.files(func(path string) bool { return strings.HasPrefix(path, "logs/") })
			r.t.Fatalf("never: %s\ninstance: %s %v\nprogram: %s\nsupervisor: %s\nworker: %s",
				what, view, err, r.all(), logs, r.log)
		}

		time.Sleep(200 * time.Millisecond)
	}
}
