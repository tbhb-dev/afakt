// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// The world of a test of the way to the server: the supervisor's code for it, a workload proxy in this process, a
// server over real TLS on loopback, a network between the two that the test can break, a renewal of tokens, and clocks
// that the test sets.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	guestapi "go.tbhb.dev/afakt/internal/httpapi/guest"
	modelproxy "go.tbhb.dev/afakt/internal/modules/models/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxyproc"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/serverlink/serverlinktest"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	serverDomain = "prod.example.com"
	// patience is how long a test waits for something that comes at once when the code is right.
	patience = 10 * time.Second
	// echoHost is a site that the guest of the test talks to.
	echoHost = "echo.example.com"
	loopback = "127.0.0.1:0"
)

var (
	errNoModelSocket = errors.New("the test has no socket for model requests")
	errAway          = errors.New("the server is away")
)

// record keeps what's written to it, for a search.
type record struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (r *record) Write(data []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	count, _ := r.data.Write(data) // A buffer never fails.

	return count, nil
}

func (r *record) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.data.String()
}

// tapped records what comes from the other end of a connection.
type tapped struct {
	net.Conn

	into *record
}

func (t tapped) Read(data []byte) (int, error) {
	count, err := t.Conn.Read(data)
	_, _ = t.into.Write(data[:count])

	return count, err
}

// testRenewal gives sets whose tokens are numbered in the order that it made them.
type testRenewal struct {
	mu    sync.Mutex
	clock serverlink.Clock
	calls []time.Duration // When each set was asked for, by the clock.
	made  int
	// set makes the set with this number.
	set   func(number int) serverlink.Access
	hangs atomic.Bool
	fails atomic.Bool
	newer chan serverlink.Access
}

func newRenewal(clock serverlink.Clock, set func(number int) serverlink.Access) *testRenewal {
	made := new(testRenewal)
	made.clock, made.set, made.newer = clock, set, make(chan serverlink.Access)

	return made
}

func (r *testRenewal) Access(context.Context) (serverlink.Access, error) {
	var none serverlink.Access

	r.mu.Lock()
	r.calls = append(r.calls, r.clock.Now())
	r.made++
	number, set := r.made, r.set
	r.mu.Unlock()

	if r.hangs.Load() {
		select {} // It doesn't even watch its context.
	}

	if r.fails.Load() {
		return none, errAway
	}

	return set(number), nil
}

func (r *testRenewal) Newer() <-chan serverlink.Access { return r.newer }

// use changes the sets that the renewal gives from now on.
func (r *testRenewal) use(set func(number int) serverlink.Access) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.set = set
}

func (r *testRenewal) asked() []time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.calls)
}

// tokenOf is the token of the set with this number.
func tokenOf(number int) string { return testToken + "-" + strconv.Itoa(number) }

// numberOf reads the number of the set out of an Authorization header.
func numberOf(header string) int {
	number, err := strconv.Atoi(strings.TrimPrefix(header, "Bearer "+testToken+"-"))
	if err != nil {
		return -1
	}

	return number
}

// network is a relay between the supervisor's dials and the server, which can break without a word.
type network struct {
	listener net.Listener

	mu     sync.Mutex
	target string
	broken bool
	alive  []*atomic.Bool // Each connection that still passes bytes.
	held   []net.Conn
}

func newNetwork(t *testing.T, target string) *network {
	t.Helper()

	made := new(network)

	listener, err := new(net.ListenConfig).Listen(context.Background(), "tcp", loopback)
	if err != nil || listener == nil {
		t.Fatal(err)

		return made
	}

	made.listener, made.target = listener, target

	go made.serve()

	t.Cleanup(made.close)

	return made
}

func (n *network) serve() {
	for {
		from, err := n.listener.Accept()
		if err != nil {
			return
		}

		n.take(from)
	}
}

// take passes one connection on to the target, or nowhere while the network is broken.
func (n *network) take(from net.Conn) {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.held = append(n.held, from)

	if n.broken {
		go func() { _, _ = io.Copy(io.Discard, from) }() // Nobody answers.

		return
	}

	onward, err := new(net.Dialer).DialContext(context.Background(), "tcp", n.target)
	if err != nil {
		_ = from.Close()

		return
	}

	passes := new(atomic.Bool)
	passes.Store(true)

	n.held, n.alive = append(n.held, onward), append(n.alive, passes)

	go relay(onward, from, passes)
	go relay(from, onward, passes)
}

