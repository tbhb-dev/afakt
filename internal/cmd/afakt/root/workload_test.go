// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	exampleID       = "example"
	workloadCommand = "workload"
	createCommand   = "create"
	runCommand      = "run"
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

	profile      string
	allowPrivate []netip.AddrPort
	listed       []workload.Local
	viewed       map[string]workload.LocalView
}

func (local *localWorkloads) Create(
	_ context.Context, opts workload.LocalOptions, command []string, stderr io.Writer,
) (string, error) {
	local.id, local.image, local.repo, local.args = exampleID, opts.Image, opts.Repository, command
	local.profile, local.allowPrivate = opts.LLMProfile, opts.AllowPrivate

	if opts.Repository != "" {
		_, _ = fmt.Fprintln(stderr, "copying")
	}

	return local.id, nil
}

func (local *localWorkloads) Run(
	_ context.Context, opts workload.LocalRun, stdin io.Reader, _, _ io.Writer,
) (int, error) {
	local.id, local.image, local.args = exampleID, opts.Options.Image, opts.Command
	local.profile, local.allowPrivate = opts.Options.LLMProfile, opts.Options.AllowPrivate
	local.input = stdin != nil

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
	return local.listed, nil
}

func (local *localWorkloads) View(_ context.Context, id string) (workload.LocalView, error) {
	local.id = id

	return local.viewed[id], local.err
}

func TestWorkloadProfileOutput(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	rapid.Check(t, func(trial *rapid.T) {
		const secret = "private-command-argument"

		profile := rapid.StringMatching(`claude-code:[a-z][a-z0-9-]{44,62}`).
			Draw(trial, "long name")
		saved, escaped := profile, profile

		if rapid.Bool().Draw(trial, "terminal controls") {
			saved, escaped = profile+"\n\t\x1b\u202e", profile+`\n\t\x1b\u202e`
		}

		local := profileWorkloads(trial, saved, secret)
		server := &profiles{err: cmdutil.NewCodeError("profile-not-found", "profile deleted")}
		run := func(args ...string) string {
			var out, diag strings.Builder

			var deps factory.Factory

			deps.LocalWorkloads, deps.Server = local, server
			deps.Stdout, deps.Stderr, deps.LookupEnv = &out, &diag, lookup(nil)

			code := root.Execute(ctx, root.NewCmdRoot(deps), args)
			if code != 0 || diag.Len() != 0 || len(server.asked) != 0 ||
				strings.Contains(
					out.String(),
					secret,
				) || strings.ContainsAny(out.String(), "\x1b\u202e") {
				trial.Fatalf("%v: status %d, stdout %q, stderr %q, server requests %v",
					args, code, out.String(), diag.String(), server.asked)
			}

			return out.String()
		}

		cmd, plainFlag, jsonFlag := workloadCommand, "--plain", "--json"

		envelope := readProfileOutput(trial, run(cmd, "list", localFlag, jsonFlag))
		checkProfileTable(trial, local.listed, run(cmd, "list", localFlag, plainFlag), escaped)

		quiet := run(workloadCommand, "list", localFlag, "-q")
		if quiet != local.listed[0].ID+"\n"+local.listed[1].ID+"\n" ||
			len(envelope.Workloads) != len(local.listed) {
			trial.Fatalf("quiet %q, list JSON %v", quiet, envelope)
		}

		for index, item := range local.listed {
			checkProfileJSON(trial, envelope.Workloads[index], item)

			plain := run(workloadCommand, "view", localFlag, plainFlag, item.ID)
			detail := readProfileOutput(
				trial,
				run(workloadCommand, "view", localFlag, jsonFlag, item.ID),
			).Workload
			checkProfileDetail(trial, item, plain, escaped, detail)
		}
	})
}

func profileWorkloads(trial *rapid.T, profile, secret string) *localWorkloads {
	local := new(localWorkloads)

	local.listed, local.viewed = make([]workload.Local, 2), make(map[string]workload.LocalView)
	local.listed[0].ID, local.listed[1].ID = "first", "second"

	if rapid.Bool().Draw(trial, "reverse rows") {
		slices.Reverse(local.listed)
	}

	index := rapid.IntRange(0, 1).Draw(trial, "profiled row")
	local.listed[index].LLMProfile = profile
	states := rapid.SampledFrom(
		[]workload.LocalState{workload.LocalRunning, workload.LocalExited, workload.LocalLost},
	)

	for index := range local.listed {
		item := &local.listed[index]
		item.Image, item.State = "registry.example/a/long/image:tag", states.Draw(trial, "state")

		var detail workload.LocalView

		detail.Local, detail.HasCommand, detail.Command = *item, new(true), []string{secret}
		local.viewed[item.ID] = detail
	}

	return local
}

