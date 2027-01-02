// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

const (
	afLoopbackFlag = "--af-api-address=" + loopbackV4
	afFreePortFlag = "--af-api-port=0"
)

func TestAFAPIBindFailureLeavesOtherListenersRunning(t *testing.T) {
	t.Parallel()

	busy, err := new(net.ListenConfig).Listen(t.Context(), "tcp", net.JoinHostPort(loopbackV4, "0"))
	if err != nil || busy == nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = busy.Close() }()

	server := newTestServer(t)
	server.start(append(server.workerAPIArgs(), afOriginFlag, afLoopbackFlag,
		"--af-api-port="+strconv.Itoa(portOf(t, busy.Addr())))...)

	status, body := doRequest(t, tcpClient(), http.MethodGet,
		"http://"+server.await(healthListener)+"/readyz")
	if status != http.StatusServiceUnavailable || !strings.Contains(body, `"af-api":false`) {
		t.Errorf("readiness after a bind failure: %d %s", status, body)
	}

	for _, address := range []string{server.address, server.workloads} {
		connection, err := new(net.Dialer).DialContext(
			t.Context(), "tcp", strings.TrimPrefix(address, "https://"),
		)
		if err != nil {
			t.Errorf("dial %s after the af API failed: %v", address, err)
		} else {
			_ = connection.Close()
		}
	}
}

func TestAFAPIDoesNotListenWithoutAnOrigin(t *testing.T) {
	t.Parallel()

	free, err := new(net.ListenConfig).Listen(t.Context(), "tcp", net.JoinHostPort(loopbackV4, "0"))
	if err != nil || free == nil {
		t.Fatal(err)

		return
	}

	address := free.Addr()

	err = free.Close()
	if err != nil {
		t.Fatal(err)
	}

	server := newTestServer(t)
	server.start("--secrets-key-file="+server.key, afLoopbackFlag,
		"--af-api-port="+strconv.Itoa(portOf(t, address)))

	_, body := doRequest(
		t,
		tcpClient(),
		http.MethodGet,
		"http://"+server.await(healthListener)+"/readyz",
	)
	if strings.Contains(body, `"af-api"`) {
		t.Errorf("readiness without an af origin: %s", body)
	}

	connection, err := new(net.Dialer).DialContext(t.Context(), "tcp", address.String())
	if err == nil {
		_ = connection.Close()

		t.Error("the af API port is open without an origin")
	}
}
