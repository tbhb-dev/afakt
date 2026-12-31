// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/httpapi/admin"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders/folderstest"
)

const (
	planted       = "not-a-real-join-token"
	nameFlag      = "--name"
	yesFlag       = "--yes"
	joinVerb      = "join"
	computer      = "studio"
	workerNoun    = "worker"
	workerAddress = "https://worker-api.example.com:8443"
	workerDomain  = "prod.example.com"
)

var errBroken = errors.New("broken")

// programOfWorker stands in for a worker's program behind its real local API. It keeps the
// first server that it joins, and fails with err otherwise.
type programOfWorker struct {
	err func(text string) error

	mu     sync.Mutex
	server *workloads.WorkerServer
	calls  []string
}

func (w *programOfWorker) Server(context.Context) (workloads.WorkerServer, bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.note("server")

	if w.server == nil {
		return workloads.WorkerServer{Address: "", TrustDomain: "", WorkerID: ""}, false, nil
	}

	return *w.server, true, nil
}

func (w *programOfWorker) Join(
	_ context.Context, join workloads.JoinString, name string,
) (workloads.WorkerServer, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.note("join " + name)

	if w.err != nil {
		text, _ := join.Encode()

		return workloads.WorkerServer{}, w.err(text)
	}

	if w.server != nil {
		return workloads.WorkerServer{}, &workloads.WorkerHasServerError{Server: *w.server}
	}

	w.server = &workloads.WorkerServer{
		Address: join.Address, TrustDomain: join.TrustDomain, WorkerID: "",
	}

	return *w.server, nil
}

func (w *programOfWorker) Leave(_ context.Context, newKey bool) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.note(fmt.Sprintf("leave %t", newKey))
	w.server = nil

	return nil
}

func (w *programOfWorker) note(call string) {
	w.calls = append(w.calls, call)
}

func (w *programOfWorker) called() []string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.calls)
}

// logged is a log that a test can read while the server writes it.
type logged struct {
	guard sync.Mutex
	text  bytes.Buffer
}

func (l *logged) Write(data []byte) (int, error) {
	l.guard.Lock()
	defer l.guard.Unlock()

	count, err := l.text.Write(data)

	return count, errors.Join(err)
}

func (l *logged) String() string {
	l.guard.Lock()
	defer l.guard.Unlock()

	return l.text.String()
}

// workerRuns serves the local API of worker in a folder, as a worker's program does, and
// returns the folder and the worker's log.
func workerRuns(t *testing.T, worker admin.Worker) (string, func() string) {
	t.Helper()

	parent, err := folderstest.Absolute()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(parent) })

	folder := filepath.Join(parent, "w") // The worker's server creates it.

	log := new(logged)
	logger := slog.New(slog.NewJSONHandler(log,
		&slog.HandlerOptions{AddSource: false, Level: slog.LevelDebug, ReplaceAttr: nil}))

	handler, err := admin.NewHandler(admin.Deps{Log: logger, Worker: worker})
	if err != nil || handler == nil {
		t.Fatal(err)

		return "", nil
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	server := httpserver.New(logger, mux, httpserver.Options{
		Socket: filepath.Join(folder, workloads.WorkerSocket), Runtime: folder,
	})

	err = server.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(context.WithoutCancel(t.Context()))
	ended := make(chan error, 1)

	go func() { ended <- server.Run(ctx) }()

	t.Cleanup(func() {
		stop()

		err := <-ended
		if err != nil {
			t.Error(err)
		}
	})

	return folder, log.String
}

// typed runs one command line with stdin, for the worker in folder.
func typed(t *testing.T, folder, stdin string, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	status := run(t.Context(), cli.Process{
		Args: args, Stdin: strings.NewReader(stdin), Stdout: &stdout, Stderr: &stderr,
		LookupEnv: func(name string) (string, bool) {
			if name == workerFolderVariable {
				return folder, true
			}

			return "", false
		},
		Version: e2eVersion,
	})

	return status, stdout.String(), stderr.String()
}

func joinText(t *testing.T) string {
	t.Helper()

	text, err := workloads.JoinString{
		Address: workerAddress, TrustDomain: workerDomain,
		TrustBundle: jsontext.Value(`{"keys":[{"kty":"EC"}]}`),
		JoinToken:   workloads.NewCredentialToken(planted),
	}.Encode()
	if err != nil {
		t.Fatal(err)
	}

	return text
}

