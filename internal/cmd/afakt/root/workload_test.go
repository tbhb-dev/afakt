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

	"github.com/spf13/cobra"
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
	localFlag       = "--local"
	guestCompletion = "__complete"
)

type localWorkloads struct {
	calls int
	id    string
	image string
	repo  string
	args  []string
	input bool
	err   error

	profile      string
	allowPrivate []netip.AddrPort
	disks        workload.DiskSizes
	listed       []workload.Local
	viewed       map[string]workload.LocalView
}

func (local *localWorkloads) Create(
	_ context.Context, opts workload.LocalOptions, command []string, stderr io.Writer,
) (string, error) {
	local.calls++
	local.id, local.image, local.repo, local.args = exampleID, opts.Image, opts.Repository, command
	local.profile, local.allowPrivate = opts.LLMProfile, opts.AllowPrivate
	local.disks = opts.Disks

	if opts.Repository != "" {
		_, _ = fmt.Fprintln(stderr, "copying")
	}

	return local.id, nil
}

func (local *localWorkloads) Run(
	_ context.Context, opts workload.LocalRun, stdin io.Reader, _, _ io.Writer,
) (int, error) {
	local.calls++
	local.id, local.image, local.args = exampleID, opts.Options.Image, opts.Command
	local.profile, local.allowPrivate = opts.Options.LLMProfile, opts.Options.AllowPrivate
	local.input = stdin != nil

	return 0, local.err
}

func (local *localWorkloads) Exec(
	_ context.Context, id string, args []string, stdin io.Reader, stdout, stderr io.Writer,
) (int, error) {
	local.calls++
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
	local.calls++

	return 3, nil
}

func (local *localWorkloads) Delete(_ context.Context, id string) error {
	local.calls++
	local.id = id

	return nil
}

func (local *localWorkloads) List(context.Context) ([]workload.Local, error) {
	local.calls++

	return local.listed, nil
}