func checkProfileTable(trial *rapid.T, items []workload.Local, output, escaped string) {
	trial.Helper()

	rows := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	if len(rows) != len(items)+1 ||
		strings.Join(strings.Fields(rows[0]), " ") != "ID STATE EXIT IMAGE LLM PROFILE AGE" {
		trial.Fatalf("list table: %q", rows)
	}

	for index, item := range items {
		want := "-"
		if item.LLMProfile != "" {
			want = escaped
		}

		row := strings.Fields(rows[index+1])
		if len(row) != 6 ||
			[3]string{row[0], row[3], row[4]} != [3]string{item.ID, item.Image, want} {
			trial.Fatalf("table row: %q", rows[index+1])
		}
	}
}

type profileOutput struct {
	SchemaVersion string           `json:"schema_version"` //nolint:tagliatelle // The CLI schema uses snake case.
	Workloads     []map[string]any `json:"workloads"`
	Workload      map[string]any   `json:"workload"`
}

func readProfileOutput(trial *rapid.T, output string) profileOutput {
	trial.Helper()

	var envelope profileOutput

	err := json.Unmarshal([]byte(output), &envelope)
	if err != nil || envelope.SchemaVersion != "v1" {
		trial.Fatalf("envelope: %s, %v", output, err)
	}

	return envelope
}

func checkProfileDetail(
	trial *rapid.T,
	item workload.Local,
	plain, escaped string,
	detail map[string]any,
) {
	trial.Helper()

	want := "none"
	if item.LLMProfile != "" {
		want = escaped
	}

	_, commandShown := detail["command"]
	if !strings.Contains(plain, "hidden: add --show-command") ||
		!strings.Contains(
			plain,
			"LLM profile: "+want+"\n",
		) || detail["has_command"] != true || commandShown {
		trial.Fatalf("view text %q, JSON %v", plain, detail)
	}

	checkProfileJSON(trial, detail, item)
}

func checkProfileJSON(trial *rapid.T, fields map[string]any, item workload.Local) {
	trial.Helper()

	profile, present := fields["llm_profile"]
	if fields["id"] != item.ID || present != (item.LLMProfile != "") ||
		present && profile != item.LLMProfile {
		trial.Fatalf("expected %s profile %q: %v", item.ID, item.LLMProfile, fields)
	}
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
			args:       []string{runCommand, "--rm", localFlag, "--", "pwd"},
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
			args:       []string{runCommand, localFlag},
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

	args := append([]string{workloadCommand}, test.args...)
	code := root.Execute(t.Context(), root.NewCmdRoot(deps), args)

	if code != test.code || local.id != test.id {
		t.Fatalf("status %d, ID %q", code, local.id)
	}

	if !slices.Equal(local.args, test.command) || local.image != test.image ||
		local.repo != test.repo || local.input != slices.Contains(test.args, "-i") ||
		len(local.allowPrivate) != 0 {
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

func TestAllowPrivateCommand(t *testing.T) {
	t.Parallel()

	first := netip.MustParseAddrPort("10.0.0.5:5432")
	second := netip.MustParseAddrPort("192.168.1.10:6379")
	flag := "--allow-private"

	for _, test := range []struct {
		args []string
		want []netip.AddrPort
		code int
	}{
		{
			args: []string{createCommand, localFlag, flag, first.String(), flag, second.String()},
			want: []netip.AddrPort{first, second},
			code: 0,
		},
		{
			args: []string{createCommand, localFlag, "--repo", ".", flag, first.String()},
			want: []netip.AddrPort{first},
			code: 0,
		},
		{
			args: []string{createCommand, localFlag, flag, "93.184.216.34:443"},
			want: nil,
			code: 1,
		},
		{
			args: []string{runCommand, localFlag, flag, first.String(), flag, second.String(), "--", "id"},
			want: []netip.AddrPort{first, second},
			code: 0,
		},
		{
			args: []string{runCommand, localFlag, flag, "10.0.0.5:0", "--", "id"},
			want: nil,
			code: 125,
		},
	} {
		var (
			local          localWorkloads
			stdout, stderr strings.Builder
			deps           factory.Factory
		)

		deps.LocalWorkloads, deps.Stdout, deps.Stderr = &local, &stdout, &stderr

		args := append([]string{workloadCommand}, test.args...)
		code := root.Execute(t.Context(), root.NewCmdRoot(deps), args)

		if code != test.code || !slices.Equal(local.allowPrivate, test.want) {
			t.Errorf("%v: status %d, got %v, want %v, stderr %q",
				test.args, code, local.allowPrivate, test.want, stderr.String())
		}
	}
}

func TestShellHelp(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder

	var deps factory.Factory

	deps.Stdout, deps.Stderr = &stdout, &stderr

	args := []string{workloadCommand, "shell", help}
	code := root.Execute(t.Context(), root.NewCmdRoot(deps), args)

	for _, want := range []string{"afakt workload shell --local ID", "the shell's exit status"} {
		if code != 0 || !strings.Contains(stdout.String(), want) {
			t.Fatalf("status %d, help lacks %q: %s", code, want, stdout.String())
		}
	}
}
