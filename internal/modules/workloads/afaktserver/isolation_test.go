// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"

	workerhttp "go.tbhb.dev/afakt/internal/httpapi/worker"
	workloadshttp "go.tbhb.dev/afakt/internal/httpapi/workloads"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadsafakt "go.tbhb.dev/afakt/internal/modules/workloads/afakt"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/local"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

const warning = "warning: weaker isolation (Hyper-V group): the worker's account controls every " +
	"virtual machine on its computer, and in effect any file on the computer\n"

// standInVM stands in for a worker's hypervisor. It takes no launch.
type standInVM struct{ level string }

func (standInVM) Name() string             { return "stand-in" }
func (standInVM) RunsWorkloads() bool      { return false }
func (s standInVM) IsolationLevel() string { return s.level }

// measured counts the reports that the worker has set out to send.
type measured struct {
	reports atomic.Int32
	// answered closes when the second report starts, so the first one is saved.
	answered chan struct{}
}

func (m *measured) TotalMemory() (uint64, error) {
	if m.reports.Add(1) == 2 {
		close(m.answered)
	}

	return 1 << 33, nil
}

type silentFaults struct{}

func (silentFaults) WorkerIdentity(context.Context, *slog.Logger, app.IdentityFault) {}

// lines passes on each line of a log.
type lines chan []byte

func (l lines) Write(line []byte) (int, error) {
	l <- bytes.Clone(line)

	return len(line), nil
}

// overTCP serves the module's routes over TCP, so that this runs on every system.
// Its server names the one joined worker as the caller, whose ID it also returns.
func overTCP(t *testing.T) (string, string) {
	t.Helper()

	log := slog.New(slog.DiscardHandler)
	module, _ := run(t, log, secretstest.NewWorkloadGrants(), t.TempDir(), noSignatures(), nil)
	workerID := join(t, module.Joins(), "studio")

	forPeople, err := workloadshttp.New(workloadshttp.Deps{Workloads: module, Log: log})
	if err != nil {
		panic(err) // nilaway doesn't see that check ends the test
	}

	mux := http.NewServeMux()
	workerRoutes(module, log).RegisterHTTP(mux)
	forPeople.RegisterHTTP(mux)

	logged := make(lines, 64)
	served := httpserver.New(slog.New(slog.NewJSONHandler(logged, nil)), mux, httpserver.Options{
		Addresses: []string{"127.0.0.1:0"},
		Streams:   []string{workerhttp.ReportRoute},
		Uncounted: []string{workerhttp.ReportRoute},
		Caller: func(*http.Request) (httpserver.Caller, error) {
			var caller httpserver.Caller

			caller.ID = workerID

			return caller, nil
		},
	})
	check(t, served.Start(t.Context()))

	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)

	go func() { ended <- served.Run(ctx) }()

	t.Cleanup(func() {
		cancel()
		check(t, <-ended)
	})

	return "http://" + listening(t, logged), workerID
}

// listening returns the address that a server logs once it listens.
func listening(t *testing.T, logged lines) string {
	t.Helper()

	var entry struct {
		Msg     string `json:"msg"`
		Address string `json:"address"`
	}

	for entry.Msg != "listening" {
		select {
		case line := <-logged:
			check(t, json.Unmarshal(line, &entry))
		case <-time.After(time.Minute):
			t.Fatal("the server doesn't listen")
		}
	}

	return entry.Address
}

// configOf is the configuration of a client of the server at address.
func configOf(address string) sdk.Config {
	var config sdk.Config

	config.Address = address

	return config
}

