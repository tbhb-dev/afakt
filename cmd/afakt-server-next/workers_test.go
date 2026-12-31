// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder/shortfoldertest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/worker"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	standInName = "stand-in"
	listVerb    = "list"
)

// TestProgramManagesWorkers runs the built afakt-next against the server's Unix socket.
// A report over link.sock stands in for a worker, and needs no virtual machine.
func TestProgramManagesWorkers(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	dir := shortfoldertest.Data(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	_, done := startServerWithLogs(ctx, t, []string{"--data-dir=" + dir, testHealthFlag},
		defaultModules())

	defer func() {
		cancel()

		if code := <-done; code != 0 {
			t.Errorf("server exit %d", code)
		}
	}()

	socket := filepath.Join(dir, apiSocketFile)

	// The workload is there first, so that the report's answer comes at once, with it.
	workload := createPlainWorkload(t, socket)
	claimByStandIn(t, filepath.Join(dir, linkSocketFile), workload.FirstInstanceID)

	for _, step := range []struct {
		args         string
		status       int
		output, note []string
	}{
		{listVerb, 0, []string{"NAME", standInName, "true", "linux", "amd64"}, nil},
		{listVerb + " --json", 0, []string{`"schema_version":"v1"`, `"name":"stand-in"`}, nil},
		{"label stand-in network=home", 0, []string{"network=home\n"}, nil},
		{"cordon stand-in", 0, []string{"Cordoned the worker stand-in (" + fixtureWorker}, nil},
		{listVerb, 0, []string{"cordoned", "network=home"}, nil},
		{"uncordon stand-in", 0, []string{"Uncordoned the worker stand-in ("}, nil},
		{"remove stand-in --dry-run", 0, []string{
			"Workloads on the worker (1):", workload.Id, "Would not remove",
		}, nil},
		{
			"remove stand-in", 1,
			[]string{"Workloads on the worker (1):", workload.Id},
			[]string{"error: worker-has-workloads: The server still has"},
		},
		{"remove stand-in --force", 0, []string{
			"Removed the worker stand-in (", "These workloads are now lost.",
		}, nil},
		{listVerb, 0, nil, []string{"No workers."}},
		{"cordon stand-in", 1, nil, []string{"error: worker-not-found: no such worker"}},
	} {
		status, output, note := runWorker(t, socket, strings.Fields(step.args)...)
		if status != step.status || !containsAll(output, step.output) ||
			!containsAll(note, step.note) {
			t.Fatalf("worker %s: exit %d, stdout %q, stderr %q", step.args, status, output, note)
		}
	}
}

func containsAll(text string, parts []string) bool {
	for _, part := range parts {
		if !strings.Contains(text, part) {
			return false
		}
	}

	return true
}

func createPlainWorkload(t *testing.T, socket string) workloads.Workload {
	t.Helper()

	var missing workloads.Workload

	api, err := sdk.New(workloadSocket(socket))
	if err != nil {
		t.Fatal(workloadError(err))

		return missing
	}

	people, err := workloads.NewClientWithResponses(api.URL(), workloads.WithHTTPClient(api))
	if err != nil {
		t.Fatal(workloadError(err))

		return missing
	}

	var spec workloads.WorkloadSpec

	spec.Type = workloads.WorkloadSpecTypeJob
	spec.Resources = workloads.WorkloadResources{Vcpus: 2, Memory: "8GiB"}
	spec.Containers = []workloads.WorkloadContainer{{
		Name: "main", Image: "alpine@sha256:" + strings.Repeat("1", 64),
		Command: []string{"true"}, StdinContent: nil,
	}}

	created, err := people.CreateWorkloadWithResponse(t.Context(), spec)
	if err != nil || created.JSON201 == nil {
		t.Fatal(workloadError(err))

		return missing
	}

	checkWorkloadResponse(t, created.Body, created.StatusCode(), http.StatusCreated)

	return *created.JSON201
}

// claimByStandIn registers a ready worker, which the server reserves the instance for, and
// claims it, so that the server has the workload on the worker.
func claimByStandIn(t *testing.T, socket, instanceID string) {
	t.Helper()

	client, err := worker.New(workloadSocket(socket))
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	claimed, err := client.ClaimInstanceWithResponse(
		t.Context(), instanceID, offerTestInstance(t, client, instanceID),
	)
	if err != nil {
		t.Fatal(workloadError(err))

		return
	}

	checkWorkloadResponse(t, claimed.Body, claimed.StatusCode(), http.StatusOK)
}

// runWorker runs afakt-next worker with args.
func runWorker(t *testing.T, socket string, args ...string) (int, string, string) {
	t.Helper()

	path := testutil.Binary(t, os.Getenv("AFAKT_NEXT_TEST_BIN"))

	cmd := new(exec.Cmd)
	cmd.Path, cmd.Env = path, []string{}
	cmd.Args = append([]string{path, "--socket", socket, "worker"}, args...)

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err := cmd.Run()

	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}

	return cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()
}
