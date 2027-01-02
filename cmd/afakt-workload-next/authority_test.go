// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/testutil"
)

// Never: an authority of the boot that comes back. No program of a worker signs a
// certificate, so none makes an authority for the link to a guest. The workload proxy is
// the one that signs: its authority is for the sites that a guest opens.
func TestNoProgramSignsForTheLink(t *testing.T) {
	t.Parallel()

	// The function that signs a certificate, as a program that has it lists it. The
	// name of the one for a certificate request goes on, and so doesn't match.
	signing := []byte("crypto/x509.CreateCertificate\x00")

	for variable, signs := range map[string]bool{
		"AFAKT_WORKER_BINARY":   false,
		"AFAKT_WORKLOAD_BINARY": false,
		"AFAKT_PROXY_BINARY":    true, // It also shows that the search finds the function.
	} {
		path := testutil.Binary(t, os.Getenv(variable)) // Also where Windows has no runfiles tree.
		program, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))

		if err != nil || bytes.Contains(program, signing) != signs {
			t.Errorf("%s signs certificates: %t, %v", variable, !signs, err)
		}
	}
}
