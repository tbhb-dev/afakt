// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverlink_test

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/serverlink/serverlinktest"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	domain = "prod.example.com"
	// patience is how long a test waits for something that comes at once when the code is right.
	patience = 10 * time.Second
)

// sockets is a listener of the sockets that a test connected, in the place of a supervisor.
type sockets struct {
	connected chan net.Conn
	accepting chan struct{}
	closed    chan struct{}
}

func (s sockets) Accept() (net.Conn, error) {
	for {
		select {
		case conn := <-s.connected:
			return conn, nil
		case s.accepting <- struct{}{}:
		case <-s.closed:
			return nil, net.ErrClosed
		}
	}
}

func (s sockets) Close() error {
	select {
	case <-s.closed:
	default:
		close(s.closed)
	}

	return nil
}

func (sockets) Addr() net.Addr { return &net.UnixAddr{Name: "test", Net: "unix"} }

type world struct {
	t         *testing.T
	link      *serverlink.Link
	clock     *serverlinktest.Clock
	authority *spiffetest.Authority
	server    *serverlinktest.Server
	sockets   sockets
	// address is where the supervisor of the test connects, which may be another server than the set names.
	address chan string
	stop    context.CancelFunc
	served  chan struct{}
}

func newWorld(t *testing.T) *world {
	t.Helper()

	authority := spiffetest.NewAuthority(t, domain)
	clock := serverlinktest.NewClock()
	ctx, stop := context.WithCancel(context.Background())

	made := &world{
		t: t, clock: clock, authority: authority,
		link: serverlink.New(serverlink.Config{
			Clock: clock, Log: slog.New(slog.DiscardHandler),
		}),
		server: serverlinktest.NewServer(t, authority.Server(t)),
		sockets: sockets{
			connected: make(chan net.Conn),
			accepting: make(chan struct{}),
			closed:    make(chan struct{}),
		},
		address: make(chan string, 1), stop: stop, served: make(chan struct{}),
	}
	made.address <- made.server.Address

	go func() {
		defer close(made.served)

		made.link.Serve(ctx, made.sockets)
	}()

	t.Cleanup(func() {
		stop()
		<-made.served
	})

	return made
}

// supervise connects a socket each time that the link wants one.
func (w *world) supervise() {
	for range w.link.Wanted() {
		if !w.give() {
			return
		}
	}
}

// give connects one socket to the server and passes it on.
func (w *world) give() bool {
	address := <-w.address
	w.address <- address

	conn, err := new(net.Dialer).DialContext(context.Background(), "tcp", address)
	if err != nil {
		return true
	}

	return w.hand(conn)
}

// hand passes a socket on, unless the link has ended.
func (w *world) hand(conn net.Conn) bool {
	select {
	case w.sockets.connected <- conn:
		return true
	case <-w.sockets.closed:
		_ = conn.Close()

		return false
	}
}

func (w *world) access(llm string) serverlink.Access {
	return serverlink.Access{
		Origin: "https://" + w.server.Address, Bundle: w.authority.Bundle(w.t),
		LLM: &serverlink.Token{Value: spiffe.NewSecret(llm), Left: 5 * time.Minute}, API: nil,
	}
}

func (w *world) replace(access serverlink.Access) {
	w.t.Helper()

	err := w.link.Replace(access)
	if err != nil {
		w.t.Fatal(err)
	}
}

type answer struct {
	status int
	got    string
	err    error
}

// send makes one request of the model service, and doesn't wait for its answer.
func (w *world) send(request *http.Request) <-chan answer {
	answered := make(chan answer, 1)

	go func() {
		response, err := w.link.Client(spiffe.ServiceLLM).RoundTrip(request)
		if err != nil {
			answered <- answer{status: 0, got: "", err: err}

			return
		}

		defer func() { _ = response.Body.Close() }()

		_, err = io.Copy(io.Discard, response.Body)
		answered <- answer{
			status: response.StatusCode, got: response.Header.Get("Got-Authorization"), err: err,
		}
	}()

	return answered
}

func request(t *testing.T) *http.Request {
	t.Helper()

	made, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"http://elsewhere.invalid/v1/llm/requests", strings.NewReader("a model request"))
	if err != nil || made == nil {
		t.Fatal(err)

		return new(http.Request)
	}

	return made
}

