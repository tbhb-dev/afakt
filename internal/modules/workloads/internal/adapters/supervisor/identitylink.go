// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// The identity's own way to the workload API: one connection, which it opens again whenever it breaks, and the requests
// for tokens on it.

import (
	"context"
	"crypto/tls"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

const (
	// maxTokenAnswer is the most bytes of an answer of POST /v1/token.
	maxTokenAnswer = 64 << 10
	// maxLifetime is the longest lifetime of a token that an answer can have, as the API's schema says.
	maxLifetime = 24 * time.Hour
)

// None of these quotes a token or an answer.
var (
	errNoAnswer = errors.New("the server didn't answer")
	errRefused  = errors.New("the server refused the supervisor's token")
	errAnswer   = errors.New("the server's answer isn't one to a request for tokens")
	errStatus   = errors.New("the server refused the request for tokens")
)

// linking is the connection to the server, as [Identity.Run] keeps it.
type linking struct {
	conn    *serverConn // Nil without a connection.
	dialing chan dialed // Nil while no dial runs.
	// lost receives when a connection may have broken.
	lost chan struct{}
	// at is the earliest time of the next dial, and wait the time to the one after that.
	at, wait time.Duration
	// lasted is how long the connection before lasted, and spoiled that its last request came to nothing. The server
	// ends a connection on which it has only refused.
	lasted  time.Duration
	spoiled bool
	failed  bool // A dial since the last connection, so the server was away.
}

func newLinking() linking {
	return linking{
		conn: nil, dialing: nil, lost: make(chan struct{}, 1), at: 0, wait: firstDial,
		lasted: steady, spoiled: false, failed: false,
	}
}

// serverConn is a connection to a server that has proven who it is, against the bundle and for the address here.
type serverConn struct {
	raw    net.Conn
	client *http.ClientConn
	origin string
	bundle spiffe.Bundle
	made   time.Duration
}

func (c *serverConn) close() {
	_ = c.raw.Close() // First, so that a network that's gone doesn't hold the goodbye back.
	_ = c.client.Close()
}

type dialed struct {
	conn *serverConn
	err  error
}

func (l *linking) broken() bool { return l.conn != nil && l.conn.client.Err() != nil }

func (l *linking) close() {
	if l.conn != nil {
		l.conn.close()
		l.conn = nil
	}
}

// drop ends the connection, if there is one, and sets the time of the next dial.
func (l *linking) drop(now time.Duration) {
	if l.conn == nil {
		return
	}

	l.lasted = now - l.conn.made
	if l.lasted >= steady {
		l.wait = firstDial
	}

	l.close()
	l.later(now)
}

func (l *linking) later(now time.Duration) {
	l.at, l.wait = now+l.wait, min(dialGrowth*l.wait, maxDial)
}

// dial starts to connect, if there's no connection, none on its way, and it's time.
func (l *linking) dial(
	ctx context.Context, config IdentityConfig, origin string, bundle spiffe.Bundle,
	now time.Duration,
) {
	if l.conn != nil || l.dialing != nil || now < l.at {
		return
	}

	into := make(chan dialed)
	l.dialing = into

	go func() {
		conn, err := config.open(ctx, origin, bundle, l.lost)
		select {
		case into <- dialed{conn: conn, err: err}:
		case <-ctx.Done():
			if conn != nil {
				conn.close()
			}
		}
	}()
}

// arrived takes what a dial came to. It says whether the connection starts the waits over: one does if the server was
// away, or if the one before it lasted and the server answered on it. A server that refuses each request and ends its
// connection starts nothing over. It returns why a dial failed, once for each outage.
func (l *linking) arrived(
	got dialed, origin string, bundle spiffe.Bundle, now time.Duration,
) (bool, error) {
	l.dialing = nil

	if got.err != nil {
		l.later(now)

		if l.failed {
			return false, nil
		}

		l.failed = true

		return false, got.err
	}

	// The authority or the address changed during the handshake.
	if got.conn.origin != origin || !sameAuthorities(got.conn.bundle, bundle) {
		got.conn.close()

		return false, nil
	}

	over := l.failed || l.lasted >= steady && !l.spoiled
	got.conn.made, l.conn, l.failed, l.spoiled = now, got.conn, false, false

	return over, nil
}

// open connects to the server, and checks who's at the other end before it sends anything.
func (c IdentityConfig) open(
	ctx context.Context, origin string, bundle spiffe.Bundle, lost chan<- struct{},
) (*serverConn, error) {
	address, err := serverlink.Access{Origin: origin, Bundle: bundle, LLM: nil, API: nil}.Address()
	if err != nil {
		return nil, err
	}

	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("read the server's address: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, dialLimit)
	defer cancel()

	raw, err := c.Dial(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}

	config := spiffe.ClientConfig(func() spiffe.Bundle { return bundle }, nil)
	config.ServerName = host
	secured := tls.Client(raw, config)

	err = secured.HandshakeContext(ctx)
	if err != nil {
		_ = raw.Close()

		return nil, fmt.Errorf("check the server: %w", err)
	}

	client, err := c.Connect(ctx, secured)
	if err != nil {
		_ = raw.Close()

		return nil, err
	}

	client.SetStateHook(func(changed *http.ClientConn) {
		if changed.Err() != nil {
			select {
			case lost <- struct{}{}:
			default:
			}
		}
	})

	return &serverConn{raw: raw, client: client, origin: origin, bundle: bundle, made: 0}, nil
}

// flight is one request for a token.
type flight struct {
	sent   time.Duration
	cancel context.CancelFunc
	got    chan answer // It has room for the answer, so that a flight that nobody waits for ends.
}

func (f *flight) answered() <-chan answer {
	if f == nil {
		return nil
	}

	return f.got
}

// answer is what a request for a token came to.
type answer struct {
	audience workload.Audience
	token    serverlink.Token
	bundle   spiffe.Bundle
	err      error
}

// send asks the server for a new token of one audience, on the connection there is.
func (i *Identity) send(
	ctx context.Context,
	now time.Duration,
	audience workload.Audience,
) *flight {
	ctx, cancel := context.WithCancel(ctx)
	made := &flight{sent: now, cancel: cancel, got: make(chan answer, 1)}
	conn, token, bundle, origin := i.link.conn.client, i.token, i.bundle, i.origin

	go func() {
		got := requestToken(ctx, doer{conn}, Grant{
			Token: serverlink.Token{Value: token, Left: 0}, Bundle: bundle, Origin: origin,
		}, audience)
		made.got <- got
	}()

	return made
}

// requestToken sends one request with the token of with, to its origin.
func requestToken(
	ctx context.Context, conn workload.HttpRequestDoer, with Grant, audience workload.Audience,
) answer {
	none := answer{
		audience: audience, token: serverlink.Token{Value: spiffe.Secret{}, Left: 0},
		bundle: spiffe.Bundle{}, err: errNoAnswer,
	}

	client, err := workload.NewClient(with.Origin, workload.WithHTTPClient(conn))
	if err != nil {
		return none
	}

	response, err := client.IssueWorkloadTokens(ctx,
		workload.TokenRequest{Audiences: &[]workload.Audience{audience}, CertificateRequest: nil},
		func(_ context.Context, request *http.Request) error {
			request.Header.Set("Authorization", "Bearer "+with.Token.Value.Reveal())

			return nil
		})
	if err != nil {
		return none // Its text can have bytes of the answer.
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxTokenAnswer))
	if err != nil {
		return none
	}

	return readAnswer(response.StatusCode, body, with, audience)
}

// readAnswer is what an answer of the server says about a request for a token.
func readAnswer(status int, body []byte, asked Grant, audience workload.Audience) answer {
	got := answer{
		audience: audience, token: serverlink.Token{Value: spiffe.Secret{}, Left: 0},
		bundle: spiffe.Bundle{}, err: nil,
	}

	switch {
	case status == http.StatusOK:
		got.token, got.bundle, got.err = readTokens(body, asked, audience)
	case status == http.StatusUnauthorized:
		got.err = errRefused
	case status == http.StatusForbidden && saysEnded(body):
		got.err = ErrInstanceEnded
	default:
		got.err = fmt.Errorf("%w with status %d", errStatus, status)
	}

	return got
}

// saysEnded says whether a refusal means that the instance is over. The workload API answers InstanceNotCurrent for an
// instance that has ended or has a newer one.
func saysEnded(body []byte) bool {
	var problem workload.Error

	err := json.Unmarshal(body, &problem)
	if err != nil {
		return false
	}

	switch problem.Code {
	case "InstanceEnded", "InstanceSuperseded", "InstanceNotCurrent":
		return true
	default:
		return false
	}
}

// readTokens takes the one token and the trust bundle out of an answer.
func readTokens(
	body []byte, asked Grant, audience workload.Audience,
) (serverlink.Token, spiffe.Bundle, error) {
	var (
		said workload.TokenAnswer
		none serverlink.Token
	)

	err := json.Unmarshal(body, &said)
	if err != nil || len(said.Tokens) != 1 || said.Tokens[0].Audience != audience {
		return none, spiffe.Bundle{}, errAnswer
	}

	bundle, err := spiffe.ParseBundle(asked.Bundle.TrustDomain(), said.TrustBundle)
	if err != nil {
		return none, spiffe.Bundle{}, errAnswer
	}

	seconds := said.Tokens[0].ExpiresInSeconds
	if seconds < 1 || seconds > int(maxLifetime/time.Second) {
		return none, spiffe.Bundle{}, errAnswer
	}

	token := serverlink.Token{
		Value: spiffe.NewSecret(string(said.Tokens[0].Token)),
		Left:  time.Duration(seconds) * time.Second,
	}

	err = Grant{Token: token, Bundle: bundle, Origin: asked.Origin}.check()
	if err != nil {
		return none, spiffe.Bundle{}, errAnswer
	}

	return token, bundle, nil
}
