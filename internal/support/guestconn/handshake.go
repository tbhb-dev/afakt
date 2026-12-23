// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

const (
	// timeout bounds TLS and the proof together, on both ends.
	timeout  = 4 * time.Second
	protocol = "h2"
	// label names the proof's version, so a later one can't be confused with it.
	label    = "EXPORTER-afakt-guestconn-v1"
	accepted = byte(1)
)

var (
	// ErrNegotiation reports a connection without HTTP/2 or hybrid key exchange.
	ErrNegotiation = errors.New("guest connection needs ALPN h2 and X25519MLKEM768")
	// ErrProof reports a guest whose proof doesn't match this connection.
	ErrProof = errors.New("wrong guest connection proof")
	// ErrAnswer reports a host that didn't accept the proof.
	ErrAnswer = errors.New("guest connection proof not accepted")
)

// prover is one end's part of the proof.
type prover func(io.ReadWriter, []byte) error

// Accept authenticates a guest on a connection that the caller accepted. It
// blocks for up to 4 s, so run it in a goroutine of its own for each
// connection. On failure it closes conn.
func (h *Host) Accept(ctx context.Context, conn net.Conn) (*tls.Conn, error) {
	var config tls.Config

	config.MinVersion = tls.VersionTLS13
	config.Certificates = []tls.Certificate{h.certificate}
	config.NextProtos = []string{protocol}
	config.SessionTicketsDisabled = true

	return run(ctx, tls.Server(conn, &config), *h.token, checkProof)
}

// Connect authenticates the host on a connection that the caller dialed, and
// proves that this guest holds the token. It blocks for up to 4 s. On failure
// it closes conn.
func (g Guest) Connect(ctx context.Context, conn net.Conn) (*tls.Conn, error) {
	certificate, err := x509.ParseCertificate(g.Certificate)
	if err != nil {
		_ = conn.Close()

		return nil, fmt.Errorf("guest connection certificate: %w", err)
	}

	var config tls.Config

	config.MinVersion = tls.VersionTLS13
	config.RootCAs = x509.NewCertPool()
	config.RootCAs.AddCert(certificate)
	config.ServerName = serverName
	config.NextProtos = []string{protocol}
	config.SessionTicketsDisabled = true

	return run(ctx, tls.Client(conn, &config), g.Token, sendProof)
}

// run does TLS and then one end's part of the proof. No byte of the
// caller's protocol moves until both succeed.
func run(ctx context.Context, secured *tls.Conn, token Token, prove prover) (*tls.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Closing the connection ends every blocked read and write below.
	stop := context.AfterFunc(ctx, func() { _ = secured.NetConn().Close() })

	err := exchange(ctx, secured, token, prove)
	if !stop() {
		err = errors.Join(context.Cause(ctx), err)
	}

	if err != nil {
		_ = secured.NetConn().Close()

		return nil, fmt.Errorf("guest connection handshake: %w", err)
	}

	return secured, nil
}

func exchange(ctx context.Context, conn *tls.Conn, token Token, prove prover) error {
	err := conn.HandshakeContext(ctx)
	if err != nil {
		return fmt.Errorf("TLS: %w", err)
	}

	state := conn.ConnectionState()
	// Go's defaults offer the hybrid exchange but also accept classical ones.
	if state.NegotiatedProtocol != protocol || state.CurveID != tls.X25519MLKEM768 {
		return ErrNegotiation
	}

	exported, err := state.ExportKeyingMaterial(label, nil, sha256.Size)
	if err != nil {
		return fmt.Errorf("exporter: %w", err)
	}

	mac := hmac.New(sha256.New, token[:])
	_, _ = mac.Write(exported) // A hash never fails to write.

	return prove(conn, mac.Sum(nil))
}

func checkProof(conn io.ReadWriter, want []byte) error {
	got := make([]byte, len(want))

	_, err := io.ReadFull(conn, got)
	if err != nil {
		return fmt.Errorf("read proof: %w", err)
	}

	if !hmac.Equal(got, want) {
		return ErrProof
	}

	_, err = conn.Write([]byte{accepted})
	if err != nil {
		return fmt.Errorf("answer proof: %w", err)
	}

	return nil
}

func sendProof(conn io.ReadWriter, proof []byte) error {
	_, err := conn.Write(proof)
	if err != nil {
		return fmt.Errorf("send proof: %w", err)
	}

	var answer [1]byte

	_, err = io.ReadFull(conn, answer[:])
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAnswer, err)
	}

	if answer[0] != accepted {
		return ErrAnswer
	}

	return nil
}