// relay passes bytes on while passes says so, and afterwards takes them without a word.
func relay(onward, from net.Conn, passes *atomic.Bool) {
	data := make([]byte, 32<<10)

	for {
		count, err := from.Read(data)
		if passes.Load() {
			if count > 0 {
				_, _ = onward.Write(data[:count])
			}

			if err != nil {
				_ = onward.Close()
			}
		}

		if err != nil {
			return
		}
	}
}

// cut stops each connection that there is, for good, and lets no new one through until mend.
func (n *network) cut() {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.broken = true
	for _, passes := range n.alive {
		passes.Store(false)
	}
}

func (n *network) mend() {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.broken = false
}

// lead sends each new connection to another server.
func (n *network) lead(target string) {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.target = target
}

func (n *network) close() {
	_ = n.listener.Close()

	n.mu.Lock()
	defer n.mu.Unlock()

	for _, conn := range n.held {
		_ = conn.Close()
	}
}

// oneGuest is the listener of a guest that connects once, or never if it has no connection.
type oneGuest struct {
	conn   net.Conn
	closed chan struct{}
	given  atomic.Bool
}

func newOneGuest(conn net.Conn) *oneGuest {
	made := new(oneGuest)
	made.conn, made.closed = conn, make(chan struct{})

	return made
}

func (g *oneGuest) Accept() (net.Conn, error) {
	if g.conn != nil && g.given.CompareAndSwap(false, true) {
		return g.conn, nil
	}

	<-g.closed

	return nil, net.ErrClosed
}

func (g *oneGuest) Close() error {
	select {
	case <-g.closed:
	default:
		close(g.closed)
	}

	return nil
}

func (*oneGuest) Addr() net.Addr { return new(net.UnixAddr) }

// linked is a supervisor's way to the server, as far as a test drives it.
type linked struct {
	t *testing.T

	// The two processes have a clock each, so that a test can tell their waits apart.
	supervisorClock, proxyClock serverlink.Clock

	authority *spiffetest.Authority
	server    *serverlinktest.Server
	network   *network
	renewal   *testRenewal
	link      *serverlink.Link // The proxy's.
	orders    *orders

	// What a search for tokens reads: both logs, and what the proxy said to the supervisor.
	supervisorLog, proxyLog, said record

	dials atomic.Int64 // How many dials run now.
	most  atomic.Int64 // The most at once.
	mu    sync.Mutex
	at    []time.Duration // When each dial started, by the supervisor's clock.
	dial  func(ctx context.Context, network, address string) (net.Conn, error)

	stop context.CancelFunc // Ends the supervisor.
	ran  chan error         // Gets the end of the proxy.
	// manual is the supervisor's part when the test gives the proxy its sets itself.
	manual *serving
}

type linkedOptions struct {
	proxyClock, supervisorClock serverlink.Clock
	// guests gives the proxy a guest, or nil.
	guests net.Listener
	// outside is where the guest's connections go, or nil.
	outside string
	// dial takes the place of the dial through the network.
	dial func(ctx context.Context, network, address string) (net.Conn, error)
	// unserved leaves the sets to the test.
	unserved bool
}

type echoDialer struct{ address string }

// Dial is as [connections.Dialer] says.
func (d echoDialer) Dial(ctx context.Context, name string, _ uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	if name != echoHost {
		return nil, errFixtureSite
	}

	conn, err := new(net.Dialer).DialContext(ctx, "tcp", d.address)
	if err != nil {
		return nil, fmt.Errorf("dial the site: %w", err)
	}

	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		return nil, errFixtureConnection
	}

	return tcp, nil
}

// pair is a socket pair with both ends as connections.
func pair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()

	near, far, err := proxyproc.SocketPair()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = far.Close() }()

	conn, err := net.FileConn(far)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = near.Close()
		_ = conn.Close()
	})

	return near, conn
}

// newLinked starts a server, a workload proxy, and the supervisor's part between them.
func newLinked(t *testing.T, options linkedOptions) *linked {
	t.Helper()

	_, fixture := newWorld(t, realProxy)

	return newLinkedTo(t, fixture, options)
}

func newLinkedTo(t *testing.T, fixture *world, options linkedOptions) *linked {
	t.Helper()

	made := newServerSide(t, options)
	control, servers := made.startProxy(fixture, options)

	ctx, stop := context.WithCancel(context.Background())
	made.stop = stop
	t.Cleanup(stop)

	said := made.openSupervisor(ctx, control, options.guests != nil)
	made.supervise(ctx, said, servers, options)

	return made
}

