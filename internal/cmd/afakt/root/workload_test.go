// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	exampleID       = "example"
	createCommand   = "create"
	localFlag       = "--local"
	guestCompletion = "__complete"
)

type localWorkloads struct {
	id    string
	image string
	repo  string
	args  []string
	input bool
	err   error

	profile string
}

func (local *localWorkloads) Create(
	_ context.Context, opts workload.LocalOptions, command []string, stderr io.Writer,
) (string, error) {
	local.id, local.image, local.repo, local.args = exampleID, opts.Image, opts.Repository, command
	local.profile = opts.LLMProfile

	if opts.Repository != "" {
		_, _ = fmt.Fprintln(stderr, "copying")
	}

	return local.id, nil
}

func (local *localWorkloads) Run(
	_ context.Context, opts workload.LocalOptions, command []string, _ bool, _, _ io.Writer,
) (int, error) {
	local.id, local.image, local.args = exampleID, opts.Image, command
	local.profile = opts.LLMProfile

	return 0, local.err
}

func (local *localWorkloads) Exec(
	_ context.Context, id string, args []string, stdin io.Reader, stdout, stderr io.Writer,
) (int, error) {
	local.id, local.args, local.input = id, args, stdin != nil

	_, _ = fmt.Fprintln(stdout, "output")
	_, _ = fmt.Fprintln(stderr, "diagnostic")

	return 7, nil
}

func (local *localWorkloads) Shell(
	context.Context,
	string,
	string,
	*os.File,
	io.Writer,
	io.Writer,
) (int, error) {
	return 3, nil
}

func (local *localWorkloads) Delete(_ context.Context, id string) error {
	local.id = id

	return nil
}

func (local *localWorkloads) List(context.Context) ([]workload.Local, error) {
	return []workload.Local{}, nil
}

func (local *localWorkloads) View(_ context.Context, id string) (workload.LocalView, error) {
	local.id = id

	var view workload.LocalView

	return view, local.err
}

type localWorkloadCase struct {
	args, command          []string
	id, output, diagnostic string
	image, repo            string //exhaustruct:optional
	code                   int
}

func TestLocalWorkloads(t *testing.T) {
	t.Parallel()

	for _, test := range []localWorkloadCase{
		{
			args:       []string{createCommand},
			command:    nil,
			id:         "",
			output:     "",
			diagnostic: "error: usage: --local is required; server workloads are not available yet\n",
			code:       1,
		},
		{
			args:       []string{createCommand, localFlag},
			command:    nil,
			id:         exampleID,
			output:     exampleID + "\n",
			diagnostic: "",
			code:       0,
		},
		{
			args:       []string{"exec", localFlag, exampleID, "--", "uname", "-a", guestCompletion},
			command:    []string{"uname", "-a", guestCompletion},
			id:         exampleID,
			code:       7,
			output:     "output\n",
			diagnostic: "diagnostic\n",
		},
		{
			args:       []string{"exec", "-i", localFlag, exampleID, "--", "cat"},
			command:    []string{"cat"},
			id:         exampleID,
			code:       7,
			output:     "output\n",
			diagnostic: "diagnostic\n",
		},
		{
			args:       []string{"run", "--rm", localFlag, "--", "pwd"},
			command:    []string{"pwd"},
			id:         exampleID,
			output:     "",
			diagnostic: "",
			code:       0,
		},
		{
			args:       []string{"delete", localFlag, exampleID},
			command:    nil,
			id:         exampleID,
			output:     "",
			diagnostic: "",
			code:       0,
		},
	} {
		t.Run(strings.Join(test.args, " "), func(t *testing.T) {
			t.Parallel()

			test.check(t)
		})
	}
}

func TestCreateCommand(t *testing.T) {
	t.Parallel()

	for _, test := range []localWorkloadCase{
		{
			args:       []string{createCommand, localFlag, "--", "make", "-j", guestCompletion},
			command:    []string{"make", "-j", guestCompletion},
			id:         exampleID,
			output:     exampleID + "\n",
			diagnostic: "",
			code:       0,
		},
		{
			args:       []string{createCommand, localFlag, "--image", "debian:stable", "--", "apt", "--version"},
			command:    []string{"apt", "--version"},
			id:         exampleID,
			image:      "debian:stable",
			output:     exampleID + "\n",
			diagnostic: "",
			code:       0,
		},
		{
			args:       []string{createCommand, localFlag, "--image", "   "},
			command:    nil,
			id:         "",
			output:     "",
			diagnostic: "error: usage: --image needs a value\n",
			code:       1,
		},
		{
			args:       []string{createCommand, localFlag, "alpine"},
			command:    nil,
			id:         "",
			output:     "",
			diagnostic: "error: usage: put -- before the command\n",
			code:       1,
		},
		{
			args:       []string{"run", localFlag},
			command:    nil,
			id:         "",
			output:     "",
			diagnostic: "error: usage: give a command, and put -- before it\n",
			code:       125,
		},
	} {
		t.Run(strings.Join(test.args, " "), func(t *testing.T) {
			t.Parallel()

			test.check(t)
		})
	}
}

func TestCreateRepoCommand(t *testing.T) {
	t.Parallel()

	const (
		repoFlag = "--repo"
		cmdErr   = "error: usage: --repo can't be used with a command after --; " +
			"leave out the command and use exec or shell\n"
	)

	for _, test := range []localWorkloadCase{
		{
			[]string{createCommand, localFlag, repoFlag, "."},
			nil, exampleID, exampleID + "\n", "copying\n", "", ".", 0,
		},
		{
			[]string{createCommand, localFlag, repoFlag, "   "},
			nil, "", "", "error: usage: --repo needs a path\n", "", "", 1,
		},
		{
			[]string{createCommand, localFlag, repoFlag, ".", "--", "ls"},
			nil, "", "", cmdErr, "", "", 1,
		},
	} {
		test.check(t)
	}
}

func (test localWorkloadCase) check(t *testing.T) {
	t.Helper()

	var local localWorkloads

	var stdout, stderr strings.Builder

	var deps factory.Factory

	deps.LocalWorkloads, deps.Stdout, deps.Stderr = &local, &stdout, &stderr

	args := append([]string{"workload"}, test.args...)
	code := root.Execute(t.Context(), root.NewCmdRoot(deps), args)

	if code != test.code || local.id != test.id {
		t.Fatalf("status %d, ID %q", code, local.id)
	}

	if !slices.Equal(local.args, test.command) || local.image != test.image ||
		local.repo != test.repo || local.input != slices.Contains(test.args, "-i") {
		t.Fatalf(
			"args %v, image %q, repo %q, input %t",
			local.args,
			local.image,
			local.repo,
			local.input,
		)
	}

	if stdout.String() != test.output || stderr.String() != test.diagnostic {
		t.Fatalf("stdout %q, stderr %q", stdout.String(), stderr.String())
	}
}

func TestShellHelp(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder

	var deps factory.Factory

	deps.Stdout, deps.Stderr = &stdout, &stderr

	args := []string{"workload", "shell", help}
	code := root.Execute(t.Context(), root.NewCmdRoot(deps), args)

	for _, want := range []string{"afakt workload shell --local ID", "the shell's exit status"} {
		if code != 0 || !strings.Contains(stdout.String(), want) {
			t.Fatalf("status %d, help lacks %q: %s", code, want, stdout.String())
		}
	}
}
