// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"log/slog"
	"net"
	"strconv"
	"strings"
	"testing"

	"go.temporal.io/server/temporal"
)

// takenStart is a start of Temporal while another program takes a port.
type takenStart struct {
	chosen [][]int // The ports of each try, in the order of temporal.DefaultServices.
	server *Server
	logs   string
	err    error
}

// startTaken starts Temporal, and takes the port of one service after each of the first
// times that the start chooses it, as another program does.
func startTaken(t *testing.T, service, times int) takenStart {
	t.Helper()

	var (
		logs strings.Builder
		got  takenStart
	)

	folder, log := t.TempDir(), slog.New(slog.NewTextHandler(&logs, nil))

	got.server, got.err = start(t.Context(), folder, func() ([]int, error) {
		ports, err := choosePorts(t.Context(), folder, log)
		if err == nil && len(got.chosen) < times {
			address := net.JoinHostPort(loopback, strconv.Itoa(ports[service]))

			other, failed := new(net.ListenConfig).Listen(t.Context(), "tcp", address)
			if failed != nil || other == nil {
				panic(failed) // The analyzer needs a terminating path.
			}

			t.Cleanup(func() { _ = other.Close() })
		}

		got.chosen = append(got.chosen, ports)

		return ports, err
	})
	got.logs = logs.String()

	return got
}

// triesAgain wants a running Temporal from the second try, which gave the frontend's
// port up only if that one was taken.
func triesAgain(t *testing.T, service int) {
	t.Helper()

	got := startTaken(t, service, 1)
	if got.err != nil || got.server == nil {
		panic(got.err) // The analyzer needs a terminating path.
	}

	t.Cleanup(func() {
		err := got.server.Stop()
		if err != nil {
			t.Error(err)
		}
	})

	_, err := got.server.Client.CheckHealth(t.Context(), nil)
	if err != nil || len(got.chosen) != 2 {
		t.Fatalf("chose %v, then %v", got.chosen, err)
	}

	gaveUp := got.chosen[1][0] != got.chosen[0][0]
	warned := strings.Contains(got.logs, "Restart the workers")
	// The frontend's port is the first.
	if gaveUp != (service == 0) || warned != gaveUp {
		t.Errorf("chose %v\n%s", got.chosen, got.logs)
	}
}

// Safety: a port that another program takes between the choice and Temporal's listen
// doesn't crash the start (tbhb-dev/afakt#3342). The start tries again, and keeps the
// frontend's port unless that one is taken. When every try fails, it names the port.
func TestPortTakenBeforeStart(t *testing.T) {
	t.Parallel()

	for service, name := range temporal.DefaultServices {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			triesAgain(t, service)
		})
	}

	t.Run("every try", func(t *testing.T) {
		t.Parallel()

		got := startTaken(t, 1, portTries)
		if got.server != nil || got.err == nil || len(got.chosen) != portTries {
			t.Fatalf("chose %v, then %v", got.chosen, got.err)
		}

		port := net.JoinHostPort(loopback, strconv.Itoa(got.chosen[portTries-1][1]))
		if !strings.Contains(got.err.Error(), port) {
			t.Errorf("no %s in %v", port, got.err)
		}
	})
}