// settle moves the clock on until the answer comes, so that no test waits for a timer of the link.
func (w *world) settle(answered <-chan answer) answer {
	w.t.Helper()

	late := time.After(patience)

	for {
		select {
		case got := <-answered:
			return got
		case <-late:
			w.t.Fatal("no answer")
		case <-time.After(10 * time.Millisecond):
			w.clock.Advance(time.Second)
		}
	}
}

func (w *world) get() answer {
	w.t.Helper()

	select {
	case got := <-w.send(request(w.t)):
		return got
	case <-time.After(patience):
		w.t.Fatal("no answer")

		return answer{status: 0, got: "", err: nil}
	}
}

// The request goes to the server of the set with the service's token, whatever it says itself.
func TestRequestGoesToTheServerWithTheTokenOfItsService(t *testing.T) {
	t.Parallel()

	world := newWorld(t)
	go world.supervise()

	world.replace(world.access("the-model-token"))

	sent := request(t)
	sent.Host = "elsewhere.invalid"
	sent.URL.User = nil
	sent.Header.Set("Authorization", "Bearer the-guest's")
	sent.Header["authorization"] = []string{"Bearer also-the-guest's"}
	sent.Header["AUTHORIZATION"] = []string{"Bearer again"}
	sent.Header.Set("X-Kept", "yes")

	got := <-world.send(sent)
	if got.err != nil || got.status != http.StatusOK || got.got != "Bearer the-model-token" {
		t.Fatalf("got %+v", got)
	}

	world.arrivedOnce("the-model-token")

	// The request that the caller made stays as it was.
	if sent.URL.Host != "elsewhere.invalid" ||
		sent.Header.Get("Authorization") != "Bearer the-guest's" {
		t.Errorf("the caller's request changed: %v %v", sent.URL, sent.Header)
	}
}

// arrivedOnce fails the test unless the server got one request, as the link sends it with this token.
func (w *world) arrivedOnce(token string) {
	w.t.Helper()

	requests := w.server.Requests()
	if len(requests) != 1 {
		w.t.Fatalf("the server got %d requests", len(requests))
	}

	arrived := requests[0]
	if arrived.Host != w.server.Address || arrived.Path != "/v1/llm/requests" ||
		arrived.Header.Get("X-Kept") != "yes" ||
		!slices.Equal(arrived.Header["Authorization"], []string{"Bearer " + token}) {
		w.t.Errorf("the server got %+v", arrived)
	}
}

// A guest can put an Authorization header into the trailer of its request, too. The rest of the trailer arrives.
func TestAnAuthorizationInTheTrailerNeverArrives(t *testing.T) {
	t.Parallel()

	world := newWorld(t)
	go world.supervise()

	trailers := make(chan http.Header, 1)

	world.server.Answer(func(_ http.ResponseWriter, request *http.Request) {
		_, _ = io.Copy(io.Discard, request.Body) // The trailer follows the body.

		trailers <- request.Trailer.Clone()
	})
	world.replace(world.access("the-model-token"))

	sent := request(t)
	sent.Trailer = http.Header{
		"Authorization": {"Bearer the-guest's"},
		"authorization": {"Bearer also-the-guest's"},
		"X-Kept":        {"in-the-trailer"},
	}

	got := <-world.send(sent)
	if got.err != nil || got.status != http.StatusOK {
		t.Fatalf("got %+v", got)
	}

	arrived := <-trailers
	if len(arrived["Authorization"]) != 0 || arrived.Get("X-Kept") != "in-the-trailer" {
		t.Errorf("the server got the trailer %v", arrived)
	}
}

// A redirect is an answer like any other.
func TestARedirectIsNotFollowed(t *testing.T) {
	t.Parallel()

	world := newWorld(t)
	go world.supervise()

	world.server.Answer(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, "https://elsewhere.invalid/", http.StatusTemporaryRedirect)
	})
	world.replace(world.access("token"))

	got := world.get()
	if got.err != nil || got.status != http.StatusTemporaryRedirect ||
		len(world.server.Requests()) != 1 {
		t.Errorf("got %+v after %d requests", got, len(world.server.Requests()))
	}
}

