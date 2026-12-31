// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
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
	madeUp        = "a-made-up-value"
	childVariable = "AFAKT_PROXY_TEST_CHILD"
)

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

	status, out, errs := started(t, "not a document")
	if status != 1 || out != "" || !strings.Contains(errs, "the handover isn't a valid document") {
		t.Errorf("got %d, %q and %q", status, out, errs)
	}
}

// The proxy takes the descriptors that the supervisor left, and closes them. In a test's own
// process, another file can have such a number, so the start without a guest runs in a process
// of its own, where the guest's descriptor is the null device.
func TestStartWithoutGuest(t *testing.T) {
	t.Parallel()

	if os.Getenv(childVariable) == "" && ranAsChild(t) {
		return
	}

	status, out, errs := started(t, handover(t))
	if status != 1 || out != "" || !strings.Contains(errs, "the guest's connection") ||
		strings.Contains(errs, madeUp) {
		t.Errorf("got %d, %q and %q", status, out, errs)
	}
}

// ranAsChild runs the test again in a process whose first descriptor after the standard ones
// is the null device. It reports false where a system passes no such descriptor on, and has
// no number for one that another file could have.
func ranAsChild(t *testing.T) bool {
	t.Helper()

	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = null.Close() }()

	var out bytes.Buffer

	// Not exec.Command, which the linter refuses for a path in a variable.
	cmd := new(exec.Cmd)
	cmd.Path = os.Args[0]
	cmd.Args = []string{os.Args[0], "-test.run=^" + t.Name() + "$", "-test.v"}

	cmd.Env = append(os.Environ(), childVariable+"=1")
	cmd.ExtraFiles = []*os.File{null}
	cmd.Stdout, cmd.Stderr = &out, &out

	err = cmd.Run()
	if errors.Is(err, errors.ErrUnsupported) {
		return false
	}

	if err != nil || !strings.Contains(out.String(), "--- PASS: "+t.Name()) {
		t.Fatalf("the child: %v\n%s", err, out.String())
	}

	return true
}
