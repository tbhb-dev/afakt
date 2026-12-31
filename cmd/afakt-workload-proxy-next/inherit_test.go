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
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

const handedToken = "another-made-up-value"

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
		`"guestCertificate":"Z3Vlc3Q=","credentials":[{"name":"github","kind":"github-token","token":"` + handedToken + `"}]}`
}

// With a good handover, the proxy takes descriptors 3 and 4, and a start without them fails with a reason that has no
// secret. In a test process on macOS, those two belong to the Go runtime, which ends the process once the proxy has
// closed them. So the file has test targets of its own, and none for macOS.
func TestStartFailsWithoutItsDescriptors(t *testing.T) {
	t.Parallel()

	var out, errs bytes.Buffer

	status := run(t.Context(), cli.Process{
		Args: nil, Stdin: strings.NewReader(handover(t)), Stdout: &out, Stderr: &errs,
		LookupEnv: func(string) (string, bool) { return "", false }, Version: "v1.2.3",
	})
	if status != 1 || out.Len() != 0 ||
		!strings.Contains(errs.String(), "the guest's connection") ||
		strings.Contains(errs.String(), handedToken) {
		t.Errorf("got %d, %q and %q", status, out.String(), errs.String())
	}
}
