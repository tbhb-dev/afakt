// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command standin plays afaktup in its end-to-end test. It's afaktup with the
// test's list of releases, registry and signatures.
//
// afaktup starts other copies of itself, so a mistake could start them without
// end. The stand-in counts itself before anything else, and fails unless the test
// started it, few of them ran before, and it knows its version. It also needs the
// address of the test's list, so it never reads the published one.
//
// A word after the version makes it play a bad release. The ones that start with
// "update-" touch only that command. STANDIN_LIMIT ends its commands earlier than
// afaktup's own limit.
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
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releasetest"
	source "go.tbhb.dev/afakt/internal/bootstrap/afaktup"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/afaktup"
	"go.tbhb.dev/afakt/internal/support/program"
)

// maxStarts is far more than one test needs.
const (
	maxStarts = 600
	ownOnly   = 0o600
)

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

	tracef(folder, "ppid=%d v=%s fault=%s args=%s",
		os.Getppid(), version, cmp.Or(fault, "-"), strings.Join(os.Args[1:], ","))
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
			kill(ppid)
		}

		os.Exit(1)
	}

	badUpdate(fault)

	code := play(folder, list, version)

	endParent(folder, fault, parent)

	tracef(folder, "exit=%d", code)
	os.Exit(code)
}

// badUpdate ends the program if it runs update and fault is one that only that
// command has.
func badUpdate(fault string) {
	if !updating() {
		return
	}

	switch fault {
	case "update-fails":
		os.Exit(1)
	case "update-hangs":
		time.Sleep(time.Hour)
		os.Exit(1)
	case "update-idle": // As "idle".
		os.Exit(0)
	case "update-deaf": // As "update-hangs", and it ignores the request to end.
		signal.Ignore(syscall.SIGTERM)
		time.Sleep(time.Hour)
		os.Exit(1)
	}
}

func updating() bool { return len(os.Args) > 1 && os.Args[1] == "update" }

// endParent ends the afaktup that handed over, after the whole update and before it
// looks at the result.
func endParent(folder, fault, parent string) {
	if fault != "update-kills-parent" || !updating() {
		return
	}

	if ppid := os.Getppid(); ppid > 1 && parent == strconv.Itoa(ppid) {
		tracef(folder, "kills=%d", ppid)
		kill(ppid)
	}
}

// tracef records what this copy does, for the trial.
func tracef(folder, format string, values ...any) {
	file, err := os.OpenFile(filepath.Join(folder, "trace"), //nolint:gosec // The test's own.
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, ownOnly)
	if err != nil {
		return
	}

	_, _ = fmt.Fprintf(file, "t=%d pid=%d "+format+"\n",
		append([]any{time.Now().UnixMilli(), os.Getpid()}, values...)...)
	_ = file.Close()
}

// kill ends the process with this number at once.
func kill(number int) {
	process, err := os.FindProcess(number)
	if err == nil {
		err = process.Kill()
	}

	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "standin:", err)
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

	beside, err := program.Find("version")
	if err != nil {
		return "", fmt.Errorf("find the version: %w", err)
	}

	version, err := os.ReadFile(beside) //nolint:gosec // The file beside this program.
	if err != nil || len(version) == 0 {
		return "", errors.Join(errAlone, err)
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

	var options afaktup.Options

	options.Version = version
	// Without the variable, this is zero: afaktup's own limit.
	options.Limit, err = time.ParseDuration(cmp.Or(os.Getenv("STANDIN_LIMIT"), "0"))
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "standin:", err)

		return 1
	}

	options.Source = source.Source{
		List: list, Root: root,
		Verify: releasetest.Verify, Transport: &transport,
	}

	// As cmd/afaktup does, so that a request to end reaches the hand-over.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return afaktup.Main(ctx, options, os.Args[1:], os.Stdout, os.Stderr)
}
