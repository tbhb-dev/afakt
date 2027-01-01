// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Model requests on the workload API of a running server: an ordinary day, and what
// must never happen. Their names start with TestWorkloadAPI, so that CI's jobs for
// macOS and Windows run them.

package main

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// Without the address of the workload API, the server and link.sock work as before.
func TestWorkloadAPIModelWithoutTheAPI(t *testing.T) {
	t.Parallel()

	server, provider, _ := newModelServer(t)
	server.start("--secrets-key-file=" + server.key)
	server.profile("primary", signInOne)

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, testAPI+modelPath, harnessRequest(whole),
	)
	if err != nil || request == nil {
		t.Fatal(err)

		return
	}

	request.Header.Set("Content-Type", "message/http")
	request.Header.Set("X-Forwarded-Host", "llm.afakt.internal")
	request.Header.Set("Afakt-Workload-Id", "workload-1")
	request.Header.Set("Afakt-Profile", primary)

	got := server.do(unixClient(filepath.Join(server.dir, linkSocketFile)), request)
	if got.status != http.StatusOK || string(got.body) != wholeAnswer {
		t.Fatalf("on link.sock: %s %s", got, got.body)
	}

	if call := provider.next(t); call.authorization != "Bearer "+signInOne {
		t.Errorf("the provider got %q", call.authorization)
	}

	if strings.Contains(server.log.String(), workloadAPIListener) {
		t.Error("the server opened a workload API")
	}
}
