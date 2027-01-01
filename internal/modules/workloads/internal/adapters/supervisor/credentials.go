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
	"path/filepath"
	"regexp"
	"time"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadfaults "go.tbhb.dev/afakt/internal/modules/workloads/faults"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/retry"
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

type credentialAnswer struct {
	brokered []handover.Credential
	env      []string
}

var placeholderValue = regexp.MustCompile(`^[A-Za-z0-9_]{1,128}$`)

// The time for a worker that has taken a boot over to report to the server, which
// the guest's minute to sign in has room for. The tries outlast it.
const (
	reportLimit = 30 * time.Second
	reportTries = 60
)

// claimCredentials asks for the credentials of the boot's claim. A later run of the
// worker can take the boot over before the server has saved that run, and until
// then the server refuses it, and after that the run before. So a refusal of a boot
// that was taken over is asked again, with the newest run.
func claimCredentials(
	ctx context.Context, instance vmprovider.Boot,
) (credentialAnswer, error) {
	var answer credentialAnswer

	claim, away := instance.Claim, workloadfaults.CredentialDeliveryBreaks()
	limits := retry.Options{
		Operation: "supervisor.credentials", Subject: claim.InstanceID,
		Limit: reportLimit, Tries: reportTries, LongestWait: time.Second,
		Again: []faults.FailureMode{away},
	}

	err := retry.Retry(ctx, limits, func(ctx context.Context) error {
		got, err := credentials(ctx, instance.ServerSocket, claim)
		answer = got

		if !errors.Is(err, errCredentialRefused) || instance.TakenOver == nil {
			return err
		}

		run, taken := instance.TakenOver()
		if !taken {
			return err
		}

		claim.Run = run

		return faults.Wrap(away, claim.InstanceID, err)
	})

	return answer, err
}

func credentials(
	ctx context.Context,
	socket string,
	claim workloads.Claim,
) (credentialAnswer, error) {
	const requestLimit = 10 * time.Second

	if !filepath.IsAbs(socket) {
		return credentialAnswer{}, errLinkPath
	}

	transport := linkTransport(socket)
	defer transport.CloseIdleConnections()

	client, err := workload.NewClient(
		"http://afakt",
		workload.WithHTTPClient(socketRequest{transport}),
	)
	if err != nil {
		return credentialAnswer{}, fmt.Errorf("make the credentials client: %w", err)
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
			return credentialAnswer{}, fmt.Errorf(
				"get the claimed instance's credentials: %w", cause,
			)
		}

		return credentialAnswer{}, errCredentialLink
	}

	defer func() { _ = answer.Body.Close() }()

	return decodeCredentialResponse(answer)
}

func decodeCredentialResponse(answer *http.Response) (credentialAnswer, error) {
	if answer.StatusCode != http.StatusOK {
		return credentialAnswer{}, fmt.Errorf(
			"%w (HTTP %d)", errCredentialRefused, answer.StatusCode,
		)
	}

	media, _, _ := mime.ParseMediaType(answer.Header.Get("Content-Type"))
	if media != "application/json" {
		return credentialAnswer{}, errCredentialAnswer
	}

	buffer := make([]byte, maxCredentials+1)
	defer clear(buffer)

	count, err := io.ReadFull(answer.Body, buffer)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		return credentialAnswer{}, errCredentialAnswer
	}

	return takeCredentials(buffer[:count])
}

//nolint:forbidigo // One Unix socket request with explicit lifecycle limits.
func linkTransport(socket string) *http.Transport {
	transport := new(http.Transport)
	transport.Protocols = new(http.Protocols)
	transport.Protocols.SetUnencryptedHTTP2(true)
	transport.DisableKeepAlives = true
	transport.DisableCompression = true

	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		conn, err := sockets.Dial(ctx, socket)
		if err != nil {
			return nil, fmt.Errorf("connect to link.sock: %w", err)
		}

		err = sockets.CheckPeer(conn)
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

func takeCredentials(data []byte) (credentialAnswer, error) {
	const maxEntries = 32

	var answer workload.Credentials

	err := json.Unmarshal(data, &answer, json.RejectUnknownMembers(true))
	if err != nil ||
		answer.Credentials == nil || len(answer.Credentials) > maxEntries {
		return credentialAnswer{}, errCredentialAnswer
	}

	defer clear(answer.Credentials)

	got := credentialAnswer{
		brokered: make([]handover.Credential, 0, len(answer.Credentials)),
		env:      nil,
	}
	seen := make(map[string]bool)

	for index, entry := range answer.Credentials {
		err = checkCredential(index, entry)
		if err != nil {
			return credentialAnswer{}, err
		}

		if entry.Kind != workloads.GitHubTokenKind {
			continue
		}

		got.env, err = appendPlaceholder(got.env, seen, entry.Placeholder)
		if err != nil {
			return credentialAnswer{}, err
		}

		got.brokered = append(
			got.brokered,
			handover.Credential{
				Name:  entry.Name,
				Kind:  entry.Kind,
				Token: handover.NewToken(string(entry.Token)),
			},
		)
	}

	return got, nil
}

func checkCredential(index int, entry workload.Credential) error {
	const maxName, maxKind, maxToken = 63, 64, 32768

	if !credentialLength(entry.Name, maxName) {
		return fmt.Errorf(
			"credential entry %d has an invalid name: %w", index+1, errCredentialAnswer,
		)
	}

	if utf8.RuneCountInString(entry.Kind) > maxKind ||
		!credentialLength(string(entry.Token), maxToken) {
		return fmt.Errorf(
			"credential entry %d has an invalid token or kind: %w", index+1, errCredentialAnswer,
		)
	}

	return nil
}

func appendPlaceholder(
	env []string,
	seen map[string]bool,
	placeholder *workload.IssuedPlaceholder,
) ([]string, error) {
	if placeholder == nil {
		return env, nil
	}

	if !placeholderValue.MatchString(placeholder.Value) || len(placeholder.EnvNames) == 0 ||
		len(placeholder.EnvNames) > workloads.MaxPlaceholderEnvNames {
		return nil, errCredentialAnswer
	}

	for _, name := range placeholder.EnvNames {
		if !workloads.ValidPlaceholderEnvName(name) || seen[name] {
			return nil, errCredentialAnswer
		}

		seen[name] = true
		env = append(env, name+"="+placeholder.Value)
	}

	return env, nil
}

func credentialLength(value string, maxLength int) bool {
	length := utf8.RuneCountInString(value)

	return length > 0 && length <= maxLength
}
