// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sdk_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdk "go.tbhb.dev/afakt/sdk/go"
)

// secure is a server over TLS with HTTP/2, which keeps its connections' ends.
type secure struct {
	address string
	trust   *tls.Config
	certs   []tls.Certificate

	mu       sync.Mutex
	conns    []net.Conn
	requests []*http.Request
}

type keeping struct {
	net.Listener
	s *secure
}

func (k keeping) Accept() (net.Conn, error) {
	conn, err := k.Listener.Accept()
	if err == nil {
		k.s.mu.Lock()
		k.s.conns = append(k.s.conns, conn)
		k.s.mu.Unlock()
	}

	return conn, err
}

func overTLS(t *testing.T, handler func(s *secure, w http.ResponseWriter, r *http.Request)) *secure {
	t.Helper()

	s := &secure{address: "", trust: nil, certs: nil, mu: sync.Mutex{}, conns: nil, requests: nil}
	server := httptest.NewUnstartedServer(
		http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			s.mu.Lock()
			s.requests = append(s.requests, request.Clone(context.Background()))
			s.mu.Unlock()

			handler(s, writer, request)
		}),
	)
	server.EnableHTTP2 = true
	server.Listener = keeping{server.Listener, s}
	server.StartTLS()
	t.Cleanup(server.Close)

	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())

	s.address, s.certs = server.URL, server.TLS.Certificates
	s.trust = &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots}

	return s
}

func (s *secure) seen() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]*http.Request(nil), s.requests...)
}

// cut closes each connection without a word of TLS or HTTP/2.
func (s *secure) cut() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, conn := range s.conns {
		_ = conn.Close()
	}
}

func ok(*secure, http.ResponseWriter, *http.Request) {}

// client returns a client of address with this TLS config.
func client(address string, config *tls.Config) *sdk.Client {
	made, err := sdk.New(sdk.Config{
		Address: address, Socket: "", CheckPeer: nil, TLS: config, Timeout: 0, MaxAnswer: 0,
	})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return made
}

// ask does one request with a client, with a body unless it's empty. The server
// gets 30 seconds, so that only the connection's own end comes sooner.
func ask(t *testing.T, through *sdk.Client, method, address, body string) (int, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	var content io.Reader = http.NoBody
	if body != "" {
		content = strings.NewReader(body)
	}

	request, err := http.NewRequestWithContext(ctx, method, address, content)
	if err != nil {
		panic(err)
	}

	response, err := through.Do(request)
	if err != nil {
		return 0, err
	}

	return response.ProtoMajor, response.Body.Close()
}

func TestTLSKeepsOneHTTP2Connection(t *testing.T) {
	t.Parallel()

	s := overTLS(t, ok)
	through := client(s.address, s.trust)

	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		protocol, err := ask(t, through, method, s.address, "")
		if err != nil || protocol != 2 {
			t.Fatal(method, protocol, err)
		}
	}

	requests := s.seen()
	if len(requests) != 3 || requests[0].RemoteAddr != requests[2].RemoteAddr {
		t.Errorf("%d requests, from %s and %s", len(requests),
			requests[0].RemoteAddr, requests[len(requests)-1].RemoteAddr)
	}

	through.CloseIdleConnections()

	_, err := ask(t, through, http.MethodGet, s.address, "")
	if err != nil || s.seen()[3].RemoteAddr == requests[0].RemoteAddr {
		t.Error("the idle connection stayed", err)
	}
}

func TestTLSFollowsNoRedirect(t *testing.T) {
	t.Parallel()

	s := overTLS(t, func(_ *secure, writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, "/elsewhere", http.StatusTemporaryRedirect)
	})

	_, err := ask(t, client(s.address, s.trust), http.MethodPost, s.address, "secret")

	var refused *sdk.Error
	if !errors.As(err, &refused) || refused.Status != http.StatusTemporaryRedirect ||
		len(s.seen()) != 1 {
		t.Errorf("%v, after %d requests", err, len(s.seen()))
	}
}