// newServerSide makes the server, the network to it, the clocks, and the renewal.
func newServerSide(t *testing.T, options linkedOptions) *linked {
	t.Helper()

	made := new(linked)
	made.t, made.ran = t, make(chan error, 1)
	made.supervisorClock, made.proxyClock = options.supervisorClock, options.proxyClock

	if made.supervisorClock == nil {
		made.supervisorClock = serverlink.SystemClock{}
	}

	if made.proxyClock == nil {
		made.proxyClock = serverlink.SystemClock{}
	}

	made.authority = spiffetest.NewAuthority(t, serverDomain)
	made.server = serverlinktest.NewServer(t, made.authority.Server(t))
	made.network = newNetwork(t, made.server.Address)
	made.renewal = newRenewal(made.supervisorClock, func(number int) serverlink.Access {
		return made.set(number, 5*time.Minute)
	})

	made.dial = options.dial
	if made.dial == nil {
		made.dial = new(net.Dialer).DialContext
	}

	return made
}

// openSupervisor opens the supervisor's end of the proxy's orders, and returns the messages that come.
func (l *linked) openSupervisor(ctx context.Context, control net.Conn, guest bool) *inbox {
	t := l.t
	t.Helper()

	opened, err := openOrders(ctx, tapped{Conn: control, into: &l.said})
	if err != nil || opened == nil {
		t.Fatal(err)

		return new(inbox)
	}

	l.orders = opened

	var said *inbox

	if guest {
		said, _, err = signedIn(ctx, opened, time.After(patience))
	} else {
		said, err = opened.messages(ctx, time.After(patience))
	}

	if err != nil || said == nil {
		t.Fatal(err)

		return new(inbox)
	}

	go func() {
		for message := range said.messages {
			_ = message // A follower's part.
		}
	}()

	return said
}

// supervise runs the supervisor's part.
func (l *linked) supervise(
	ctx context.Context,
	said *inbox,
	servers net.Conn,
	options linkedOptions,
) {
	supervising := Server{Renewal: l.renewal, Dial: l.counted, Clock: l.supervisorClock}

	if !options.unserved {
		supervising.serve(ctx, l.orders, said, servers, &l.supervisorLog)

		return
	}

	l.manual = &serving{
		Server: supervising, orders: l.orders, log: &l.supervisorLog, mu: sync.Mutex{}, address: "",
	}

	go l.manual.connect(ctx, said.connect, servers)
}

func (l *linked) address() string { return l.network.listener.Addr().String() }

// handoverFor is what the supervisor of the fixture's boot gives its proxy.
func handoverFor(t *testing.T, fixture *world) *bytes.Buffer {
	t.Helper()

	boot := new(vmprovider.Boot)
	boot.ID, boot.Identity, boot.ServerSocket = "wl_linked", fixture.host, "/nowhere/link.sock"
	boot.Receipt.LLMProfile = testProfile

	document, err := describe(*boot)
	if err != nil {
		t.Fatal(err)
	}

	sent := new(bytes.Buffer)

	err = document.Encode(sent)
	if err != nil {
		t.Fatal(err)
	}

	return sent
}

// startProxy runs a workload proxy in this process, and returns the supervisor's ends of its two sockets.
func (l *linked) startProxy(fixture *world, options linkedOptions) (net.Conn, net.Conn) {
	t := l.t
	t.Helper()

	control, childControl := pair(t)
	servers, childServers := pair(t)

	passed, err := sockets.Passed(childServers)
	if err != nil {
		t.Fatal(err)
	}

	var verbose slog.HandlerOptions

	verbose.Level = slog.LevelDebug
	log := slog.New(slog.NewTextHandler(&l.proxyLog, &verbose))
	l.link = serverlink.New(serverlink.Config{
		Connect: modelproxy.ConnectServer, Clock: l.proxyClock, Log: log,
	})

	guests := options.guests
	if guests == nil {
		guests = newOneGuest(nil)
	}

	module, err := afaktworkloadproxy.New(afaktworkloadproxy.Deps{
		Handover: handoverFor(
			t,
			fixture,
		),
		Log:     log,
		Link:    l.link,
		Guests:  guests,
		Control: childControl,
		Servers: passed,
		Outside: echoDialer{address: options.outside},
		Roots:   nil,
	})
	if err != nil || module == nil {
		t.Fatal(err)

		return control, servers
	}

	l.run(module, log)

	return control, servers
}