// report runs the reports of the joined worker with a stand-in VM, until the server
// has saved one.
func report(t *testing.T, address, workerID, level string) {
	t.Helper()

	client, err := worker.New(configOf(address))
	check(t, err)

	state := t.TempDir()
	computer := &measured{reports: atomic.Int32{}, answered: make(chan struct{})}
	log := slog.New(slog.DiscardHandler)
	server := workerapi.New(client, "")
	machines := local.Server{Folders: func(context.Context) (folders.Folders, error) {
		var own folders.Folders

		own.State = state

		return own, nil
	}}

	var reserve workloads.WorkerResources

	reporter := app.Reporter{
		Version: testVersion, Platform: "windows_amd64", Reserve: reserve,
		Open: func(context.Context) (*app.Identity, error) {
			return &app.Identity{Run: 1, Close: func() error { return nil }}, nil
		},
		Computer: computer, Hypervisor: standInVM{level}, Faults: silentFaults{},
		Serve: func(ctx context.Context, send func(context.Context, app.Attachment)) {
			send(ctx, app.Attachment{WorkerID: workerID, Renewed: nil, Reached: nil})
		},
		Sender: server, Folders: machines, Ends: server, Instances: server, Busy: nil,
		Gate: app.NewGate(app.Slots{}, app.FolderSlot{Folders: machines}, "windows_amd64", log),
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		defer close(done)

		reporter.Run(ctx, log)
	}()

	t.Cleanup(func() {
		cancel()
		<-done
	})

	select {
	case <-computer.answered:
	case <-time.After(time.Minute):
		t.Fatal("the server didn't answer the worker's report")
	}
}

// afakt runs one command line of the workload commands against the server.
func afakt(
	ctx context.Context, t *testing.T, address string, stderr *notify, args ...string,
) (string, error) {
	t.Helper()

	var stdout strings.Builder

	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	module, err := workloadsafakt.New(workloadsafakt.Deps{
		Client:  func() (*sdk.Client, error) { return sdk.New(configOf(address)) },
		Process: process, Output: cli.RegisterOutputFlags(root, "AFAKT_NEXT_"),
		Worker: nil, WorkerFolderVariable: "", Terminal: nil,
		ServerFlags: func() string { return "" },
	})
	if err != nil {
		panic(err)
	}

	module.RegisterCLI(root)
	root.SetArgs(args)
	root.SetOut(&stdout)
	root.SetErr(stderr)

	err = root.ExecuteContext(ctx)

	return stdout.String(), err
}

// notify keeps what a command writes to standard error, and calls then after a write.
type notify struct {
	strings.Builder

	then func()
}

func (n *notify) Write(data []byte) (int, error) {
	n.Builder.Write(data) // It never fails.
	n.then()

	return len(data), nil
}

// keep returns a notify that calls then after each write.
func keep(then func()) *notify {
	var kept notify

	kept.then = then

	return &kept
}

// Safety: a create or a run that can meet a worker with weaker isolation says so. A
// worker without one, as on Linux and macOS, makes neither print anything.
func TestWeakerIsolationStated(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ level, want string }{
		"Windows":         {workloads.HyperVGroup, warning},
		"Linux and macOS": {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			address, workerID := overTCP(t)
			create := []string{"workload", "create", "--image", image}
			before := keep(func() {})

			// The server knows the level only from a report.
			_, err := afakt(t.Context(), t, address, before, create...)
			check(t, err)

			report(t, address, workerID, test.level)

			after := keep(func() {})

			printed, err := afakt(t.Context(), t, address, after, create...)
			check(t, err)

			if before.String() != "" || after.String() != test.want ||
				!strings.HasPrefix(printed, "workload_") {
				t.Fatalf("before %q, after %q, out %q", before.String(), after.String(), printed)
			}

			// The stand-in takes no launch, so an interrupt ends the run after it speaks.
			ctx, interrupt := context.WithTimeout(t.Context(), time.Minute)
			defer interrupt()

			stderr := keep(interrupt)
			if test.want == "" {
				ctx, interrupt = context.WithTimeout(t.Context(), time.Second)
				defer interrupt()

				stderr.then = func() {}
			}

			_, err = afakt(ctx, t, address, stderr, "workload", "run", "--image", image)
			if err == nil || stderr.String() != test.want {
				t.Errorf("run: %v, stderr %q, want %q", err, stderr.String(), test.want)
			}
		})
	}
}
