// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A workload's proxy beside the running server: the link of package serverlink, the model proxy, the programs of the
// workload that send requests through it, and the supervisor's part, which gives the proxy its sockets and tokens.

package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	workloadproxyapi "go.tbhb.dev/afakt/internal/httpapi/workloadproxy"
	modelsproxy "go.tbhb.dev/afakt/internal/modules/models/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/serverlink/serverlinktest"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

const modelName = "llm.afakt.internal"

// passedSockets is where the proxy's link takes the sockets that the test's supervisor connected. It stands for the
// pipe between the two processes, which not every system has yet.
type passedSockets struct {
	connected chan net.Conn
	closed    chan struct{}
	close     func()
}

func (s passedSockets) Accept() (net.Conn, error) {
	select {
	case conn := <-s.connected:
		return conn, nil
	case <-s.closed:
		return nil, net.ErrClosed
	}
}

func (s passedSockets) Close() error {
	s.close()

	return nil
}

func (passedSockets) Addr() net.Addr { return &net.UnixAddr{Name: "test", Net: "unix"} }

// noContainers are the containers of a proxy that has no guest. No order here reaches them.
type noContainers struct{ workloadproxyapi.Containers }

// workloadProxy is the proxy of one workload.
type workloadProxy struct {
	rig   *modelRig
	mine  claimed
	clock *serverlinktest.Clock
	link  *serverlink.Link
	model *modelsproxy.Module
	// network is what the supervisor connects through, at an address that stays.
	network *testNetwork
	// orders takes the supervisor's orders, as on the pipe between the two.
	orders *http.ServeMux
	// programs sends requests as programs of the workload do, each on a connection of its own.
	programs *http.Client
	// log is the proxy's, and seen is everything that reached the workload's programs.
	log, seen *serverLog

	// token is the newest token for models, and own is the supervisor's for the workload API.
	token, own string
}

// proxy starts the proxy of a new workload with the primary profile, with its link's clock standing still.
func (r *modelRig) proxy() *workloadProxy {
	t := r.t
	t.Helper()

	made := new(workloadProxy)
	made.rig, made.mine, made.clock = r, r.claims(primary), serverlinktest.NewClock()
	made.log, made.seen = new(serverLog), new(serverLog)
	made.network = newTestNetwork(t, strings.TrimPrefix(r.workloads, "https://"))

	var verbose slog.HandlerOptions

	verbose.Level = slog.LevelDebug
	log := slog.New(slog.NewTextHandler(made.log, &verbose))
	made.link = serverlink.New(serverlink.Config{Clock: made.clock, Log: log})

	model, err := modelsproxy.New(modelsproxy.Deps{
		Log: log, Profile: primary, Server: made.link.Client(spiffe.ServiceLLM), Hosts: nil,
	})
	if err != nil || model == nil {
		t.Fatal(err)

		return made // For the nil analyzer.
	}

	made.model = model
	made.run()
	made.programs = made.through()
	made.serveOrders()

	made.own = made.mine.token()
	made.renew()

	return made
}

// run runs the link, the model proxy, and the supervisor's part until the test ends.
func (p *workloadProxy) run() {
	ctx, cancel := context.WithCancel(context.Background())
	closed := make(chan struct{})
	sockets := passedSockets{
		connected: make(
			chan net.Conn,
		),
		closed: closed,
		close:  sync.OnceFunc(func() { close(closed) }),
	}

	var running sync.WaitGroup

	running.Go(func() { p.link.Serve(ctx, sockets) })
	running.Go(func() { p.connect(ctx, sockets) })
	running.Go(func() {
		err := p.model.Run(ctx)
		if err != nil {
			p.rig.t.Error(err)
		}
	})
	p.rig.t.Cleanup(func() {
		cancel()
		running.Wait()
	})
}

// connect passes the link a socket to the server each time that the link wants one, as the supervisor does.
func (p *workloadProxy) connect(ctx context.Context, sockets passedSockets) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.link.Wanted():
		}

		for passed := false; !passed; {
			// A server that's away refuses at once, and each try comes a moment after the last.
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Millisecond):
			}

			conn, err := new(net.Dialer).DialContext(ctx, "tcp", p.network.address())
			if err != nil {
				continue
			}

			select {
			case sockets.connected <- conn:
				passed = true
			case <-ctx.Done():
				_ = conn.Close()

				return
			}
		}
	}
}

// serveOrders serves the orders of the supervisor, as the proxy's program does.
func (p *workloadProxy) serveOrders() {
	orders, err := workloadproxyapi.New(
		workloadproxyapi.Deps{Containers: noContainers{Containers: nil}, Server: p.link},
	)
	if err != nil {
		p.rig.t.Fatal(err)
	}

	p.orders = http.NewServeMux()
	orders.RegisterHTTP(p.orders)
}