// run gives the proxy its model proxy and its orders, and runs it until the test ends.
func (l *linked) run(module *afaktworkloadproxy.Module, log *slog.Logger) {
	t := l.t
	t.Helper()

	_, profile, _ := module.Workload()

	model, err := modelproxy.New(modelproxy.Deps{
		Log: log, WorkloadID: "wl_linked", Profile: profile, Hosts: module.Hosts(),
		Server: func(context.Context) (net.Conn, error) { return nil, errNoModelSocket },
	})
	if err != nil {
		t.Fatal(err)
	}

	module.RegisterModels(model)

	err = module.RegisterSupervisor(serveOrders(l.link))
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(context.Background())

	go func() { l.ran <- module.Run(ctx) }()

	t.Cleanup(func() {
		stop()

		select {
		case err := <-l.ran:
			if err != nil {
				t.Log("the proxy ended with", err)
			}
		case <-time.After(patience):
			t.Error("the proxy didn't end")
		}
	})
}

// counted dials, and notes each dial and how many run at once.
func (l *linked) counted(ctx context.Context, network, address string) (net.Conn, error) {
	running := l.dials.Add(1)
	defer l.dials.Add(-1)

	for {
		most := l.most.Load()
		if running <= most || l.most.CompareAndSwap(most, running) {
			break
		}
	}

	l.mu.Lock()
	l.at = append(l.at, l.supervisorClock.Now())
	l.mu.Unlock()

	return l.dial(ctx, network, address)
}

func (l *linked) dialTimes() []time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	return slices.Clone(l.at)
}

// set is the set with this number, whose token works for left.
func (l *linked) set(number int, left time.Duration) serverlink.Access {
	return serverlink.Access{
		Origin: "https://" + l.address(), Bundle: l.authority.Bundle(l.t),
		LLM: &serverlink.Token{Value: spiffe.NewSecret(tokenOf(number)), Left: left}, API: nil,
	}
}

// messages is how often the proxy has sent its supervisor a message of this kind.
func (l *linked) messages(kind string) int {
	return strings.Count(l.said.String(), `{"type":"`+kind+`"}`)
}

// outcome is what a request of the model service came to: the number of the set whose token the server got, or an
// error.
type outcome struct {
	number int
	status int
	err    error
}

func (l *linked) get(header http.Header) outcome {
	var none outcome

	// A request on a connection that nobody notices to be dead would never end.
	ctx, cancel := context.WithTimeout(context.Background(), 2*patience)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"http://elsewhere.invalid/v1/llm/requests", strings.NewReader("a model request"))
	if err != nil || request == nil {
		none.err = err

		return none
	}

	if header != nil {
		request.Header = header
	}

	response, err := l.link.Client(spiffe.ServiceLLM).RoundTrip(request)
	if err != nil {
		none.err = err

		return none
	}

	defer func() { _ = response.Body.Close() }()

	_, err = io.Copy(io.Discard, response.Body)

	return outcome{
		number: numberOf(
			response.Header.Get("Got-Authorization"),
		),
		status: response.StatusCode,
		err:    err,
	}
}

// eventually moves the fake clocks on until done says so.
func eventually(t *testing.T, step time.Duration, done func() bool, clocks ...serverlink.Clock) {
	t.Helper()

	late := time.Now().Add(patience)

	for !done() {
		if time.Now().After(late) {
			t.Fatal("it didn't happen")
		}

		advance(step, clocks...)
		time.Sleep(2 * time.Millisecond)
	}
}

func advance(by time.Duration, clocks ...serverlink.Clock) {
	for _, clock := range clocks {
		if fake, ok := clock.(*serverlinktest.Clock); ok {
			fake.Advance(by)
		}
	}
}

// ended says whether done has closed.
func ended(done <-chan struct{}) func() bool {
	return func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	}
}

// allDone closes once the group's goroutines have ended.
func allDone(group *sync.WaitGroup) <-chan struct{} {
	done := make(chan struct{})

	go func() {
		group.Wait()
		close(done)
	}()

	return done
}

// echoSite answers each connection with what it gets.
func echoSite(t *testing.T) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(context.Background(), "tcp", loopback)
	if err != nil || listener == nil {
		t.Fatal(err)

		return ""
	}

	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go func() {
				defer func() { _ = conn.Close() }()

				_, _ = io.Copy(conn, conn)
			}()
		}
	}()

	return listener.Addr().String()
}

// signedInGuest serves a guest on a socket pair, and returns what the proxy accepts it from.
func signedInGuest(ctx context.Context, t *testing.T, fixture *world) net.Listener {
	t.Helper()

	host, guestEnd := pair(t)

	handler, err := guestapi.New(guestapi.Deps{Guest: fixture.guest})
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	go func() { _ = handler.Serve(ctx, guestEnd, fixture.peer, mux) }()

	return newOneGuest(host)
}
