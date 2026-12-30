// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

// The contract allows 32 tokens of 4096 characters each. Even with JSON
// escapes, a valid answer fits in this buffer.
const maxCredentials = 1 << 20

var errCredentialAnswer = errors.New("the server returned an invalid credentials answer")

func credentials(
	ctx context.Context,
	socket string,
	claim workloads.Claim,
) ([]handover.Credential, error) {
	const requestLimit = 10 * time.Second

	if !filepath.IsAbs(socket) {
		return nil, errors.New("the claimed start needs an absolute path to link.sock")
	}

	transport := new(
		http.Transport,
	) //nolint:forbidigo // A single Unix-socket request with explicit limits.
	transport.Protocols = new(http.Protocols)
	transport.Protocols.SetUnencryptedHTTP2(true)
	transport.DisableKeepAlives = true
	transport.DisableCompression = true
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		var dialer net.Dialer

		conn, err := dialer.DialUnix(ctx, "unix", nil, &net.UnixAddr{Name: socket, Net: "unix"})
		if err != nil {
			return nil, err
		}

		if err = sockets.CheckPeer(conn, os.Geteuid(), sockets.Peer); err != nil {
			_ = conn.Close()

			return nil, err
		}

		return conn, nil
	}
	defer transport.CloseIdleConnections()

	client, err := workload.NewClient(
		"http://afakt",
		workload.WithHTTPClient(socketRequest{transport}),
	)
	if err != nil {
		return nil, fmt.Errorf("make the credentials client: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, requestLimit)
	defer cancel()

	answer, err := client.GetStartCredentials(
		ctx,
		claim.StartID,
		&workload.GetStartCredentialsParams{
			Id: claim.WorkerID, Run: int(claim.Run), Reservation: int(claim.Reservation),
		},
	)
	if err != nil {
		// The transport error can contain the address or invalid response bytes.
		if cause := context.Cause(ctx); cause != nil {
			return nil, fmt.Errorf("get the claimed start's credentials: %w", cause)
		}

		return nil, errors.New("get the claimed start's credentials from link.sock")
	}

	defer func() { _ = answer.Body.Close() }()

	if answer.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"the server refused the claimed start's credentials (HTTP %d)",
			answer.StatusCode,
		)
	}

	media, _, _ := mime.ParseMediaType(answer.Header.Get("Content-Type"))
	if media != "application/json" {
		return nil, errCredentialAnswer
	}

	buffer := make([]byte, maxCredentials+1)
	defer clear(buffer)

	count, err := io.ReadFull(answer.Body, buffer)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, errCredentialAnswer
	}

	return takeCredentials(buffer[:count])
}

// socketRequest uses the generated client's request without following redirects
// or buffering another copy of the credential answer.
type socketRequest struct{ http.RoundTripper }

func (r socketRequest) Do(request *http.Request) (*http.Response, error) {
	return r.RoundTrip(request)
}

func takeCredentials(data []byte) ([]handover.Credential, error) {
	const maxEntries = 32
	var answer workload.WorkloadCredentials
	if err := json.Unmarshal(data, &answer, json.RejectUnknownMembers(true)); err != nil ||
		answer.Credentials == nil || len(answer.Credentials) > maxEntries {
		return nil, errCredentialAnswer
	}

	defer clear(answer.Credentials)

	credentials := make([]handover.Credential, 0, len(answer.Credentials))

	for index, entry := range answer.Credentials {
		if entry.Name == "" {
			return nil, fmt.Errorf("credential %d has no name: %w", index+1, errCredentialAnswer)
		}

		if !entry.Kind.Valid() || entry.Token == "" {
			return nil, fmt.Errorf(
				"credential %q has a missing token or an unsupported kind: %w",
				entry.Name,
				errCredentialAnswer,
			)
		}

		credentials = append(
			credentials,
			handover.Credential{Name: entry.Name, Token: handover.NewToken(string(entry.Token))},
		)
	}

	return credentials, nil
}
