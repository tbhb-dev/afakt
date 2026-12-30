// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktup"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/bundlefetch"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/installation"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releasebundle"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releasefeed"
	app "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/app"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	"go.tbhb.dev/afakt/internal/platform/program"
	clitest "go.tbhb.dev/afakt/internal/platform/testutil/cli"
)

const pagesDir = "../../../../docs/src/content/docs/manual/reference/commands/afaktup"

// publishedUpdater is what New connects for an explicit source, apart from the
// notices, schedule, clock and time limit.
func publishedUpdater(inst installation.Installation, platform, path string, source afaktup.Deps) app.Updater {
	verifier := source.Verifier
	if verifier == nil {
		verifier = releasebundle.New(inst.TrustDir())
	}

	return app.Updater{
		Releases: releasefeed.Feed{
			Folder: inst.ReleasesDir(), List: source.List, Root: source.Root, Transport: source.Transport,
		},
		Bundles: bundlefetch.Fetcher{Transport: source.Transport}, Verifier: verifier,
		Installation: inst, State: inst.Record(), Platform: platform, Path: path,
		Notices: nil, Schedule: nil, Now: nil, Limit: nil,
	}
}

// TestPublished checks what New connects without a network request or a write.
func TestPublished(t *testing.T) {
	t.Parallel()

	const published = "https://releases.tbhb.dev/afakt"

	home, path := t.TempDir(), "/a/path:/of/its/own"
	environment := func(name string) (string, bool) {
		if name == "PATH" {
			return path, true
		}

		return home, name == "HOME"
	}

	driver := programs.New()
	folders, err := driver.Folders(environment)
	if err != nil {
		t.Fatal(err)
	}

	inst := installation.New(folders, driver)
	other := releasebundle.New("elsewhere")
	_, root := releasefeed.Published()
	root = bytes.Clone(root)
	if len(root) == 0 {
		t.Fatal("empty published root")
	}

	var empty afaktup.Deps
	empty.Process.LookupEnv = environment
	partial := empty
	partial.Root, partial.Transport, partial.Verifier = []byte("x"), silentList{}, other
	whole := partial
	whole.List = "l"
	withoutVerifier := empty
	withoutVerifier.List = "l"
	defaultSource := empty
	defaultSource.List, defaultSource.Root = published, root

	roots := make([][]byte, 0, 2)

	for _, test := range []struct {
		name         string
		source, want afaktup.Deps
	}{
		{"empty", empty, defaultSource},
		{"no list", partial, defaultSource},
		{"another list", whole, whole},
		{"another list without a verifier", withoutVerifier, withoutVerifier},
	} {
		module, err := afaktup.New(test.source)
		if err != nil {
			t.Fatal(err)
		}

		updater, err := module.ConnectForTest()
		if err != nil {
			t.Fatal(err)
		}

		schedule, ok := updater.Schedule.(installation.Schedule)
		if !ok || schedule.Services == nil || !reflect.DeepEqual(schedule.Installation, inst) {
			t.Errorf("%s: got the schedule %+v", test.name, updater.Schedule)
		}

		if updater.Now == nil || updater.Limit == nil || updater.Notices == nil {
			t.Errorf("%s: missing clock, limit or notices", test.name)
		}

		updater.Now, updater.Limit, updater.Notices, updater.Schedule = nil, nil, nil, nil
		if want := publishedUpdater(inst, driver.Platform(), path, test.want); !reflect.DeepEqual(updater, want) {
			t.Fatalf("%s: got %+v, want %+v", test.name, updater, want)
		}

		if test.source.List == "" {
			feed, ok := updater.Releases.(releasefeed.Feed)
			if !ok {
				t.Fatalf("%s: got release feed %T", test.name, updater.Releases)
			}

			roots = append(roots, feed.Root)
		}
	}

	first, second := roots[0], roots[1]
	first[0] ^= 1
	defer func() { first[0] ^= 1 }()
	if !bytes.Equal(second, root) {
		t.Error("New shared the published root between calls")
	}
}

