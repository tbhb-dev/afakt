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
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

const (
	madeUp = "a-made-up-value"
	// apart has this program run as the proxy, with what the test gives it.
	apart = "AFAKT_TEST_PROXY_APART"
)

func TestMain(m *testing.M) {
	if os.Getenv(apart) != "" {
		os.Exit(run(context.Background(), cli.Current("v1.2.3")))
	}

	os.Exit(m.Run())
}

// startedApart is [started] in a process of its own. The proxy takes over descriptors 3 and 4 and closes them, which
// in this process can be the test runner's, so the other one gets two files there. Windows has no such descriptors.
func startedApart(t *testing.T, stdin string) (int, string, string) {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	var out, errs bytes.Buffer

	cmd := again(t.Context(), self)

	cmd.Env = append(os.Environ(), apart+"=1")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(stdin), &out, &errs

	if os.DevNull == "/dev/null" {
		nothing, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = nothing.Close() })

		cmd.ExtraFiles = []*os.File{nothing, nothing}
	}

	err = cmd.Run()
	exit := new(exec.ExitError)

	if errors.As(err, &exit) {
		return exit.ExitCode(), out.String(), errs.String()
	}

	if err != nil {
		t.Fatal(err)
	}

	return 0, out.String(), errs.String()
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
		`"guestCertificate":"Z3Vlc3Q=","credentials":[{"name":"github","kind":"github-token","token":"` + madeUp + `"}]}`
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
		status, out, errs := startedApart(t, stdin)
		if status != 1 || out != "" || !strings.Contains(errs, want) ||
			strings.Contains(errs, madeUp) {
			t.Errorf("want %q, got %d, %q and %q", want, status, out, errs)
		}
	}
}

// again is the command that runs this test binary at path.
func again(ctx context.Context, path string) *exec.Cmd { return exec.CommandContext(ctx, path) }