// Nothing goes to a server that can't prove that it's this deployment's server.
func TestNothingGoesToAnotherServer(t *testing.T) {
	t.Parallel()

	for name, certificate := range map[string]func(*testing.T, *spiffetest.Authority) *tls.Certificate{
		"of another authority": func(t *testing.T, _ *spiffetest.Authority) *tls.Certificate {
			t.Helper()

			return spiffetest.NewAuthority(t, domain).Server(t)
		},
		"with a workload's ID": func(t *testing.T, authority *spiffetest.Authority) *tls.Certificate {
			t.Helper()

			return authority.Workload(t, "01kd2y8m3zf5s9q7v4x6n0t1ab")
		},
		"with a worker's ID": func(t *testing.T, authority *spiffetest.Authority) *tls.Certificate {
			t.Helper()

			return authority.Worker(t, "01kd2y8m3zf5s9q7v4x6n0t1ab")
		},
		"that has run out": func(t *testing.T, authority *spiffetest.Authority) *tls.Certificate {
			t.Helper()

			return authority.Issue(t, []string{spiffe.ServerID(authority.Domain).String()},
				spiffetest.Ends(time.Now().Add(-time.Minute)))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			world := newWorld(t)
			other := serverlinktest.NewServer(t, certificate(t, world.authority))
			<-world.address

			world.address <- other.Address

			go world.supervise()

			world.replace(world.access("token"))

			got := world.settle(world.send(request(t)))
			if !errors.Is(got.err, serverlink.ErrUnavailable) {
				t.Errorf("got %+v", got)
			}

			if count := len(other.Requests()); count != 0 {
				t.Errorf("the other server got %d requests", count)
			}
		})
	}
}

// The check holds for each new connection, also when a supervisor connects the next socket to somebody else.
func TestEachNewConnectionGetsTheCheck(t *testing.T) {
	t.Parallel()

	world := newWorld(t)
	go world.supervise()

	world.replace(world.access("token"))

	if got := world.get(); got.err != nil {
		t.Fatal(got.err)
	}

	other := serverlinktest.NewServer(t, spiffetest.NewAuthority(t, domain).Server(t))

	<-world.address

	world.address <- other.Address

	world.server.Stop()

	got := world.settle(world.send(request(t)))
	if !errors.Is(got.err, serverlink.ErrUnavailable) || len(other.Requests()) != 0 {
		t.Errorf("got %+v, and the other server got %d requests", got, len(other.Requests()))
	}
}

// A request waits 5 seconds at most for a set, a connection, and a token that works.
func TestAWaitEndsAfterFiveSeconds(t *testing.T) {
	t.Parallel()

	for name, prepare := range map[string]func(*world){
		"without a set": func(*world) {},
		"without a connection": func(w *world) {
			<-w.address

			w.address <- "127.0.0.1:1"

			w.replace(w.access("token"))
		},
		"without a token for the service": func(w *world) {
			access := w.access("token")
			access.LLM, access.API = nil, access.LLM
			w.replace(access)
		},
		"with a token that has run out": func(w *world) {
			w.replace(w.access("token"))
			w.clock.Advance(5 * time.Minute)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			world := newWorld(t)
			go world.supervise()

			prepare(world)

			answered := world.send(request(t))

			stillWaits(t, answered)
			world.clock.Advance(5*time.Second - time.Millisecond)
			stillWaits(t, answered)
			world.clock.Advance(time.Millisecond)

			select {
			case got := <-answered:
				if !errors.Is(got.err, serverlink.ErrUnavailable) {
					t.Errorf("got %+v", got)
				}
			case <-time.After(patience):
				t.Fatal("it still waits")
			}

			if count := len(world.server.Requests()); count != 0 {
				t.Errorf("the server got %d requests", count)
			}
		})
	}
}

// A request that waits goes on with the set that arrives.
func TestAWaitingRequestGetsTheNewSet(t *testing.T) {
	t.Parallel()

	world := newWorld(t)
	go world.supervise()

	answered := world.send(request(t))

	world.replace(world.access("came-later"))

	got := <-answered
	if got.err != nil || got.got != "Bearer came-later" {
		t.Errorf("got %+v", got)
	}
}

