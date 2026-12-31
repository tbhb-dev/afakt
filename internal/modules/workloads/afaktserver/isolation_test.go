// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	workloadshttp "go.tbhb.dev/afakt/internal/httpapi/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadsafakt "go.tbhb.dev/afakt/internal/modules/workloads/afakt"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const warning = "warning: weaker isolation (Hyper-V group): the worker's account controls every " +
	"virtual machine on its computer, and in effect any file on the computer\n"

// overTCP serves the module's routes for people without a check of the caller, so
// that this runs on every system.
func overTCP(t *testing.T) (*afaktserver.Module, string) {
	t.Helper()

	log := slog.New(slog.DiscardHandler)
	module, _ := run(t, log)

	forPeople, err := workloadshttp.New(workloadshttp.Deps{Workloads: module, Log: log})
	if err != nil {
		panic(err) // nilaway doesn't see that check ends the test
	}

	mux := http.NewServeMux()
	forPeople.RegisterHTTP(mux)

	served := httptest.NewServer(mux)
	t.Cleanup(served.Close)

	return module, served.URL
}

// configOf is the configuration of a client of the server at address.
func configOf(address string) sdk.Config {
	var config sdk.Config

	config.Address = address

	return config
}

// report saves the report of a worker that has joined, whose VMs have the level.
func report(t *testing.T, module *afaktserver.Module, level string) {
	t.Helper()

	var saved workloads.Report

	saved.ID, saved.Name = join(t, module.Joins()), "stand-in"
	saved.Version, saved.Run, saved.Sequence = testVersion, 1, 1
	saved.OS, saved.Architecture, saved.IsolationLevel = "windows", amd64, level
	saved.NotReadyReason = "TakesNoLaunchesYet"

	// The wait for an answer isn't part of this, only the save before it.
	_, err := module.Reports().Report(t.Context(), saved)
	check(t, err)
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

			module, address := overTCP(t)
			create := []string{"workload", "create", "--image", image}
			before := keep(func() {})

			// The server knows the level only from a report.
			_, err := afakt(t.Context(), t, address, before, create...)
			check(t, err)

			report(t, module, test.level)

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