// Join, a second join that the worker refuses, and leave, through the program.
func TestWorkerJoinAndLeave(t *testing.T) {
	t.Parallel()

	worker := new(programOfWorker)
	folder, log := workerRuns(t, worker)
	text := joinText(t)
	shown := "Server:        " + workerAddress + "\nTrust domain:  " + workerDomain + "\n"
	hasServer := "error: worker-has-server: The worker has a server already, " + workerAddress +
		" of the trust domain " + workerDomain +
		", and keeps it. To join another, first run: afakt worker leave\n"

	for _, step := range []struct {
		stdin          string
		args           []string
		status         int
		stdout, stderr string
	}{
		{
			text + "\n",
			[]string{workerNoun, joinVerb, "-", yesFlag, nameFlag, computer},
			0,
			shown + "Joined " + workerDomain + " as studio.\n", "",
		},
		{
			"",
			[]string{workerNoun, joinVerb, "--token", text, yesFlag, nameFlag, computer},
			1,
			shown, hasServer,
		},
		{"", []string{workerNoun, "leave", yesFlag}, 0, "The worker left " + workerDomain +
			". Workloads that run there keep running until they end.\n", ""},
		{"", []string{workerNoun, "leave", yesFlag}, 0, "The worker has no server.\n", ""},
	} {
		status, stdout, stderr := typed(t, folder, step.stdin, step.args...)
		if status != step.status || stdout != step.stdout || stderr != step.stderr {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", step.args[1], status, stdout, stderr)
		}
	}

	want := []string{"join studio", "join studio", "server", "leave false", "server"}
	if got := worker.called(); !slices.Equal(got, want) {
		t.Errorf("the worker got %q", got)
	}

	noSecrets(t, text, log())
}

// noSecrets fails if said has the string, its payload or the token.
func noSecrets(t *testing.T, text, said string) {
	t.Helper()

	for _, secret := range []string{text, strings.TrimPrefix(text, "afakt_wt_"), planted} {
		if strings.Contains(said, secret) {
			t.Errorf("a secret is in %q", said)
		}
	}
}

// Each failure of the worker reaches the command as itself, and nothing that the command
// or the worker writes has the string or the token.
func TestWorkerJoinFailures(t *testing.T) {
	t.Parallel()

	for code, failure := range map[string]error{
		"worker-has-server":    new(workloads.WorkerHasServerError),
		"wrong-server":         workloads.ErrWorkerWrongServer,
		"worker-token-used":    &workloads.WorkerTokenUsedError{TokenID: "token_7"},
		"worker-token-ended":   workloads.ErrWorkerTokenEnded,
		"name-in-use":          workloads.ErrNameInUse,
		"keychain-unavailable": workloads.ErrWorkerKeychain,
		"server-unavailable":   workloads.ErrWorkerServerAway,
		"worker-failed":        errBroken,
	} {
		t.Run(code, func(t *testing.T) {
			t.Parallel()

			worker := new(programOfWorker)
			worker.err = func(text string) error {
				return fmt.Errorf("with %s and %s: %w", text, planted, failure)
			}
			folder, log := workerRuns(t, worker)
			text := joinText(t)
			status, stdout, stderr := typed(t, folder, text,
				workerNoun, joinVerb, "-", yesFlag, nameFlag, computer)

			if status != 1 || !strings.HasPrefix(stderr, "error: "+code+": ") {
				t.Errorf("exit %d, %q", status, stderr)
			}

			if code == "worker-token-used" && !strings.Contains(stderr, "token_7") {
				t.Errorf("no ID of the token: %q", stderr)
			}

			noSecrets(t, text, stdout+stderr+log())
		})
	}
}

// Without --yes, a command in a test has no person to ask, so the worker gets nothing.
func TestWorkerJoinNeedsAYes(t *testing.T) {
	t.Parallel()

	worker := new(programOfWorker)
	folder, _ := workerRuns(t, worker)

	var stdout, stderr strings.Builder

	status := run(t.Context(), cli.Process{
		Args:  []string{workerNoun, joinVerb, "-", nameFlag, computer},
		Stdin: strings.NewReader(joinText(t)), Stdout: &stdout, Stderr: &stderr,
		LookupEnv: func(name string) (string, bool) {
			values := map[string]string{workerFolderVariable: folder, "CI": "true"}
			value, set := values[name]

			return value, set
		},
		Version: e2eVersion,
	})

	if status != 1 || !strings.HasPrefix(stderr.String(), "error: interactive-required: ") ||
		worker.called() != nil {
		t.Errorf("exit %d, %q, %q", status, stderr.String(), worker.called())
	}
}

// A folder whose socket's path the system can't take says so.
func TestWorkerFolderTooLong(t *testing.T) {
	t.Parallel()

	// Windows wants a drive in an absolute path, which a test's own folder has.
	folder := filepath.Join(t.TempDir(), strings.Repeat("a", 200))

	status, _, stderr := typed(t, folder, "", "worker", "leave", yesFlag)
	if status != 1 || !strings.HasPrefix(stderr, "error: worker-folder-too-long: ") {
		t.Errorf("exit %d, %q", status, stderr)
	}
}