// The server's own 401 fails the requests that got it, says so once, and holds later ones for a new token.
func TestARefusalIsSaidOnce(t *testing.T) {
	t.Parallel()

	const together = 20

	world := newWorld(t)
	go world.supervise()

	world.refuseTogether(together)

	if !world.saidRefused() || world.saidRefused() {
		t.Error("want one signal of a refusal")
	}

	later := world.send(request(t))
	stillWaits(t, later)
	world.replace(world.access("new"))

	got := <-later
	if got.err != nil || got.got != "Bearer new" {
		t.Errorf("got %+v", got)
	}

	// Each request went once: the ones with the refused token, and the later one.
	if count := len(world.server.Requests()); count != together+1 {
		t.Errorf("the server got %d requests", count)
	}
}

// refuseTogether sends together requests with a token that the server refuses once it has all of them.

func (w *world) refuseTogether(together int) {
	w.t.Helper()

	arrived, refuse := make(chan struct{}, together), make(chan struct{})

	w.server.Answer(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer old" {
			writer.Header().Set("Got-Authorization", request.Header.Get("Authorization"))

			return
		}

		arrived <- struct{}{}

		<-refuse

		serverlinktest.Refuse(writer, request)
	})
	w.replace(w.access("old"))

	answers := make([]<-chan answer, 0, together)
	for range together {
		answers = append(answers, w.send(request(w.t)))
	}

	for range together {
		<-arrived
	}

	close(refuse)

	for _, answered := range answers {
		if got := <-answered; !errors.Is(got.err, serverlink.ErrUnavailable) {
			w.t.Errorf("got %+v", got)
		}
	}
}

func (w *world) saidRefused() bool {
	select {
	case <-w.link.Refused():
		return true
	case <-time.After(100 * time.Millisecond):
		return false
	}
}

func stillWaits(t *testing.T, answered <-chan answer) {
	t.Helper()

	select {
	case got := <-answered:
		t.Fatalf("it didn't wait: %+v", got)
	case <-time.After(100 * time.Millisecond):
	}
}

// A 401 without the gateway's header is a model provider's, and goes on. Another service has only the server's own.
func TestAProvidersRefusalGoesOn(t *testing.T) {
	t.Parallel()

	world := newWorld(t)
	go world.supervise()

	world.server.Answer(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusUnauthorized)
	})

	access := world.access("token")
	access.API = &serverlink.Token{Value: spiffe.NewSecret("for-the-api"), Left: time.Minute}
	world.replace(access)

	got := world.get()
	if got.err != nil || got.status != http.StatusUnauthorized {
		t.Errorf("got %+v", got)
	}

	select {
	case <-world.link.Refused():
		t.Error("a provider's 401 counted as a refusal")
	case <-time.After(100 * time.Millisecond):
	}

	response, err := world.link.Client(spiffe.ServiceAPI).RoundTrip(request(t))
	if !errors.Is(err, serverlink.ErrUnavailable) {
		t.Errorf("got %v", err)
	}

	if response != nil {
		_ = response.Body.Close()
	}
}

// A new authority or address ends the connection that was checked against the old one. A new token doesn't.
func TestANewAuthorityEndsTheConnection(t *testing.T) {
	t.Parallel()

	world := newWorld(t)
	given := make(chan struct{}, 10)

	go func() {
		for range world.link.Wanted() {
			given <- struct{}{}

			if !world.give() {
				return
			}
		}
	}()

	world.replace(world.access("first"))

	for range 3 {
		if got := world.get(); got.err != nil {
			t.Fatal(got.err)
		}

		world.replace(world.access("first"))
	}

	if len(given) != 1 {
		t.Fatalf("%d sockets for one authority", len(given))
	}

	// The server still shows a certificate of the old authority.
	access := world.access("second")
	access.Bundle = spiffetest.NewAuthority(t, domain).Bundle(t)
	world.replace(access)

	got := world.settle(world.send(request(t)))
	if !errors.Is(got.err, serverlink.ErrUnavailable) || len(world.server.Requests()) != 3 {
		t.Errorf("got %+v after %d requests", got, len(world.server.Requests()))
	}

	if len(given) < 2 {
		t.Error("the new authority asked for no new socket")
	}
}

