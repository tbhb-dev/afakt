// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// errTLS marks a case that TLS itself must refuse, before any later check.
var errTLS = errors.New("refused by TLS")

// errortype has to know how the type is used.
var _ error = (*tls.CertificateVerificationError)(nil)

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

func keyPair(guest Guest) tls.Certificate {
	return must(tls.X509KeyPair(guest.ClientCertificate, guest.ClientKey))
}

// guestConfig is the guest's TLS settings written out by hand.
func guestConfig(guest Guest) *tls.Config {
	var config tls.Config

	config.MinVersion = tls.VersionTLS13
	config.NextProtos = []string{"h2"}
	config.RootCAs = x509.NewCertPool()
	config.RootCAs.AddCert(must(x509.ParseCertificate(guest.HostCertificate)))
	config.ServerName = "guestconn.afakt.internal"
	config.Certificates = []tls.Certificate{keyPair(guest)}

	return &config
}

// TestHostRefusesSettings weakens one TLS setting of an honest guest.
func TestHostRefusesSettings(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		weaken func(*tls.Config)
		want   error
	}{
		"honest":         {unchanged, nil},
		"TLS 1.2":        {tls12, errTLS},
		"classical only": {classical, ErrNegotiation},
		"no ALPN":        {noALPN, ErrNegotiation},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			host, guest := credentials(t)
			client, server := pair(t)
			done := accept(t.Context(), host, server)
			config := guestConfig(guest)
			test.weaken(config)
			_ = tls.Client(client, config).HandshakeContext(t.Context())

			err := <-done
			if !refused(err, test.want) {
				t.Fatalf("host: %v, want %v", err, test.want)
			}
		})
	}
}

// certify makes a certificate for key, like template but issued by parent,
// whose key is signer.
func certify(template, parent *x509.Certificate, key, signer *ecdsa.PrivateKey) *tls.Certificate {
	like, certificate := *template, new(tls.Certificate)
	like.SerialNumber = nil // a new one

	der := must(x509.CreateCertificate(rand.Reader, &like, parent, &key.PublicKey, signer))
	certificate.Certificate, certificate.PrivateKey = [][]byte{der}, key

	return certificate
}

// present does the guest's handshake with certificate, or with none. Left to
// itself, a TLS client sends only a certificate from an issuer that the server
// names, so this overrides its choice.
func present(t *testing.T, conn net.Conn, guest Guest, certificate *tls.Certificate) *tls.Conn {
	t.Helper()

	config := guestConfig(guest)
	config.Certificates = nil

	if certificate != nil {
		config.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			return certificate, nil
		}
	}

	secured := tls.Client(conn, config)
	check(t, secured.HandshakeContext(t.Context()))

	return secured
}

func unverified(err error) bool {
	_, ok := errors.AsType[*tls.CertificateVerificationError](err)

	return ok
}

func taken(err error) bool { return err == nil }

func missing(err error) bool {
	return err != nil && strings.Contains(err.Error(), "didn't provide a certificate")
}

func TestHostTakesOnlyItsGuest(t *testing.T) {
	t.Parallel()

	host, guest := credentials(t)
	_, other := credentials(t)
	own, others := keyPair(guest), keyPair(other)
	key, _ := own.PrivateKey.(*ecdsa.PrivateKey)
	fresh := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))

	for name, test := range map[string]struct {
		certificate *tls.Certificate // nil is none
		want        func(error) bool
	}{
		"the right one":      {&own, taken},
		"none":               {nil, missing},
		"another workload's": {&others, unverified},
		"the same key again": {certify(own.Leaf, own.Leaf, key, key), unverified},
		"certified by it":    {certify(own.Leaf, own.Leaf, fresh, key), unverified},
		"the host's own":     {&host.certificate, unverified},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client, server := pair(t)
			done := accept(t.Context(), host, server)
			secured := present(t, client, guest, test.certificate)

			err := <-done
			if !test.want(err) {
				t.Fatalf("host: %v", err)
			}

			if test.certificate == nil {
				_, err = secured.Read(make([]byte, 1))
				if err == nil || err.Error() != "remote error: tls: certificate required" {
					t.Errorf("guest: %v", err)
				}
			}
		})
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
		want   error
	}{
		"honest":            {unchanged, nil},
		"TLS 1.2":           {tls12, errTLS},
		"wrong certificate": {impostor, errTLS},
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

			go func() { _ = tls.Server(server, &config).HandshakeContext(t.Context()) }()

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
		// One guest says nothing, and so does one host.
		silent, silentServer := net.Pipe()
		silentDone := accept(t.Context(), host, silentServer)
		waiting, _ := net.Pipe()
		waitingDone := make(chan error, 1)

		go func() {
			_, err := guest.Connect(t.Context(), waiting)
			waitingDone <- err
		}()

		client, server := net.Pipe()
		honest := accept(t.Context(), host, server)
		must(guest.Connect(t.Context(), client))
		check(t, <-honest)

		if waited := time.Since(start); waited != 0 {
			t.Errorf("the honest guest waited %v", waited)
		}

		for _, done := range []<-chan error{silentDone, waitingDone} {
			err, took := <-done, time.Since(start)
			if took != 4*time.Second || !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("stalled peer ended after %v: %v", took, err)
			}
		}

		_, err := silent.Read(make([]byte, 1))
		if !errors.Is(err, io.EOF) {
			t.Errorf("stalled connection wasn't closed: %v", err)
		}
	})
}

func TestBrokenBootFiles(t *testing.T) {
	t.Parallel()

	half := func(data []byte) []byte { return data[:len(data)/2] }

	for name, damage := range map[string]func(*Guest){
		"host certificate": func(g *Guest) { g.HostCertificate = half(g.HostCertificate) },
		"two host certificates": func(g *Guest) {
			g.HostCertificate = append(g.HostCertificate, g.HostCertificate...)
		},
		"client certificate": func(g *Guest) { g.ClientCertificate = half(g.ClientCertificate) },
		"client key":         func(g *Guest) { g.ClientKey = half(g.ClientKey) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, guest := credentials(t)
			// A piece of the key's base64, after its first line's fixed start.
			secret := strings.Split(string(guest.ClientKey), "\n")[2]
			damage(&guest)

			client, server := pair(t)

			_, err := guest.Connect(t.Context(), client)
			if err == nil || strings.Contains(err.Error(), secret) {
				t.Fatalf("broken boot files: %v", err)
			}

			_, err = server.Read(make([]byte, 1))
			if !errors.Is(err, io.EOF) {
				t.Errorf("connection wasn't closed: %v", err)
			}
		})
	}
}

func TestPrivateKeyIsMasked(t *testing.T) {
	t.Parallel()

	_, guest := credentials(t)
	shows := map[string]func(any) string{
		"JSON": func(value any) string { return string(must(json.Marshal(value))) },
		"slog": func(value any) string {
			var out strings.Builder

			slog.New(slog.NewTextHandler(&out, nil)).Info("boot", "value", value)

			return out.String()
		},
	}

	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		shows[verb] = func(value any) string { return fmt.Sprintf(verb, value) }
	}

	for name, show := range shows {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// The middle of the key as it shows without a mask. Its start is
			// the same as the certificate's.
			bare := show([]byte(guest.ClientKey))
			secret := bare[len(bare)/2 : len(bare)/2+24]

			for what, value := range map[string]any{"key": guest.ClientKey, "guest": guest} {
				out := show(value)
				if !strings.Contains(out, "[guest private key]") || strings.Contains(out, secret) {
					t.Errorf("%s shows as %s", what, out)
				}
			}
		})
	}
}