func (local *localWorkloads) View(_ context.Context, id string) (workload.LocalView, error) {
	local.calls++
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

			code := root.Execute(ctx, deps, args)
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

		const cmd, plainFlag, jsonFlag = workloadCommand, "--plain", "--json"

		envelope := readProfileOutput(trial, run(cmd, "list", localFlag, jsonFlag))
		checkProfileTable(trial, local.listed, run(cmd, "list", localFlag, plainFlag), escaped)

		quiet := run(cmd, "list", localFlag, "-q")
		if quiet != local.listed[0].ID+"\n"+local.listed[1].ID+"\n" ||
			len(envelope.Workloads) != len(local.listed) {
			trial.Fatalf("quiet %q, list JSON %v", quiet, envelope)
		}

		for index, item := range local.listed {
			checkProfileJSON(trial, envelope.Workloads[index], item)

			plain := run(cmd, "view", localFlag, plainFlag, item.ID)
			detail := readProfileOutput(
				trial,
				run(cmd, "view", localFlag, jsonFlag, item.ID),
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
			args:       []string{createCommand, localFlag, "--", "-x"},
			command:    []string{"-x"},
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
			args:    []string{"run", localFlag},
			command: nil,
			id:      "",
			output:  "",
			diagnostic: "error: usage: give a command after --, " +
				"or name an image with --image to run its own command\n",
			code: 125,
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
	code := root.Execute(t.Context(), deps, args)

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

	first, second := "10.0.0.5:5432", "192.168.1.10:6379"
	both := []netip.AddrPort{netip.MustParseAddrPort(first), netip.MustParseAddrPort(second)}
	prefix, allow := "workload create --local ", "--allow-private "

	for _, test := range []struct {
		args string
		want []netip.AddrPort
		code int
	}{
		{prefix + allow + first + " " + allow + second, both, 0},
		{prefix + "--repo . " + allow + first, both[:1], 0},
		{prefix + allow + "93.184.216.34:443", nil, 1},
		{"workload run --local " + allow + first + " " + allow + second + " -- id", both, 0},
		{"workload run --local " + allow + "10.0.0.5:0 -- id", nil, 125},
	} {
		var local localWorkloads

		var stdout, stderr strings.Builder

		var deps factory.Factory

		deps.LocalWorkloads, deps.Stdout, deps.Stderr = &local, &stdout, &stderr
		code := root.Execute(t.Context(), deps, strings.Fields(test.args))

		if code != test.code || !slices.Equal(local.allowPrivate, test.want) {
			t.Errorf("%s: status %d, got %v, want %v, stderr %q",
				test.args, code, local.allowPrivate, test.want, stderr.String())
		}
	}
}

func TestDiskCommand(t *testing.T) {
	t.Parallel()

	for args, want := range map[string]workload.DiskSizes{
		"workload create --local":                        workload.DefaultDiskSizes(),
		"workload create --local --disk workspace=33GiB": {Workspace: 64 << 30, Scratch: 64 << 30},
	} {
		var (
			local localWorkloads
			errs  strings.Builder
			deps  factory.Factory
		)

		deps.LocalWorkloads, deps.Stdout, deps.Stderr = &local, io.Discard, &errs

		code := root.Execute(t.Context(), deps, strings.Fields(args))
		if code != 0 || local.disks != want {
			t.Errorf("%s: status %d, got %+v, stderr %q", args, code, local.disks, &errs)
		}
	}
}

func TestWorkloadUnknownSubcommand(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	names := workloadChildNames(t)

	// Positive control: a registered workload operation increments calls.
	code, stdout, stderr, calls := runWorkload(ctx, "delete", localFlag, exampleID)
	if code != 0 || calls != 1 || stdout != "" || stderr != "" {
		t.Fatalf("positive control: exit %d, calls %d, stdout %q, stderr %q",
			code, calls, stdout, stderr)
	}

	wantHelp := workloadHelpText(t)
	code, stdout, stderr, calls = runWorkload(ctx)

	if code != 0 || calls != 0 || stderr != "" || stdout != wantHelp ||
		!strings.Contains(stdout, "Usage:") {
		t.Fatalf("bare workload: exit %d, calls %d, stdout %q, stderr %q",
			code, calls, stdout, stderr)
	}

	checkKnownUnknownWorkloads(ctx, t)

	t.Run("generated", func(t *testing.T) {
		t.Parallel()

		checkGeneratedUnknownWorkloads(ctx, t, names)
	})
}

func checkKnownUnknownWorkloads(ctx context.Context, t *testing.T) {
	t.Helper()

	const digestLength = 64

	digest := "alpine@sha256:" + strings.Repeat("a", digestLength)

	for _, test := range []struct {
		word string
		want string
	}{
		{"lst", fmt.Sprintf("error: usage: unknown command %q for \"afakt workload\"\n", "lst")},
		{"nosuch", fmt.Sprintf("error: usage: unknown command %q for \"afakt workload\"\n", "nosuch")},
		{"createe", fmt.Sprintf("error: usage: unknown command %q for \"afakt workload\"\n", "createe")},
		{"a@b", "error: usage: " + hidden + "\n"},
		{"a?b", "error: usage: " + hidden + "\n"},
		{"a#b", "error: usage: " + hidden + "\n"},
		{"postgres://u:pw@db", "error: usage: " + hidden + "\n"},
		{"tok?secret=1", "error: usage: " + hidden + "\n"},
		{"tok#frag", "error: usage: " + hidden + "\n"},
		{digest, fmt.Sprintf("error: usage: unknown command %q for \"afakt workload\"\n", digest)},
		{cobra.ShellCompRequestCmd, "error: usage: shell completion is unavailable\n"},
		{cobra.ShellCompNoDescRequestCmd, "error: usage: shell completion is unavailable\n"},
	} {
		code, stdout, stderr, calls := runWorkload(ctx, test.word)
		if code != 1 || calls != 0 || stdout != "" || stderr != test.want {
			t.Errorf("%q: exit %d, calls %d, stdout %q, stderr %q, want %q",
				test.word, code, calls, stdout, stderr, test.want)
		}
	}
}

func checkGeneratedUnknownWorkloads(ctx context.Context, t *testing.T, names map[string]bool) {
	t.Helper()

	rapid.Check(t, func(trial *rapid.T) {
		ordinary := rapid.OneOf(
			rapid.StringMatching(`[a-z0-9._:/=!,;'"\\-]+`),
			rapid.String(),
		).Filter(func(word string) bool {
			return !isExcludedWorkloadArg(word, names) && !strings.ContainsAny(word, "@?#")
		}).Draw(trial, "ordinary")

		code, stdout, stderr, calls := runWorkload(ctx, ordinary)
		want := fmt.Sprintf("error: usage: unknown command %q for \"afakt workload\"\n", ordinary)

		if code != 1 || calls != 0 || stdout != "" || stderr != want {
			trial.Fatalf("ordinary %q: exit %d, calls %d, stdout %q, stderr %q, want %q",
				ordinary, code, calls, stdout, stderr, want)
		}

		suspicious := rapid.Custom(func(gen *rapid.T) string {
			prefix := rapid.StringMatching(`[a-z0-9._:/=!-]{0,8}`).Draw(gen, "prefix")
			marker := rapid.SampledFrom([]string{"@", "?", "#"}).Draw(gen, "marker")
			suffix := rapid.StringMatching(`[a-z0-9._:/=!-]{0,8}`).Draw(gen, "suffix")

			return prefix + marker + suffix
		}).Filter(func(word string) bool {
			return !isExcludedWorkloadArg(word, names)
		}).Draw(trial, "suspicious")

		code, stdout, stderr, calls = runWorkload(ctx, suspicious)
		wantHidden := "error: usage: " + hidden + "\n"

		if code != 1 || calls != 0 || stdout != "" || stderr != wantHidden {
			trial.Fatalf("suspicious %q: exit %d, calls %d, stdout %q, stderr %q, want %q",
				suspicious, code, calls, stdout, stderr, wantHidden)
		}
	})
}

func isExcludedWorkloadArg(word string, names map[string]bool) bool {
	return word == "" || strings.HasPrefix(word, "-") || strings.ContainsRune(word, '\x00') ||
		names[word] || word == cobra.ShellCompRequestCmd || word == cobra.ShellCompNoDescRequestCmd
}

func workloadChildNames(t *testing.T) map[string]bool {
	t.Helper()

	var deps factory.Factory

	cmd, _, err := root.NewCmdRoot(deps).Find([]string{workloadCommand})
	if err != nil {
		t.Fatalf("find workload command: %v", err)
	}

	names := make(map[string]bool)
	for _, child := range cmd.Commands() {
		names[child.Name()] = true
		for _, alias := range child.Aliases {
			names[alias] = true
		}
	}

	return names
}

func workloadHelpText(t *testing.T) string {
	t.Helper()

	code, stdout, stderr, calls := runWorkload(t.Context(), help)
	if code != 0 || calls != 0 || stderr != "" {
		t.Fatalf("workload --help: exit %d, calls %d, stdout %q, stderr %q",
			code, calls, stdout, stderr)
	}

	return stdout
}

func runWorkload(ctx context.Context, args ...string) (int, string, string, int) {
	var local localWorkloads

	var stdout, stderr strings.Builder

	var deps factory.Factory

	deps.LocalWorkloads, deps.Stdout, deps.Stderr = &local, &stdout, &stderr

	code := root.Execute(ctx, deps, append([]string{workloadCommand}, args...))

	return code, stdout.String(), stderr.String(), local.calls
}

func TestShellHelp(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder

	var deps factory.Factory

	deps.Stdout, deps.Stderr = &stdout, &stderr

	args := []string{workloadCommand, "shell", help}
	code := root.Execute(t.Context(), deps, args)

	for _, want := range []string{"afakt workload shell --local ID", "the shell's exit status"} {
		if code != 0 || !strings.Contains(stdout.String(), want) {
			t.Fatalf("status %d, help lacks %q: %s", code, want, stdout.String())
		}
	}
}
