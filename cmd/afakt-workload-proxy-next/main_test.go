// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"os"
	"os/exec"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

const madeUp = "a-made-up-value"

// played makes a copy of this test stand for the proxy.
const played = "PROXY_TEST_PLAYED"

// A copy never runs the tests again. The tests set the variable for themselves too, so
// a copy that wrongly gets their environment also ends here.
func TestMain(m *testing.M) {
	_, copied := os.LookupEnv(played)
	if copied {
		os.Exit(run(context.Background(), cli.Current("v1.2.3")))
	}

	err := os.Setenv(played, "tests")
	if err != nil {
		os.Exit(1)
	}

	os.Exit(m.Run())
}

func started(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()

	var out, errs bytes.Buffer

	status := run(t.Context(), cli.Process{
		Args: args, Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errs,
		LookupEnv: func(string) (string, bool) { return "", false }, Version: "v1.2.3",
	})

	return status, out.String(), errs.String()
}

// startedAlone is started in a process of its own, with descriptors 3 and 4 taken, as
// the supervisor leaves them. The proxy closes them, and in the test's own process they
// can belong to the Go runtime, which then ends the tests. Two shared locks on the
// test's own file take them, because a lock can be handed down on every system.
func startedAlone(t *testing.T, stdin string) (int, string, string) {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	var out, errs bytes.Buffer

	command := exec.CommandContext(t.Context(), self) //nolint:gosec // The test's own copy.
	command.Env = []string{played + "=proxy"}
	command.Stdin, command.Stdout, command.Stderr = strings.NewReader(stdin), &out, &errs

	for range 2 {
		lock, err := files.TryLock(self, files.Shared)
		if err != nil {
			t.Fatal(err)

			return 0, "", "" // nilaway needs it.
		}

		defer func() { _ = lock.Close() }()

		lock.ShareWith(command)
	}

	err = command.Run()
	if command.ProcessState == nil {
		t.Fatal(err)
	}

	return command.ProcessState.ExitCode(), out.String(), errs.String()
}

// handover is a document as the supervisor writes it.
func handover(t *testing.T) string {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	return `{"workloadId":"wl_1","llmProfile":"claude-code:main","serverSocket":"/nowhere/link.sock",` +
		`"hostCertificate":"aG9zdA==","hostKey":"` + base64.StdEncoding.EncodeToString(
		der,
	) + `",` +
		`"guestCertificate":"Z3Vlc3Q=","networks":["127.0.0.1/8"]}` + "\n" +
		`{"credentials":[{"name":"github","kind":"github-token","token":"` + madeUp + `"}]}`
}

func TestVersion(t *testing.T) {
	t.Parallel()

	status, out, errs := started(t, "", "--version")
	if status != 0 || out != "v1.2.3\n" || errs != "" {
		t.Errorf("got %d, %q and %q", status, out, errs)
	}
}

func TestWrongFlag(t *testing.T) {
	t.Parallel()

	status, out, errs := started(t, "", "--token="+madeUp)
	if status != 1 || out != "" || !strings.Contains(errs, "takes no argument") ||
		strings.Contains(errs, madeUp) {
		t.Errorf("got %d, %q and %q", status, out, errs)
	}
}

// A start fails with a reason that has no secret, and writes no ready line.
func TestStartFails(t *testing.T) {
	t.Parallel()

	for stdin, want := range map[string]string{
		"not a document": "the handover isn't a valid document",
		handover(t):      "the guest's connection",
	} {
		status, out, errs := startedAlone(t, stdin)
		if status != 1 || out != "" || !strings.Contains(errs, want) ||
			strings.Contains(errs, madeUp) {
			t.Errorf("want %q, got %d, %q and %q", want, status, out, errs)
		}
	}
}