// hushed is a socket whose network breaks without a word once cut says so: what goes out is lost, and nothing comes.
type hushed struct {
	net.Conn

	cut *atomic.Bool
}

func (h hushed) Read(data []byte) (int, error) {
	for {
		count, err := h.Conn.Read(data)
		if err != nil || !h.cut.Load() {
			return count, err
		}
	}
}

func (h hushed) Write(data []byte) (int, error) {
	if h.cut.Load() {
		return len(data), nil
	}

	return h.Conn.Write(data)
}

// A server that goes silent gets noticed by the pings within 10 s, and the next request asks for a socket.
func TestASilentConnectionIsDropped(t *testing.T) {
	t.Parallel()

	world := newWorld(t)
	world.replace(world.access("token"))

	answered := world.send(request(t))
	world.awaitAsk("for the first request")

	cut := new(atomic.Bool)
	closed := world.pass(func(conn net.Conn) net.Conn { return hushed{Conn: conn, cut: cut} })

	if got := <-answered; got.err != nil {
		t.Fatal(got.err)
	}

	cut.Store(true)

	await(t, closed, "the link kept a connection that says nothing")

	world.send(request(t))
	world.awaitAsk("after a silent connection")
}

// A compressed answer arrives with its bytes and its Content-Encoding. Go's transport would unpack it, and drop the
// header, if the link let it ask for gzip itself.
func TestACompressedAnswerStaysCompressed(t *testing.T) {
	t.Parallel()

	const packed = "\x1f\x8b, which isn't a whole gzip stream"

	world := newWorld(t)
	go world.supervise()

	world.server.Answer(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Encoding", "gzip")

		if asked := request.Header.Get("Accept-Encoding"); asked != "" {
			t.Errorf("the link asked for %q itself", asked)
		}

		_, _ = io.WriteString(writer, packed)
	})
	world.replace(world.access("token"))

	response, err := world.link.Client(spiffe.ServiceLLM).RoundTrip(request(t))
	if err != nil || response == nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil || string(body) != packed || response.Header.Get("Content-Encoding") != "gzip" {
		t.Errorf("got %q with %v, %v", body, response.Header, err)
	}
}

// The end of the link ends a handshake that hangs, and every request that waits.
func TestTheEndDoesNotWait(t *testing.T) {
	t.Parallel()

	world := newWorld(t)

	silent, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || silent == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = silent.Close() })

	<-world.address

	world.address <- silent.Addr().String()

	go world.supervise()

	world.replace(world.access("token"))

	answered := world.send(request(t))

	time.Sleep(100 * time.Millisecond) // The handshake is under way.

	start := time.Now()

	world.stop()

	select {
	case <-world.served:
	case <-time.After(patience):
		t.Fatal("the link didn't end")
	}

	got := <-answered
	if !errors.Is(got.err, serverlink.ErrUnavailable) || time.Since(start) > time.Second {
		t.Errorf("got %+v after %s", got, time.Since(start))
	}
}

func TestAccessCheck(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, domain)
	token := func(value string) *serverlink.Token {
		return &serverlink.Token{Value: spiffe.NewSecret(value), Left: time.Minute}
	}
	good := serverlink.Access{
		Origin: "https://api.example.com:8443",
		Bundle: authority.Bundle(t),
		LLM:    token("a.b.c"),
		API:    nil,
	}

	err := good.Check()
	if err != nil {
		t.Fatal(err)
	}

	for origin, address := range map[string]string{
		"https://api.example.com":      "api.example.com:443",
		"https://api.example.com:8443": "api.example.com:8443",
		"https://[::1]:1":              "[::1]:1",
	} {
		access := good
		access.Origin = origin

		got, err := access.Address()
		if err != nil || got != address {
			t.Errorf("%s: got %q, %v", origin, got, err)
		}
	}

	for name, change := range wrongAccess(token) {
		access := good
		change(&access)

		err := access.Check()
		if err == nil || !errors.Is(err, serverlink.ErrAccess) ||
			strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: got %v", name, err)
		}

		link := serverlink.New(serverlink.Config{
			Clock: serverlinktest.NewClock(), Log: slog.New(slog.DiscardHandler),
		})
		if link.Replace(access) == nil {
			t.Errorf("%s: the link took it", name)
		}
	}
}