// A server that fails the check, or speaks no HTTP/2, gets nothing, and the
// request's result isn't unknown.
func TestTLSServerThatIsNotTrusted(t *testing.T) {
	t.Parallel()

	s := overTLS(t, ok)
	stranger := s.trust.Clone()
	stranger.RootCAs = x509.NewCertPool()
	old := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("a request without HTTP/2 arrived")
	}))
	t.Cleanup(old.Close)

	for name, to := range map[string]*sdk.Client{
		"a certificate of nobody": client(s.address, stranger),
		"HTTP/1.1 only":           client(old.URL, s.trust),
	} {
		address := s.address
		if name == "HTTP/1.1 only" {
			address = old.URL
		}

		_, err := ask(t, to, http.MethodPost, address, "secret")
		if err == nil || name == "a certificate of nobody" &&
			(!errors.Is(err, sdk.ErrUnreachable) || errors.Is(err, sdk.ErrUnknownResult)) {
			t.Errorf("%s: %v", name, err)
		}
	}

	if len(s.seen()) != 0 {
		t.Error("a request arrived")
	}
}

func TestTLSConfig(t *testing.T) {
	t.Parallel()

	socket := on("/s", trust)
	socket.TLS = new(tls.Config)
	plain := at("http://a", 0, 0)
	plain.TLS = new(tls.Config)

	for name, config := range map[string]sdk.Config{"a socket": socket, "an http address": plain} {
		_, err := sdk.New(config)
		if !errors.Is(err, sdk.ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The connection dies while a request is on its way, or right before it.
func TestTLSNeverRunsTwice(t *testing.T) {
	t.Parallel()

	for _, method := range []string{http.MethodPost, http.MethodDelete, http.MethodPut} {
		for _, body := range []string{"", "once"} {
			dies := overTLS(t, func(s *secure, _ http.ResponseWriter, request *http.Request) {
				if request.URL.Path == "/dies" {
					s.cut()
					<-request.Context().Done()
				}
			})
			through := client(dies.address, dies.trust)

			_, _ = ask(t, through, http.MethodGet, dies.address, "")

			_, err := ask(t, through, method, dies.address+"/dies", body)
			if !errors.Is(err, sdk.ErrUnknownResult) || len(dies.seen()) != 2 {
				t.Errorf("%s %q on its way: %v, %d requests", method, body, err, len(dies.seen()))
			}

			// Right before it: the client may still take the connection for open.
			_, _ = ask(t, through, http.MethodGet, dies.address, "")
			dies.cut()

			before := len(dies.seen())
			_, _ = ask(t, through, method, dies.address+"/after", body)

			if got := len(dies.seen()) - before; got > 1 {
				t.Errorf("%s %q right after the end: %d requests", method, body, got)
			}
		}
	}
}

// The types and flags of the HTTP/2 frames that a refusing server reads and
// writes (RFC 9113). A frame's header is its length in 3 bytes, its type, its
// flags, and its stream in 4.
const (
	dataFrame, headersFrame, resetFrame, settingsFrame, goAwayFrame = 0, 1, 3, 4, 7

	endOrAck      = 1 // END_STREAM of a request's frame, and ACK of settings.
	refusedStream = 7 // The error code.
	preface       = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"
)

// frame makes one frame with a payload of fewer than 256 bytes.
func frame(kind, flags byte, stream uint32, payload ...byte) []byte {
	header := []byte{0, 0, byte(len(payload)), kind, flags, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(header[5:], stream)

	return append(header, payload...)
}

// say is what a refusing server says of a request on this stream.
type say func(stream uint32) []byte

// refusing is a server that reads each request whole, counts it, and then says
// that it didn't take it.
func refusing(t *testing.T, refuse say) (string, *tls.Config, *atomic.Int32) {
	t.Helper()

	// The certificate of a server of httptest, which only lends it.
	lends := overTLS(t, ok)

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	config := &tls.Config{
		MinVersion: tls.VersionTLS13, NextProtos: []string{"h2"}, Certificates: lends.certs,
	}
	count := new(atomic.Int32)

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go refuseEach(tls.Server(conn, config), count, refuse)
		}
	}()

	return "https://" + listener.Addr().String(), lends.trust, count
}

func refuseEach(conn *tls.Conn, count *atomic.Int32, refuse say) {
	defer func() { _ = conn.Close() }()

	_, err := io.ReadFull(conn, make([]byte, len(preface)))
	if err == nil {
		_, err = conn.Write(frame(settingsFrame, 0, 0))
	}

	for err == nil {
		err = next(conn, count, refuse)
	}
}

// next reads one frame and answers it.
func next(conn *tls.Conn, count *atomic.Int32, refuse say) error {
	header := make([]byte, 9)

	_, err := io.ReadFull(conn, header)
	if err != nil {
		return err
	}

	length := int(header[0])<<16 | int(header[1])<<8 | int(header[2])

	_, err = io.CopyN(io.Discard, conn, int64(length))
	if err != nil {
		return err
	}

	kind, flagged := header[3], header[4]&endOrAck != 0

	switch {
	case kind == settingsFrame && !flagged:
		_, err = conn.Write(frame(settingsFrame, endOrAck, 0))
	case (kind == headersFrame || kind == dataFrame) && flagged:
		count.Add(1)
		_, err = conn.Write(refuse(binary.BigEndian.Uint32(header[5:])))
	}

	return err
}

// HTTP/2 lets a client send a refused request again. This client doesn't.
func TestTLSSendsNoRefusedRequestAgain(t *testing.T) {
	t.Parallel()

	for name, refuse := range map[string]say{
		"a refused stream": func(stream uint32) []byte {
			return frame(resetFrame, 0, stream, 0, 0, 0, refusedStream)
		},
		// No stream was the last one taken, and there's no error.
		"a server that goes away": func(uint32) []byte {
			return frame(goAwayFrame, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
		},
	} {
		for _, body := range []string{"", "once"} {
			address, config, count := refusing(t, refuse)

			_, err := ask(t, client(address, config), http.MethodPost, address, body)
			if !errors.Is(err, sdk.ErrUnknownResult) || count.Load() != 1 {
				t.Errorf("%s with %q: %v, %d requests", name, body, err, count.Load())
			}
		}
	}
}

// silent forwards to a server, and can stop each open connection without a word,
// as a network does that forgot one during a sleep.
type silent struct {
	address string
	mu      sync.Mutex
	stops   []*atomic.Bool
}

func (s *silent) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, stop := range s.stops {
		stop.Store(true)
	}
}

func pass(to, from net.Conn, stop *atomic.Bool) {
	buffer := make([]byte, 4096)

	for {
		n, err := from.Read(buffer)
		if err != nil {
			return
		}

		if !stop.Load() {
			_, err = to.Write(buffer[:n])
		}

		if err != nil {
			return
		}
	}
}

func between(t *testing.T, server string) *silent {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	s := &silent{address: "https://" + listener.Addr().String(), mu: sync.Mutex{}, stops: nil}

	go func() {
		for {
			near, err := listener.Accept()
			if err != nil {
				return
			}

			far, err := new(net.Dialer).DialContext(context.Background(), "tcp",
				strings.TrimPrefix(server, "https://"))
			if err != nil {
				return
			}

			stop := new(atomic.Bool)

			s.mu.Lock()
			s.stops = append(s.stops, stop)
			s.mu.Unlock()

			go pass(far, near, stop)
			go pass(near, far, stop)
		}
	}()

	return s
}

// A connection that died without a word is found within 15 seconds.
func TestTLSFindsADeadConnection(t *testing.T) {
	t.Parallel()

	s := overTLS(t, ok)
	network := between(t, s.address)
	through := client(network.address, s.trust)

	_, err := ask(t, through, http.MethodPost, network.address, "")
	if err != nil {
		t.Fatal(err)
	}

	network.forget()

	began := time.Now()
	_, err = ask(t, through, http.MethodPost, network.address, "")

	if took := time.Since(began); !errors.Is(err, sdk.ErrUnknownResult) || took > 16*time.Second {
		t.Fatalf("after %v: %v", took, err)
	}

	_, err = ask(t, through, http.MethodPost, network.address, "")
	if err != nil {
		t.Error("the next request:", err)
	}
}
