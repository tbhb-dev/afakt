// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// errTLS marks a case that TLS itself must refuse, before any later check.
var errTLS = errors.New("refused by TLS")

// refused reports whether err is the refusal that want names.
func refused(err, want error) bool {
	if errors.Is(want, errTLS) {
		return err != nil && !errors.Is(err, ErrNegotiation) &&
			strings.Contains(err.Error(), "TLS: ")
	}

	return errors.Is(err, want)
}

func tls12(c *tls.Config)     { c.MinVersion, c.MaxVersion = tls.VersionTLS12, tls.VersionTLS12 }
func classical(c *tls.Config) { c.CurvePreferences = []tls.CurveID{tls.X25519} }
func noALPN(c *tls.Config)    { c.NextProtos = nil }
func unchanged(*tls.Config)   {}

// must stops a helper that can't build its fixture. It panics, because
// nilaway doesn't see that t.Fatal ends a test.
func must[T any](value T, err error) T { //nolint:ireturn // The caller's own type.
	if err != nil {
		panic(err)
	}

	return value
}

// pair returns both ends of a loopback connection.
func pair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()

	listener := must(new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0"))

	client := must(new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String()))
	server := must(listener.Accept())

	t.Cleanup(func() { _, _, _ = listener.Close(), client.Close(), server.Close() })

	return client, server
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func credentials(t *testing.T) (*Host, Guest) {
	t.Helper()

	host, guest, err := New()
	if err != nil {
		panic(err)
	}

	return host, guest
}

func accept(ctx context.Context, host *Host, conn net.Conn) <-chan error {
	done := make(chan error, 1)

	go func() {
		_, err := host.Accept(ctx, conn)
		done <- err
	}()

	return done
}

// guestConfig is the guest's TLS settings written out by hand.
func guestConfig(guest Guest) *tls.Config {
	var config tls.Config

	config.MinVersion = tls.VersionTLS13
	config.NextProtos = []string{"h2"}
	config.RootCAs = x509.NewCertPool()
	config.RootCAs.AddCert(must(x509.ParseCertificate(guest.Certificate)))
	config.ServerName = "guestconn.afakt.internal"

	return &config
}

// rawGuest lets a test weaken one TLS setting or send another connection's
// proof. It returns the proof that it sent.
func rawGuest(
	t *testing.T, guest Guest, conn net.Conn, weaken func(*tls.Config), replay []byte,
) ([]byte, error) {
	t.Helper()

	config := guestConfig(guest)
	weaken(config)
	secured := tls.Client(conn, config)

	err := secured.HandshakeContext(t.Context())
	if err != nil {
		return nil, fmt.Errorf("handshake: %w", err)
	}

	state := secured.ConnectionState()
	mac := hmac.New(sha256.New, guest.Token[:])
	_, _ = mac.Write(must(state.ExportKeyingMaterial("EXPORTER-afakt-guestconn-v1", nil, 32)))

	proof := mac.Sum(nil)
	if replay != nil {
		proof = replay
	}

	must(secured.Write(proof))

	_, err = io.ReadFull(secured, make([]byte, 1))

	return proof, errors.Join(err)
}

func TestHostRefusesGuest(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		weaken func(*tls.Config)
		replay []byte
		want   error
	}{
		"honest":         {unchanged, nil, nil},
		"wrong proof":    {unchanged, make([]byte, sha256.Size), ErrProof},
		"TLS 1.2":        {tls12, nil, errTLS},
		"classical only": {classical, nil, ErrNegotiation},
		"no ALPN":        {noALPN, nil, ErrNegotiation},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			host, guest := credentials(t)
			client, server := pair(t)
			done := accept(t.Context(), host, server)
			_, err := rawGuest(t, guest, client, test.weaken, test.replay)

			peer := <-done
			if !refused(peer, test.want) || (err == nil) != (test.want == nil) {
				t.Fatalf("host: %v, guest: %v", peer, err)
			}
		})
	}
}

func TestProofFromAnotherConnection(t *testing.T) {
	t.Parallel()

	host, guest := credentials(t)
	client, server := pair(t)
	done := accept(t.Context(), host, server)
	proof, err := rawGuest(t, guest, client, unchanged, nil)
	check(t, errors.Join(err, <-done))

	client, server = pair(t)
	done = accept(t.Context(), host, server)

	_, err = rawGuest(t, guest, client, unchanged, proof)

	peer := <-done
	if !errors.Is(peer, ErrProof) || err == nil {
		t.Fatalf("host: %v, guest: %v", peer, err)
	}
}

func TestGuestRefusesHost(t *testing.T) {
	t.Parallel()

	// A host written out by hand, with the real host's key.
	host, guest := credentials(t)
	other, _ := credentials(t)

	impostor := func(c *tls.Config) { c.Certificates = []tls.Certificate{other.certificate} }

	cases := map[string]struct {
		weaken func(*tls.Config)
		answer byte
		want   error
	}{
		"honest":            {unchanged, 1, nil},
		"refusal byte":      {unchanged, 0, ErrAnswer},
		"TLS 1.2":           {tls12, 1, errTLS},
		"wrong certificate": {impostor, 1, errTLS},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var config tls.Config

			config.MinVersion = tls.VersionTLS13
			config.Certificates = []tls.Certificate{host.certificate}
			config.NextProtos = []string{"h2"}
			test.weaken(&config)

			client, server := pair(t)

			go func() {
				secured := tls.Server(server, &config)
				defer func() { _ = secured.Close() }()

				_, err := io.ReadFull(secured, make([]byte, sha256.Size))
				if err == nil {
					_, _ = secured.Write([]byte{test.answer})
				}
			}()

			_, err := guest.Connect(t.Context(), client)
			if !refused(err, test.want) {
				t.Fatalf("guest: %v, want %v", err, test.want)
			}
		})
	}
}

func TestStalledPeer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		host, guest := credentials(t)
		start := time.Now()
		// One guest says nothing, and one finishes TLS and sends no proof.
		silent, silentServer := net.Pipe()
		silentDone := accept(t.Context(), host, silentServer)
		mute, muteServer := net.Pipe()
		muteDone := accept(t.Context(), host, muteServer)
		check(t, tls.Client(mute, guestConfig(guest)).HandshakeContext(t.Context()))

		client, server := net.Pipe()
		honest := accept(t.Context(), host, server)
		must(guest.Connect(t.Context(), client))
		check(t, <-honest)

		if waited := time.Since(start); waited != 0 {
			t.Errorf("the honest guest waited %v", waited)
		}

		for _, done := range []<-chan error{silentDone, muteDone} {
			err, took := <-done, time.Since(start)
			if took != 4*time.Second || !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("stalled guest ended after %v: %v", took, err)
			}
		}

		_, err := silent.Read(make([]byte, 1))
		if !errors.Is(err, io.EOF) {
			t.Errorf("stalled connection wasn't closed: %v", err)
		}
	})
}

func TestTokenIsMasked(t *testing.T) {
	t.Parallel()

	host, guest := credentials(t)
	encoded := string(must(json.Marshal(guest.Token)))
	raw := fmt.Sprintf("%d", [32]byte(guest.Token))[1:20]
	printed := fmt.Sprintf("%v %#v %x %+v %#v %s", guest, guest, guest.Token, host, *host, encoded)

	if strings.Contains(printed, raw) || !strings.Contains(encoded, "[guest token]") {
		t.Errorf("token shows in %s", printed)
	}
}