func runCLI(
	ctx context.Context,
	deps afaktup.Deps,
	args []string,
	stdout, stderr io.Writer,
) int {
	deps.Process.Args = append([]string{}, args...)
	deps.Process.Stdout = stdout
	deps.Process.Stderr = stderr
	deps.Process.LookupEnv = os.LookupEnv
	deps.Process.Version = cmp.Or(deps.Process.Version, "dev")

	var mode cli.OutputMode

	err := program.Hold(deps.Process.Version)
	if err != nil {
		return cli.Exit(err, stderr, mode)
	}

	mod, err := afaktup.New(deps)
	if err != nil {
		return cli.Exit(err, stderr, mode)
	}

	root := newRootCommand(deps.Process)
	//nolint:contextcheck // Cobra passes ExecuteContextC context into command.Context.
	mod.RegisterCLI(root)
	root.SetArgs(deps.Process.Args)

	ran, err := root.ExecuteContextC(ctx)
	if _, usage := errors.AsType[*cli.FlagError](err); usage {
		mode = cli.UsageMode(ran, err, deps.Process.Args, deps.Process.Getenv)
	}

	if err != nil && mod.Expired() {
		err = fmt.Errorf("afaktup stopped after ten minutes: %w", err)
	}

	return cli.Exit(err, stderr, mode)
}

func newRootCommand(process cli.Process) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "afaktup", "Install and update afakt"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	showVersion := cmd.Flags().Bool("version", false, "Print the afaktup version")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if *showVersion {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), process.Version)
			if err != nil {
				return fmt.Errorf("write version: %w", err)
			}

			return nil
		}

		return cmd.Help()
	}
	cmd.SetOut(process.Stdout)
	cmd.SetErr(process.Stderr)
	cmd.SetFlagErrorFunc(cli.FlagErrorFunc)
	cmd.CompletionOptions.DisableDefaultCmd = true
	help := new(cobra.Command)
	help.Hidden = true
	cmd.SetHelpCommand(help)
	cmd.AddCommand(cli.NewCmdVersion(cmd.Name(), process, nil))

	return cmd
}

func usageObject(message string) string {
	return `{"code":"usage","exit_code":1,"hint":"afaktup check --help","message":"` + message +
		`","schema_version":"v1"}` + "\n"
}

func TestTreeAndPages(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder

	process := cli.Process{
		Args: nil, Stdin: nil, Stdout: &stdout, Stderr: &stderr, Version: "dev",
		LookupEnv: func(string) (string, bool) { return "", false },
	}
	deps := afaktup.Deps{
		Process: process, List: "", Root: nil, Transport: nil, Verifier: nil, Limit: 0,
	}

	mod, err := afaktup.New(deps)
	if err != nil {
		t.Fatal(err)

		return
	}

	cmd := newRootCommand(process)
	mod.RegisterCLI(cmd)
	clitest.CheckTree(t, cmd)
	clitest.CheckPages(t, cmd, pagesDir)
}

func TestUsage(t *testing.T) {
	// An agent that runs this test has a variable that chooses JSON.
	t.Setenv("AFAKT_OUTPUT", "plain")

	for _, testCase := range []struct {
		args     []string
		stdout   string
		stderr   string
		exitCode int
	}{
		{[]string{"version"}, "v1.2.3\n", "", 0},
		{[]string{"--version"}, "v1.2.3\n", "", 0},
		{nil, "", "", 0},
		{[]string{"unknown"}, "", "error: usage: unknown command \"unknown\" for \"afaktup\"\n", 1},
		{strings.Fields("check --jsn"), "", "error: usage: unknown flag: --jsn\n", 1},
		{strings.Fields("check --jsn --json"), "", usageObject("unknown flag: --jsn"), 1},
		{
			strings.Fields("check --json now"), "",
			usageObject(`unknown command \"now\" for \"afaktup check\"`), 1,
		},
	} {
		var stdout, stderr strings.Builder

		var deps afaktup.Deps

		deps.Process.Version = "v1.2.3"

		code := runCLI(t.Context(), deps, testCase.args, &stdout, &stderr)
		if code != testCase.exitCode || stderr.String() != testCase.stderr {
			t.Errorf("runCLI(%q): exit %d, stderr %q", testCase.args, code, stderr.String())
		}

		out := stdout.String()
		if testCase.args == nil {
			if !strings.Contains(out, "Usage:") || !strings.Contains(out, "version") {
				t.Errorf("runCLI(%q): expected help, got %q", testCase.args, out)
			}
		} else if out != testCase.stdout {
			t.Errorf("runCLI(%q): stdout %q, want %q", testCase.args, out, testCase.stdout)
		}
	}
}
