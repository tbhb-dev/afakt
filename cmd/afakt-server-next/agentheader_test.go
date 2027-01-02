// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"net/http"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/agentheader"
)

// The listener of people's commands logs the agent. The worker API and the workload API
// ignore the header.
func TestAgentOnTheLogLine(t *testing.T) {
	t.Parallel()

	const path, claim = "/api/v1/system/version", "harness=codex;session=made-up"

	server := startWorkerAPI(t)
	client := server.client(server.newToken().bundle, nil)

	for _, address := range []string{server.address, server.workloads} {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address+path,
			http.NoBody)
		if err != nil {
			panic(err) // nilaway doesn't see that t.Fatal ends the test
		}

		request.Header.Set(agentheader.Name, claim)
		server.do(client, request)
	}

	server.admin(http.MethodGet, path, agentheader.Name, claim)
	server.stop()

	var lines []string

	for line := range strings.Lines(server.log.String()) {
		if strings.Contains(line, `"agent.`) {
			lines = append(lines, line)
		}
	}

	if len(lines) != 1 || !strings.Contains(lines[0], `"listener":"api"`) ||
		!strings.Contains(lines[0], `"http.route":"`+path+`"`) ||
		!strings.Contains(lines[0], `"agent.harness":"codex","agent.session":"made-up"`) ||
		!strings.Contains(lines[0], `"agent.session_hash":"sha-256-64:da53422a4618735f"`) {
		t.Errorf("the lines with an agent are %q", lines)
	}
}
