// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command standin plays afaktup-next in its end-to-end test. It's afaktup-next with the
// test's list of releases, registry and signatures.
//
// afaktup starts other copies of itself, so a mistake could start them without
// end. The stand-in counts itself before anything else, and fails unless the test
// started it, few of them ran before, and it knows its version. It also needs the
// address of the test's list, so it never reads the published one.
//
// A word after the version makes it play a bad release. STANDIN_LIMIT ends its
// commands earlier than afaktup's own limit.
package main

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktdistribtest"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktup"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/program"
)

// maxStarts is far more than one test needs.
const maxStarts = 100

var (
	errAlone = errors.New("only afaktup's end-to-end test starts this program")
	errMany  = errors.New("too many programs started")
)

func main() {
	folder, list := os.Getenv("STANDIN_FOLDER"), os.Getenv("STANDIN_LIST")

	version, err := count(folder)
	if err == nil && list == "" {
		err = errAlone // Without a list, afaktup would read the published one.
	}

	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "standin:", err)

		os.Exit(1)
	}

	version, fault, _ := strings.Cut(version, " ")
	// A copy on trial may end only the copy that tries it, so each says who it is.
	// An orphan gets another parent, which has to stay alive.
	parent := os.Getenv("STANDIN_PID")

	err = os.Setenv("STANDIN_PID", strconv.Itoa(os.Getpid()))
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "standin:", err)

		os.Exit(1)
	}

	switch fault {
	case "broken":
		os.Exit(1)
	case "idle": // It does nothing, and reports success.
		os.Exit(0)
	case "kill":
		if ppid := os.Getppid(); ppid > 1 && parent == strconv.Itoa(ppid) {
			killParent(ppid)
		}

		os.Exit(1)
	}

	os.Exit(play(folder, list, version))
}

// killParent ends the parent, which has this number, and returns once it's gone.
// An answer before that could still send it on to its next step.
func killParent(number int) {
	const poll = 10 * time.Millisecond

	process, err := os.FindProcess(number)
	if err == nil {
		err = process.Kill()
	}

	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "standin:", err)

		return
	}

	// Windows waits for any process. Linux and macOS wait only for a child, and
	// give an orphan another parent.
	_, err = process.Wait()
	for err != nil && os.Getppid() == number {
		time.Sleep(poll)
	}
}

// count records this start in folder, and returns the version that this copy plays.
func count(folder string) (string, error) {
	if folder == "" {
		return "", errAlone
	}

	starts := filepath.Join(folder, "starts")

	mark, err := os.CreateTemp(starts, "afaktup-"+strings.Join(os.Args[1:], "-")+".")
	if err != nil {
		return "", fmt.Errorf("count this start: %w", err)
	}

	earlier, err := os.ReadDir(starts)
	if err != nil || mark.Close() != nil || len(earlier) > maxStarts {
		return "", errors.Join(errMany, err)
	}

	// The version is no program, so it has no suffix on Windows either.
	own, err := os.Executable()
	if err == nil {
		own, err = files.Resolve(own)
	}

	if err != nil {
		return "", fmt.Errorf("find the version: %w", err)
	}

	beside := filepath.Join(filepath.Dir(own), "version")

	version, err := os.ReadFile(beside) //nolint:gosec // The file beside this program.
	if err != nil {
		return "", fmt.Errorf("find the version: %w", err)
	}

	if len(version) == 0 {
		return "", errAlone
	}

	return string(version), nil
}

func play(folder, list, version string) int {
	rootFile, authorityFile := filepath.Join(folder, "root.json"), filepath.Join(folder, "ca.pem")
	root, rootErr := os.ReadFile(rootFile)         //nolint:gosec // The test's own.
	authority, caErr := os.ReadFile(authorityFile) //nolint:gosec // The test's own.

	err := errors.Join(rootErr, caErr)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "standin:", err)

		return 1
	}

	trusted := x509.NewCertPool()
	trusted.AppendCertsFromPEM(authority)

	var (
		transport http.Transport //nolint:forbidigo // afaktup limits each request.
		secure    tls.Config
	)

	secure.RootCAs, secure.MinVersion = trusted, tls.VersionTLS13
	transport.TLSClientConfig = &secure

	// Without the variable, this is zero: afaktup's own limit.
	limit, err := time.ParseDuration(cmp.Or(os.Getenv("STANDIN_LIMIT"), "0"))
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "standin:", err)

		return 1
	}

	process := cli.Current(version)

	var mode cli.OutputMode

	err = program.Hold(process.Version)
	if err != nil {
		return cli.Exit(err, process.Stderr, mode)
	}

	mod, err := afaktup.New(afaktup.Deps{
		Process:   process,
		List:      list,
		Root:      root,
		Verifier:  afaktdistribtest.Verifier{},
		Transport: &transport,
		Limit:     limit,
	})
	if err != nil {
		return cli.Exit(err, process.Stderr, mode)
	}

	cmd, output := newStandinCommand(process, mod)
	cmd.SetArgs(process.Args)

	ran, err := cmd.ExecuteContextC(context.Background())
	if _, usage := errors.AsType[*cli.FlagError](err); usage {
		mode = output.UsageMode(ran, err, process.Args, process.Getenv)
	}

	if err != nil && mod.Expired() {
		err = fmt.Errorf("afaktup stopped after ten minutes: %w", err)
	}

	return cli.Exit(err, process.Stderr, mode)
}

func newStandinCommand(
	process cli.Process,
	mod *afaktup.Module,
) (*cobra.Command, *cli.OutputFlags) {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "afaktup", "Install and update afakt"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	showVersion := cmd.Flags().Bool("version", false, "Print the afaktup version")
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		if *showVersion {
			_, err := fmt.Fprintln(command.OutOrStdout(), process.Version)
			if err != nil {
				return fmt.Errorf("write version: %w", err)
			}

			return nil
		}

		return command.Help()
	}
	cmd.SetOut(process.Stdout)
	cmd.SetErr(process.Stderr)
	cmd.SetFlagErrorFunc(cli.FlagErrorFunc)
	cmd.CompletionOptions.DisableDefaultCmd = true
	help := new(cobra.Command)
	help.Hidden = true
	cmd.SetHelpCommand(help)
	output := mod.RegisterCLI(cmd)
	cmd.AddCommand(cli.NewCmdVersion(cmd.Name(), process, nil))

	return cmd, output
}
