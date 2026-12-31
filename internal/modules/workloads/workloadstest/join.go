// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloadstest

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/admin"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

const (
	// joinTime is how long a test's join gets.
	joinTime = time.Minute
	// ownFolder lets only the test's user in.
	ownFolder = 0o700
)

// OwnUser returns a client of a Unix socket whose server runs as this user.
func OwnUser(t *testing.T, socket string) *sdk.Client {
	t.Helper()

	client, err := sdk.New(sdk.Config{
		Address: "", Socket: socket,
		CheckPeer: func(conn *net.UnixConn) error { return sockets.CheckPeer(conn) },
		Timeout:   joinTime, MaxAnswer: 0,
	})
	if err != nil || client == nil {
		t.Fatal(err)

		return new(sdk.Client) // For the nil analyzer.
	}

	return client
}

// Token makes a worker token through the server's API on the socket, and returns the
// string that a person pastes on the worker's computer.
func Token(t *testing.T, apiSocket string) string {
	t.Helper()

	transport := OwnUser(t, apiSocket)

	client, err := workers.NewClientWithResponses(
		transport.URL(),
		workers.WithHTTPClient(transport),
	)
	if err != nil || client == nil {
		t.Fatal(err)

		return ""
	}

	answer, err := client.CreateWorkerTokenWithResponse(t.Context())
	if err != nil || answer == nil || answer.JSON201 == nil {
		t.Fatalf("create a worker token: %v", err)

		return "" // For the nil analyzer.
	}

	return answer.JSON201.Token
}

// Own returns the client of the worker's own API, on its socket.
func Own(t *testing.T, workerSocket string) *admin.ClientWithResponses {
	t.Helper()

	transport := OwnUser(t, workerSocket)

	client, err := admin.NewClientWithResponses(transport.URL(), admin.WithHTTPClient(transport))
	if err != nil || client == nil {
		t.Fatal(err)

		return new(admin.ClientWithResponses) // For the nil analyzer.
	}

	return client
}

// Join joins a running worker to a running server as a person does: a worker token
// from the server's API goes to the worker's own API. It returns the worker's ID.
func Join(t *testing.T, apiSocket, workerSocket, name string) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), joinTime)
	defer cancel()

	answer, err := Own(t, workerSocket).JoinServerWithResponse(ctx,
		admin.JoinRequest{JoinString: Token(t, apiSocket), Name: name})
	if err != nil || answer == nil || answer.JSON200 == nil || answer.JSON200.WorkerID == nil {
		t.Fatalf("join %s: %v", name, err)

		return ""
	}

	return *answer.JSON200.WorkerID
}

// Folder returns a path for a folder of a server or a worker, which isn't there yet
// and is short enough for a socket in it. The program makes it private, and the
// test's end deletes it.
func Folder(t *testing.T) string {
	t.Helper()

	// A test's own folder is too long for a socket. Windows may have no /tmp yet.
	root, err := filepath.Abs("/tmp")
	if err == nil {
		err = os.MkdirAll(root, ownFolder)
	}

	if err != nil {
		t.Fatal(err)
	}

	parent, err := os.MkdirTemp(root, "a") //nolint:usetesting // It has to be short.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(parent) })

	return filepath.Join(parent, "d")
}
