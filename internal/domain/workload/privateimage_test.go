// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

func TestPrivateReference(t *testing.T) {
	t.Parallel()

	const name = "/tbhb-dev/afakt-workload-agents"

	digest := "sha256:" + strings.Repeat("a", 64)

	for image, want := range map[string]string{
		workload.PrivateImage + ":latest":           "latest",
		workload.PrivateImage + "@" + digest:        digest,
		workload.PrivateImage + ":latest@" + digest: digest,
		"GHCR.io" + name + ":latest":                "latest",
		"ghcr.io:443" + name + ":v1":                "v1",
		workload.PrivateImage:                       "",
		workload.PrivateImage + "-next:latest":      "",
		workload.PrivateImage + "/next:latest":      "",
		"ghcr.io/someone/afakt-workload-agents:v1":  "",
		"docker.io" + name + ":latest":              "",
		"ghcr.io:8443" + name + ":latest":           "",
		"ghcr.io/tbhb-dev/Afakt-workload-agents:v1": "",
		"ghcr.io.example" + name + "@" + digest:     "",
		"example.com/ghcr.io" + name + "@" + digest: "",
		"afakt-workload-agents:latest":              "",
	} {
		got, private := workload.PrivateReference(image)
		if got != want || private != (want != "") {
			t.Errorf("%s: %q, %t, want %q", image, got, private, want)
		}
	}
}