// wrongAccess has the changes that make a good set a wrong one.
func wrongAccess(token func(string) *serverlink.Token) map[string]func(*serverlink.Access) {
	return map[string]func(*serverlink.Access){
		"no origin":                 func(a *serverlink.Access) { a.Origin = "" },
		"not https":                 func(a *serverlink.Access) { a.Origin = "http://api.example.com" },
		"a path":                    func(a *serverlink.Access) { a.Origin = "https://api.example.com/v1" },
		"a slash":                   func(a *serverlink.Access) { a.Origin = "https://api.example.com/" },
		"a user":                    func(a *serverlink.Access) { a.Origin = "https://someone@api.example.com" },
		"a query":                   func(a *serverlink.Access) { a.Origin = "https://api.example.com?x=1" },
		"no bundle":                 func(a *serverlink.Access) { a.Bundle = spiffe.Bundle{} },
		"an empty token":            func(a *serverlink.Access) { a.LLM = token("") },
		"a token with a space":      func(a *serverlink.Access) { a.API = token("secret part") },
		"a token with a line break": func(a *serverlink.Access) { a.LLM = token("secret\r\npart") },
		"a token that's too long": func(a *serverlink.Access) {
			a.LLM = token(strings.Repeat("s", spiffe.MaxProofBytes+1))
		},
	}
}

// quiet is a world with a set and no socket yet, a server that never ends an answer, and the switch for a socket that
// can be silenced. The server says when a request has arrived, unless it sends the request half an answer.
func quiet(t *testing.T) (*world, *atomic.Bool, chan struct{}) {
	t.Helper()

	made := newWorld(t)
	arrived := make(chan struct{}, 1)

	made.server.Answer(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Half") == "" {
			arrived <- struct{}{}
		} else {
			_, _ = io.WriteString(writer, "half")
			_ = http.NewResponseController(writer).Flush()
		}

		<-request.Context().Done()
	})

	made.replace(made.access("token"))

	return made, new(atomic.Bool), arrived
}

// A server that hangs is told apart from one that closed the connection, both for a request that waits for its
// answer and for an answer on its way.
func TestASilentServerIsToldApart(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name         string
		half, silent bool
	}{
		{"silent before the answer", false, true},
		{"silent in the answer", true, true},
		{"gone before the answer", false, false},
		{"gone in the answer", true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			world, cut, reached := quiet(t)
			asked := request(t)

			if test.half {
				asked.Header.Set("Half", "yes")
			}

			failed := make(chan error, 1)

			go func() { failed <- world.fails(asked, reached) }()

			world.awaitAsk("for the request")
			world.pass(func(conn net.Conn) net.Conn { return hushed{Conn: conn, cut: cut} })

			<-reached

			if test.silent {
				cut.Store(true)
			} else {
				world.server.Stop()
			}

			checkFailure(t, failed, test.half, test.silent)
		})
	}
}

// checkFailure waits for the request's error. An answer that breaks off after its head isn't a request without an
// answer, and only silence is marked as silence.
func checkFailure(t *testing.T, failed <-chan error, half, silent bool) {
	t.Helper()

	select {
	case err := <-failed:
		if err == nil || errors.Is(err, serverlink.ErrUnavailable) == half ||
			errors.Is(err, serverlink.ErrSilent) != silent {
			t.Errorf("got %v", err)
		}
	case <-time.After(2 * patience):
		t.Error("the request didn't end")
	}
}

// fails is the error that a request of the model service ends with, from the request or from its answer. It says
// when the half of an answer has arrived.
func (w *world) fails(request *http.Request, halfway chan<- struct{}) error {
	response, err := w.link.Client(spiffe.ServiceLLM).RoundTrip(request)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}

	defer func() { _ = response.Body.Close() }()

	_, err = io.ReadFull(response.Body, make([]byte, len("half")))
	if err != nil {
		return fmt.Errorf("read the half: %w", err)
	}

	halfway <- struct{}{}

	_, err = io.Copy(io.Discard, response.Body)
	if err != nil {
		return fmt.Errorf("read the rest: %w", err)
	}

	return nil
}
