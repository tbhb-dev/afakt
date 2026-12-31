// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Never: a listener of the workload API that is weaker than it looks, or a server with
// half of what a worker needs.

package main

import (
	"crypto/tls"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// The listener of the workload API takes what that of the worker API takes. That it
// requests no certificate is in TestWorkloadAPIEachPair.
func TestWorkloadAPIListener(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	member := server.joined("studio")
	address := strings.TrimPrefix(server.workloads, "https://")

	checkNoPlainHTTP(t, address)
	checkOnlyHTTP2(t, member, address)
	checkNoResumption(t, member, server.workloads+tokenPath)

	// A body over 64 KiB of a caller that has proven itself.
	mine := server.newHolder("holder").claims("")
	got, err := server.call(
		server.supervisor(member.token.bundle), http.MethodPost, tokenPath,
		certificateRequest(strings.Repeat("a", remoteAPIBody)), "Bearer "+mine.token(),
	)
	if err != nil || got.status != http.StatusRequestEntityTooLarge {
		t.Errorf("a long body: %s %v", got, err)
	}

	// This counts connections, so nothing runs beside it.
	checkUnproven(t, member, address)
}

// TLS 1.2 ends in the handshake. A peer without HTTP/2 gets no answer: the server
// ends the connection, which the peer can see at its write or at its read.
func checkOnlyHTTP2(t *testing.T, member *joiner, address string) {
	t.Helper()

	config := func() *tls.Config {
		return spiffe.ClientConfig(func() spiffe.Bundle { return member.token.bundle }, nil)
	}

	old := config()
	old.MinVersion, old.MaxVersion = tls.VersionTLS12, tls.VersionTLS12

	err := dialAndAsk(t, address, old)
	if err == nil || !strings.Contains(err.Error(), "tls: ") {
		t.Errorf("TLS 1.2: %v", err)
	}

	// The client's own check of the protocol would stop these first.
	first, none := config(), config()
	first.NextProtos, first.VerifyConnection = []string{"http/1.1"}, nil
	none.NextProtos, none.VerifyConnection = nil, nil

	for name, config := range map[string]*tls.Config{"HTTP/1.1": first, "no protocol": none} {
		err := dialAndAsk(t, address, config)
		if err == nil {
			t.Errorf("%s: an answer", name)
		}
	}
}

// An API with an origin listens somewhere, and the two origins come only together: a
// worker without a workload API could join and never run anything.
func TestWorkloadAPIOrigins(t *testing.T) {
	t.Parallel()

	busy, err := new(net.ListenConfig).Listen(t.Context(), "tcp", net.JoinHostPort(loopbackV4, "0"))
	if err != nil || busy == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = busy.Close() })

	server := newTestServer(t)
	both := server.workerAPIArgs()
	without := func(flag string) []string {
		return slices.DeleteFunc(slices.Clone(both), func(arg string) bool {
			return strings.HasPrefix(arg, "--"+flag+"=")
		})
	}

	for name, test := range map[string]struct {
		args []string
		want []string
	}{
		"no workload API": {
			without(workloadAPIOriginFlag), []string{"server.workload_api_origin is missing"},
		},
		"no worker API": {
			without(workerAPIOriginFlag), []string{"server.worker_api_origin is missing"},
		},
		"a port in use": {
			append(slices.Clone(both),
				"--workload-api-port="+strconv.Itoa(portOf(t, busy.Addr()))),
			[]string{busy.Addr().String(), "server.workload_api_port"},
		},
	} {
		server.launch(test.args...)

		code := server.exit()
		log := server.log.String()

		for _, want := range test.want {
			if code == 0 || !strings.Contains(log, want) {
				t.Errorf("%s: status %d without %q: %s", name, code, want, log)
			}
		}
	}
}

// The settings of the workload API's listener come from a flag and a variable, and get
// the checks of those of the worker API.
func TestWorkloadAPISettings(t *testing.T) {
	t.Parallel()

	const (
		worker     = "https://worker-api.example.test"
		supervisor = "https://workload-api.example.test"
	)

	given := map[string]string{
		workerAPIOriginEnv: worker, workloadAPIOriginEnv: supervisor,
		workloadAPIAddressesEnv: "192.0.2.1,192.0.2.2", workloadAPIPortEnv: "1234",
	}

	cfg, err := loadWithEnv([]string{testDataDirFlag}, given)
	if err != nil || cfg.server.WorkloadAPIOrigin != supervisor || cfg.server.WorkloadAPIPort != 1234 ||
		!slices.Equal(cfg.server.WorkloadAPIAddresses, []string{"192.0.2.1", "192.0.2.2"}) ||
		cfg.server.WorkerAPIPort != defaultWorkerAPIPort {
		t.Errorf("variables: %+v, %v", cfg.server, err)
	}

	cfg, err = loadWithEnv([]string{
		testDataDirFlag, "--workload-api-port=99", "--workload-api-address=::1",
	}, given)
	if err != nil || cfg.server.WorkloadAPIPort != 99 ||
		!slices.Equal(cfg.server.WorkloadAPIAddresses, []string{"::1"}) {
		t.Errorf("flags: %+v, %v", cfg.server, err)
	}

	cfg, err = loadWithEnv([]string{testDataDirFlag}, nil)
	if err != nil || cfg.server.WorkloadAPIPort != 9441 || cfg.server.WorkloadAPIOrigin != "" ||
		!slices.Equal(cfg.server.WorkloadAPIAddresses, []string{"127.0.0.1", "::1"}) {
		t.Errorf("defaults: %+v, %v", cfg.server, err)
	}

	for args, want := range map[string]string{
		"--workload-api-origin=http://example.test":    "server.workload_api_origin",
		"--workload-api-origin=https://example.test/a": "server.workload_api_origin",
		"--workload-api-address=example.test":          "server.workload_api_addresses",
	} {
		_, err := loadWithEnv([]string{testDataDirFlag, args}, nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", args, err)
		}
	}
}
