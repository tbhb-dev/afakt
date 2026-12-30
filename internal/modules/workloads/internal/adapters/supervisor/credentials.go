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
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

// The contract allows 32 tokens of 32768 characters each. Even with JSON
// escapes, a valid answer fits in this buffer.
const maxCredentials = 8 << 20

var (
	errCredentialAnswer  = errors.New("the server returned an invalid credentials answer")
	errLinkPath          = errors.New("the claimed start needs an absolute path to link.sock")
	errCredentialLink    = errors.New("get the claimed start's credentials from link.sock")
	errCredentialRefused = errors.New("the server refused the claimed start's credentials")
)

func credentials(
	ctx context.Context,
	socket string,
	claim workloads.Claim,
) ([]handover.Credential, error) {
	const requestLimit = 10 * time.Second

	if !filepath.IsAbs(socket) {
		return nil, errLinkPath
	}

	transport := credentialsTransport(socket)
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
		cause := context.Cause(ctx)
		if cause != nil {
			return nil, fmt.Errorf("get the claimed start's credentials: %w", cause)
		}

		return nil, errCredentialLink
	}

	defer func() { _ = answer.Body.Close() }()

	return decodeCredentialResponse(answer)
}

func decodeCredentialResponse(answer *http.Response) ([]handover.Credential, error) {
	if answer.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"%w (HTTP %d)", errCredentialRefused, answer.StatusCode,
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

//nolint:forbidigo // One Unix socket request with explicit lifecycle limits.
func credentialsTransport(socket string) *http.Transport {
	//nolint:forbidigo // One Unix socket request with a bounded answer.
	transport := new(http.Transport)
	transport.Protocols = new(http.Protocols)
	transport.Protocols.SetUnencryptedHTTP2(true)
	transport.DisableKeepAlives = true
	transport.DisableCompression = true

	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		//nolint:forbidigo // The supervisor returns link failure to the worker.
		var dialer net.Dialer

		conn, err := dialer.DialUnix(ctx, "unix", nil, &net.UnixAddr{Name: socket, Net: "unix"})
		if err != nil {
			return nil, fmt.Errorf("connect to link.sock: %w", err)
		}

		err = sockets.CheckPeer(conn, os.Geteuid(), sockets.Peer)
		if err != nil {
			_ = conn.Close()

			return nil, err
		}

		return conn, nil
	}

	return transport
}

// socketRequest uses the generated client's request without following redirects
// or buffering another copy of the credential answer.
type socketRequest struct{ http.RoundTripper }

func (r socketRequest) Do(request *http.Request) (*http.Response, error) {
	answer, err := r.RoundTrip(request)
	if err != nil {
		return nil, fmt.Errorf("send the credential request: %w", err)
	}

	return answer, nil
}

func takeCredentials(data []byte) ([]handover.Credential, error) {
	const maxEntries = 32

	var answer workload.Credentials

	err := json.Unmarshal(data, &answer, json.RejectUnknownMembers(true))
	if err != nil ||
		answer.Credentials == nil || len(answer.Credentials) > maxEntries {
		return nil, errCredentialAnswer
	}

	defer clear(answer.Credentials)

	credentials := make([]handover.Credential, 0, len(answer.Credentials))

	for index, entry := range answer.Credentials {
		err = checkCredential(index+1, entry)
		if err != nil {
			return nil, err
		}

		if entry.Kind != workloads.GitHubTokenKind {
			continue
		}

		credentials = append(
			credentials,
			handover.Credential{
				Name:  entry.Name,
				Kind:  entry.Kind,
				Token: handover.NewToken(string(entry.Token)),
			},
		)
	}

	return credentials, nil
}

// checkCredential refuses an entry of an answer that's outside the API's limits. The
// error names the entry by its number alone, and never a part of it.
func checkCredential(number int, entry workload.Credential) error {
	const maxName, maxKind, maxToken = 63, 64, 32768

	nameLength := utf8.RuneCountInString(entry.Name)
	if nameLength == 0 || nameLength > maxName {
		return fmt.Errorf(
			"credential entry %d has an invalid name: %w", number, errCredentialAnswer,
		)
	}

	tokenLength := utf8.RuneCountInString(string(entry.Token))
	if utf8.RuneCountInString(entry.Kind) > maxKind || tokenLength == 0 || tokenLength > maxToken {
		return fmt.Errorf(
			"credential entry %d has an invalid token or kind: %w", number, errCredentialAnswer,
		)
	}

	return nil
}
