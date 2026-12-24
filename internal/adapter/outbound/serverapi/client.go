// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package serverapi calls the API of the afakt server on this computer, through
// its Unix socket.
package serverapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"go.tbhb.dev/afakt/internal/support/errs"
	"go.tbhb.dev/afakt/internal/support/files"
	"go.tbhb.dev/afakt/internal/support/process"
)

const (
	shortLimit   = 10 * time.Second // For a request that waits for no person or vendor.
	prepareLimit = 2*time.Minute + 30*time.Second
	createLimit  = 3*time.Minute + 30*time.Second

	maxAnswer = 1 << 20
	maxList   = 16 << 20
)

// Client sends each request once, over a connection of its own.
type Client struct {
	socket  func() (string, error)
	uid     int // The user that the socket and the server have to belong to.
	peerUID func(fd uintptr) (int, error)
	open    func(context.Context) (net.Conn, error) // connect, except in a test.
}

// New returns a client. socket returns the path, or "" if there's none.
func New(socket func() (string, error)) *Client {
	client := &Client{socket: socket, uid: os.Geteuid(), peerUID: process.PeerUID, open: nil}
	client.open = client.connect

	return client
}

// call is one request, and the limits for its answer.
type call struct {
	method, path string
	body         []byte
	limit        time.Duration
	size         int64
	saves        bool // Without an answer, nobody knows whether the server saved it.
}

// do sends a request and decodes its answer. No error quotes the request, or an
// answer that the client can't read.
func (c *Client) do(ctx context.Context, ask call, answer any) error {
	late := "The afakt server took too long to answer. Its log can say why."
	if ask.saves {
		late += " It may have saved your request. Run this command again to find out."
	}

	ctx, cancel := context.WithTimeoutCause(ctx, ask.limit, coded("server-timeout", late))
	defer cancel()

	status, raw, err := c.send(ctx, ask)
	if err == nil {
		return decode(status, raw, answer)
	}

	if ctx.Err() != nil {
		return context.Cause(ctx) //nolint:wrapcheck // Ctrl+C has to stay an interruption.
	}

	return err
}

func (c *Client) send(ctx context.Context, ask call) (int, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, ask.method, "http://afakt"+ask.path,
		bytes.NewReader(ask.body))
	if err != nil {
		return 0, nil, fmt.Errorf("make the request: %w", err)
	}

	request.Header.Set("Content-Type", "application/json")

	conn, err := c.open(ctx)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = conn.Close() }()

	// Using the transport itself follows no redirect. It has no proxy, and repeats a
	// request only on a connection that had an earlier one.
	//nolint:exhaustruct_v5 // Go's defaults for the rest.
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext:       func(context.Context, string, string) (net.Conn, error) { return conn, nil },
	}

	response, err := transport.RoundTrip(request)
	if err == nil {
		defer func() { _ = response.Body.Close() }()

		raw, err := io.ReadAll(io.LimitReader(response.Body, ask.size))
		if err == nil {
			return response.StatusCode, raw, nil
		}
	}

	if ask.saves {
		return 0, nil, stopped(" before it answered, and it may have saved your request", " to find out")
	}

	return 0, nil, stopped(" before it answered", "")
}

// connect opens a connection to a server that runs as the client's own user. A
// request can hold a secret, so nothing is sent to anyone else.
func (c *Client) connect(ctx context.Context) (net.Conn, error) {
	path, err := c.socket()

	switch {
	case err != nil:
		return nil, fmt.Errorf("find the server's socket: %w", err)
	case path == "":
		return nil, unreachable(". The setting server.socket in the configuration names its socket")
	case !filepath.IsAbs(path):
		return nil, untrusted(path, "the path isn't absolute")
	}

	owner, err := files.SocketOwner(path)

	switch {
	case errors.Is(err, errors.ErrUnsupported):
		return nil, fmt.Errorf("check the server's socket: %w", err)
	case errors.Is(err, os.ErrInvalid):
		return nil, untrusted(path, "it's a link or isn't a socket")
	case err != nil:
		return nil, unreachable("")
	case owner != c.uid:
		return nil, untrusted(path, "it belongs to another user")
	}

	conn, err := new(net.Dialer).DialUnix(ctx, "unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, unreachable("")
	}

	// The file at the path can change after the check of its owner.
	if process.CheckPeer(conn, c.uid, c.peerUID) != nil {
		_ = conn.Close()

		return nil, untrusted(path, "the server there doesn't run as your user")
	}

	return conn, nil
}

// decode reads an answer. An error is an RFC 9457 problem document.
func decode(status int, raw []byte, answer any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))

	var problem struct {
		Code, Detail string
		Errors       []struct{ Field string }
	}

	failed := status < http.StatusOK || status >= http.StatusMultipleChoices
	if failed {
		answer = &problem
	} else {
		decoder.DisallowUnknownFields()
	}

	err := decoder.Decode(answer)
	if err == nil && !failed {
		return nil
	}

	if err != nil || problem.Code == "" {
		return coded("server-error", fmt.Sprintf("The afakt server gave an answer with status %d "+
			"that this command can't read. The server's log can say why.", status))
	}

	// A server's text must not control the terminal.
	words := strings.FieldsFunc(problem.Detail, unicode.IsControl)

	message := strings.Join(words, " ")

	for _, wrong := range problem.Errors {
		message += hints[problem.Code+" "+wrong.Field]
	}

	return coded(problem.Code, message+hints[problem.Code])
}

const profileHint = ". Name a profile as PROVIDER:NAME, such as claude-code:primary, or by its ID"

// hints says what to do about an answer, by its code, or by its code and the field
// that's wrong.
//
//nolint:gochecknoglobals // Go has no constant maps.
var hints = map[string]string{
	"profile-not-found":         profileHint,
	"id-prefix-mismatch":        profileHint,
	"invalid-request secret_id": ". Give one secret's whole ID, which starts with secret_",
}

func coded(code, message string) error { return &errs.CodeError{Code: code, Message: message} }

func stopped(how, why string) error {
	return coded("server-stopped", "The afakt server stopped"+how+". Start it in another terminal: "+
		"afakt server start. Then run this command again"+why+".")
}

func unreachable(more string) error {
	return coded("server-unreachable", "No afakt server answers on this computer. "+
		"Start one in another terminal: afakt server start"+more)
}

func untrusted(path, reason string) error {
	return coded("server-not-trusted", fmt.Sprintf("afakt doesn't use the socket %q, because %s. "+
		"Check server.socket in the configuration.", path, reason))
}
