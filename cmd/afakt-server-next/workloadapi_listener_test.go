// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Never: a listener of the workload API that is weaker than it looks, or a server with
// half of what a worker needs.

package main

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

// The settings of the workload API's listener come from a flag and a variable, over
// the defaults.
func TestWorkloadAPISettings(t *testing.T) {
	t.Parallel()

	given := map[string]string{
		workerAPIOriginEnv:      "https://worker-api.example.test",
		workloadAPIOriginEnv:    "https://workload-api.example.test",
		workloadAPIAddressesEnv: "192.0.2.1,192.0.2.2", workloadAPIPortEnv: "1234",
	}
	flags := []string{testDataDirFlag(), "--workload-api-port=99", "--workload-api-address=::1"}

	for name, test := range map[string]struct {
		args      []string
		env       map[string]string
		origin    string
		addresses []string
		port      uint16
	}{
		"variables": {
			[]string{testDataDirFlag()},
			given, given[workloadAPIOriginEnv],
			[]string{"192.0.2.1", "192.0.2.2"},
			1234,
		},
		"flags": {flags, given, given[workloadAPIOriginEnv], []string{"::1"}, 99},
		"defaults": {
			[]string{testDataDirFlag()}, nil, "", bothLoopbacks(), defaultWorkloadAPIPort,
		},
	} {
		cfg, err := loadWithEnv(test.args, test.env)
		got := cfg.server

		if err != nil || got.WorkloadAPIOrigin != test.origin || got.WorkloadAPIPort != test.port ||
			!slices.Equal(got.WorkloadAPIAddresses, test.addresses) ||
			got.WorkerAPIPort != defaultWorkerAPIPort {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

// A setting of a wrong form stops the start, with its key.
func TestWorkloadAPIWrongSettings(t *testing.T) {
	t.Parallel()

	for flag, want := range map[string]string{
		"--workload-api-origin=http://example.test":    "server.workload_api_origin",
		"--workload-api-origin=https://example.test/a": "server.workload_api_origin",
		"--workload-api-address=example.test":          "server.workload_api_addresses",
	} {
		_, err := loadWithEnv([]string{testDataDirFlag(), flag}, nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", flag, err)
		}
	}
}

// countDials returns how many connections the client has opened so far.
func countDials(t *testing.T, client *http.Client) *atomic.Int32 {
	t.Helper()

	dials := new(atomic.Int32)

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("not an HTTP transport")

		return dials
	}

	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		dials.Add(1)

		return new(net.Dialer).DialContext(ctx, network, address)
	}

	return dials
}

// stays returns how long the server keeps a connection that sends no request, and so shows
// no token: only the TLS handshake and the start of HTTP/2.
func stays(t *testing.T, bundle spiffe.Bundle, address string) time.Duration {
	t.Helper()

	const startOfHTTP2 = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n\x00\x00\x00\x04\x00\x00\x00\x00\x00"

	config := spiffe.ClientConfig(func() spiffe.Bundle { return bundle }, nil)
	config.NextProtos = []string{"h2"}

	dialer := new(tls.Dialer)
	dialer.Config = config
	began := time.Now()

	conn, err := dialer.DialContext(t.Context(), "tcp", address)
	if err != nil || conn == nil {
		t.Fatal(err)

		return 0
	}

	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(began.Add(time.Minute))

	_, err = io.WriteString(conn, startOfHTTP2)
	if err != nil {
		t.Fatal(err)
	}

	_, _ = io.Copy(io.Discard, conn) // Until the server ends it.

	return time.Since(began)
}

// A connection without a valid token ends after 10 seconds at the workload API, whose
// proven ones last longer. The worker API keeps its shorter limit. The server's own end
// of the stranger's connection tells the time here.
func TestRemoteAPIIdleConnections(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	member := server.newHolder("holder")
	mine := member.claims("")
	bearer := "Bearer " + mine.token()
	worker, proven := member.held(), server.supervisor(member.token.bundle)
	workerDials, provenDials := countDials(t, worker), countDials(t, proven)

	// A body over the limit passes the check of the caller first, and changes nothing.
	ask := func() {
		server.must(worker, http.MethodGet, whoamiPath, nil)

		got, err := server.call(proven, http.MethodPost, tokenPath,
			certificateRequest(strings.Repeat("a", remoteAPIBody)), bearer)
		if err != nil || got.status != http.StatusRequestEntityTooLarge {
			t.Fatalf("a proven request: %s %v", got, err)
		}
	}

	ask()

	stayed := stays(t, member.token.bundle, strings.TrimPrefix(server.workloads, "https://"))
	if stayed > 15*time.Second {
		t.Errorf("a connection without a token stayed %s", stayed)
	}

	ask()

	if workerDials.Load() != 2 || provenDials.Load() != 1 {
		t.Errorf("after %s, the worker API has had %d connections, and the workload API %d",
			stayed, workerDials.Load(), provenDials.Load())
	}
}
