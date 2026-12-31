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
	errLinkPath          = errors.New("the claimed instance needs an absolute path to link.sock")
	errCredentialLink    = errors.New("get the claimed instance's credentials from link.sock")
	errCredentialRefused = errors.New("the server refused the claimed instance's credentials")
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

	transport := localTransport(dialLink(socket))
	defer transport.CloseIdleConnections()

	transport.DisableKeepAlives = true

	client, err := workload.NewClient(
		"http://afakt",
		workload.WithHTTPClient(socketRequest{transport}),
	)
	if err != nil {
		return nil, fmt.Errorf("make the credentials client: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, requestLimit)
	defer cancel()

	answer, err := client.GetInstanceCredentials(
		ctx,
		claim.InstanceID,
		&workload.GetInstanceCredentialsParams{
			Id: claim.WorkerID, Run: int(claim.Run), Reservation: int(claim.Reservation),
		},
	)
	if err != nil {
		// The transport error can contain the address or invalid response bytes.
		cause := context.Cause(ctx)
		if cause != nil {
			return nil, fmt.Errorf("get the claimed instance's credentials: %w", cause)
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

// localTransport speaks HTTP/2 without TLS on what dial returns, which is a socket of this computer. It has none of
// net/http's defaults.
//
//nolint:forbidigo // Only sockets of this computer, which have no faults.
func localTransport(dial func(context.Context) (net.Conn, error)) *http.Transport {
	transport := new(http.Transport)
	transport.Protocols = new(http.Protocols)
	transport.Protocols.SetUnencryptedHTTP2(true)
	transport.DisableCompression = true
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dial(ctx)
	}

	return transport
}

// dialLink connects to the server's socket, if the server there is this user's.
func dialLink(socket string) func(context.Context) (net.Conn, error) {
	return func(ctx context.Context) (net.Conn, error) {
		conn, err := sockets.Dial(ctx, socket)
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
	const maxEntries, maxName, maxKind, maxToken = 32, 63, 64, 32768

	var answer workload.Credentials

	err := json.Unmarshal(data, &answer, json.RejectUnknownMembers(true))
	if err != nil ||
		answer.Credentials == nil || len(answer.Credentials) > maxEntries {
		return nil, errCredentialAnswer
	}

	defer clear(answer.Credentials)

	credentials := make([]handover.Credential, 0, len(answer.Credentials))

	for index, entry := range answer.Credentials {
		if !credentialLength(entry.Name, maxName) {
			return nil, fmt.Errorf(
				"credential entry %d has an invalid name: %w", index+1, errCredentialAnswer,
			)
		}

		kindLength := utf8.RuneCountInString(entry.Kind)
		if kindLength > maxKind || !credentialLength(string(entry.Token), maxToken) {
			return nil, fmt.Errorf(
				"credential entry %d has an invalid token or kind: %w",
				index+1, errCredentialAnswer,
			)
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

func credentialLength(value string, maxLength int) bool {
	length := utf8.RuneCountInString(value)

	return length > 0 && length <= maxLength
}
