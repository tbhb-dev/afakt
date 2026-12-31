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
	"os"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

const madeUp = "a-made-up-value"

// The proxy looks for the guest's connection at descriptor 3, and closes it. On
// macOS, Go's runtime can hold that descriptor itself, so the tests take it before
// anything else does.
var _ = reserveDescriptor()

func reserveDescriptor() error {
	file, err := os.Open(os.DevNull)
	if err == nil {
		// The timer keeps the file, and with it the descriptor, while the tests run.
		time.AfterFunc(time.Hour, func() { _ = file.Close() })
	}

	return err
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
		status, out, errs := started(t, stdin)
		if status != 1 || out != "" || !strings.Contains(errs, want) ||
			strings.Contains(errs, madeUp) {
			t.Errorf("want %q, got %d, %q and %q", want, status, out, errs)
		}
	}
}