// give sends the proxy a set with this token for models, with the order that the supervisor sends.
func (p *workloadProxy) give(token string) {
	t := p.rig.t
	t.Helper()

	bundle := p.mine.holder.token.bundle

	certificates, err := bundle.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	order, err := json.Marshal(api.Access{
		Origin:      "https://" + p.network.address(),
		TrustDomain: bundle.TrustDomain().String(),
		TrustBundle: string(certificates),
		Llm: &api.AccessToken{
			Token:       token,
			ExpiresInMs: int((5 * time.Minute).Milliseconds()),
		},
		Api: nil,
	})
	if err != nil {
		t.Fatal(err)
	}

	answer := httptest.NewRecorder()
	p.orders.ServeHTTP(answer, httptest.NewRequestWithContext(
		t.Context(), http.MethodPut, "/v1/access", bytes.NewReader(order),
	))

	if answer.Code != http.StatusNoContent {
		t.Fatalf("PUT /v1/access: %d %s", answer.Code, answer.Body)
	}
}

// renew gets new tokens with the supervisor's own, and gives the proxy its new one.
func (p *workloadProxy) renew() {
	t := p.rig.t
	t.Helper()

	given := issued(t, p.rig.renew(p.rig.client, p.own, forWorkload, forModels))
	if len(given.Tokens) != 2 {
		t.Fatalf("%d tokens", len(given.Tokens))

		return
	}

	p.own, p.token = string(given.Tokens[0].Token), string(given.Tokens[1].Token)
	p.give(p.token)
}

// through returns a client whose every request goes to the model proxy, and trusts only the workload's authority.
func (p *workloadProxy) through() *http.Client {
	t := p.rig.t
	t.Helper()

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(p.model.CertificatePEM()) {
		t.Fatal("the proxy has no certificate of an authority")
	}

	transport := new(http.Transport)
	transport.DisableKeepAlives = true
	transport.DialTLSContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		conn, err := p.model.Dial(ctx, modelName, 443)
		if err != nil {
			return nil, err
		}

		config := new(tls.Config)
		config.MinVersion, config.RootCAs, config.ServerName = tls.VersionTLS13, roots, modelName

		return tls.Client(conn, config), nil
	}

	client := new(http.Client)
	client.Transport, client.Timeout = transport, startLimit

	return client
}

// heard keeps what reaches a program.
type heard struct {
	io.ReadCloser

	into *serverLog
}

func (h heard) Read(data []byte) (int, error) {
	count, err := h.ReadCloser.Read(data)
	_, _ = h.into.Write(data[:count])

	return count, err
}

// send sends a model request of a program. A change can make it another.
func (p *workloadProxy) send(
	ctx context.Context,
	body string,
	change ...func(*http.Request),
) opened {
	var none opened

	request, err := http.NewRequestWithContext(
		ctx, http.MethodPost, "https://"+modelName+"/v1/messages", strings.NewReader(body),
	)
	if err != nil || request == nil {
		none.err = err

		return none
	}

	request.Header.Set("Authorization", "Bearer placeholder")

	for _, one := range change {
		one(request)
	}

	response, err := p.programs.Do(request)
	if err != nil || response == nil {
		none.err = err

		return none
	}

	p.rig.t.Cleanup(func() { _ = response.Body.Close() })

	_ = response.Header.Write(p.seen)

	return opened{
		status: response.StatusCode, header: response.Header,
		body: heard{ReadCloser: response.Body, into: p.seen}, err: nil,
	}
}

// ask sends a model request, and reads its answer.
func (p *workloadProxy) ask(change ...func(*http.Request)) modelAnswer {
	return p.send(p.rig.t.Context(), whole, change...).read()
}

// answers asks for a model's answer, and expects it whole.
func (p *workloadProxy) answers() {
	t := p.rig.t
	t.Helper()

	got := p.ask()
	if got.broke != nil || got.status != http.StatusOK || got.body != wholeAnswer {
		t.Fatalf("a request of the workload: %s", got)
	}

	p.rig.provider.next(t)
}

// stream starts an answer, and reads its first piece. The request ends with ctx.
func (p *workloadProxy) stream(ctx context.Context) stream {
	t := p.rig.t
	t.Helper()

	started := make(chan opened, 1)

	go func() { started <- p.send(ctx, "stream") }()

	call := p.rig.provider.next(t)
	call.pieces <- "data: one\n"

	var answer opened

	select {
	case answer = <-started:
	case <-time.After(startLimit):
	}

	if answer.body == nil || answer.status != http.StatusOK {
		t.Fatalf("no stream: %d %v", answer.status, answer.err)

		return stream{call: nil, body: nil}
	}

	running := stream{call: call, body: answer.body}
	running.expect(t, "data: one\n")

	return running
}

// restart ends the server, with each of its connections, and starts it again.
func (p *workloadProxy) restart() {
	rig := p.rig
	rig.t.Helper()

	p.network.cut("")
	rig.stop()

	// The next run has a log of its own.
	rig.answers = append(rig.answers, rig.log.String())

	rig.start(rig.args...)
	p.network.cut(rig.workloads)
}

// refused says whether the link has asked for new tokens, because the server refused one.
func (p *workloadProxy) refused() bool {
	select {
	case <-p.link.Refused():
		return true
	default:
		return false
	}
}

// checkNoToken searches what reached the programs, the proxy's log, which has each of its errors, and the server's
// log, records and answers for every token and sign-in. The proxy writes no file.
func (p *workloadProxy) checkNoToken() {
	p.rig.t.Helper()

	p.rig.answers = append(p.rig.answers, p.seen.String(), p.log.String())
	p.rig.checkNothingRecorded()
}
