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
func publishedUpdater(
	inst installation.Installation,
	platform, path string,
	source afaktup.Deps,
) app.Updater {
	verifier := source.Verifier
	if verifier == nil {
		verifier = releasebundle.New(inst.TrustDir())
	}

	return app.Updater{
		Releases: releasefeed.Feed{
			Folder:    inst.ReleasesDir(),
			List:      source.List,
			Root:      source.Root,
			Transport: source.Transport,
		},
		Bundles: bundlefetch.Fetcher{Transport: source.Transport}, Verifier: verifier,
		Installation: inst, State: inst.Record(), Platform: platform, Path: path,
		Notices: nil, Schedule: nil, Now: nil, Limit: nil,
	}
}

func nextInstallation(
	t *testing.T,
	environment programs.Lookup,
) (installation.Next, installation.Installation) {
	t.Helper()

	base := programs.New()

	present, err := base.Folders(environment)
	if err != nil {
		t.Fatal(err)
	}

	driver := installation.NextDriver(base)

	folders, err := driver.Folders(environment)
	if err != nil {
		t.Fatal(err)
	}

	if folders.Root == present.Root || folders.Commands == present.Commands {
		t.Fatalf("afaktup-next folders %+v share a path with present %+v", folders, present)
	}

	return driver, installation.New(folders, driver)
}

// TestPublished checks what New connects without a network request or a write.
func TestPublished(t *testing.T) {
	t.Parallel()

	const published = "https://releases.tbhb.dev/afakt"

	const path = "/a/path:/of/its/own"

	values := map[string]string{"HOME": t.TempDir(), "PATH": path}
	environment := func(name string) (string, bool) {
		value, ok := values[name]

		return value, ok
	}

	driver, inst := nextInstallation(t, environment)
	other := releasebundle.New("elsewhere")
	_, root := releasefeed.Published()
	root = bytes.Clone(root)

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
		want := publishedUpdater(inst, driver.Platform(), path, test.want)
		wiredRoot := checkPublished(t, test.name, test.source, want)

		if test.source.List == "" {
			roots = append(roots, wiredRoot)
		}
	}

	checkRootCopies(t, roots[0], roots[1], root)
}

func checkRootCopies(t *testing.T, first, second, root []byte) {
	t.Helper()

	if len(first) == 0 || len(second) == 0 {
		t.Fatal("missing published root")

		return
	}

	first[0] ^= 1
	shared := !bytes.Equal(second, root)
	first[0] ^= 1

	if shared {
		t.Error("New shared the published root between calls")
	}
}

func checkPublished(t *testing.T, name string, source afaktup.Deps, want app.Updater) []byte {
	t.Helper()

	module, err := afaktup.New(source)
	if err != nil {
		t.Fatal(err)

		return []byte{}
	}

	updater, err := module.ConnectForTest()
	if err != nil {
		t.Fatal(err)

		return []byte{}
	}

	checkSchedule(t, name, updater, want.Installation)

	if updater.Now == nil || updater.Limit == nil || updater.Notices == nil {
		t.Errorf("%s: missing clock, limit or notices", name)
	}

	updater.Now, updater.Limit, updater.Notices, updater.Schedule = nil, nil, nil, nil
	if !reflect.DeepEqual(updater, want) {
		t.Fatalf("%s: got %+v, want %+v", name, updater, want)
	}

	feed, ok := updater.Releases.(releasefeed.Feed)
	if !ok {
		t.Fatalf("%s: got release feed %T", name, updater.Releases)

		return []byte{}
	}

	return feed.Root
}

func checkSchedule(t *testing.T, name string, updater app.Updater, want app.Installation) {
	t.Helper()

	schedule, ok := updater.Schedule.(installation.Schedule)
	if !ok || schedule.Services == nil || !reflect.DeepEqual(schedule.Installation, want) {
		t.Errorf("%s: got the schedule %+v", name, updater.Schedule)
	}
}

func prepareCLI(
	deps afaktup.Deps,
	args []string,
	stdout, stderr io.Writer,
) func(context.Context) int {
	deps.Process.Args = append([]string{}, args...)
	deps.Process.Stdout = stdout
	deps.Process.Stderr = stderr
	deps.Process.LookupEnv = os.LookupEnv
	deps.Process.Version = cmp.Or(deps.Process.Version, "dev")

	var mode cli.OutputMode

	err := program.Hold(deps.Process.Version)
	if err != nil {
		return func(context.Context) int { return cli.Exit(err, stderr, mode) }
	}

	mod, err := afaktup.New(deps)
	if err != nil {
		return func(context.Context) int { return cli.Exit(err, stderr, mode) }
	}

	root := newRootCommand(deps.Process)
	output := mod.RegisterCLI(root)
	root.SetArgs(deps.Process.Args)

	return func(ctx context.Context) int {
		ran, err := root.ExecuteContextC(ctx)
		if _, usage := errors.AsType[*cli.FlagError](err); usage {
			mode = output.UsageMode(ran, err, deps.Process.Args, deps.Process.Getenv)
		}

		if err != nil && mod.Expired() {
			err = fmt.Errorf("afaktup stopped after ten minutes: %w", err)
		}

		return cli.Exit(err, stderr, mode)
	}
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
		{strings.Fields("install --json"), "", "error: usage: unknown flag: --json\n", 1},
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

		code := prepareCLI(deps, testCase.args, &stdout, &stderr)(t.Context())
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
