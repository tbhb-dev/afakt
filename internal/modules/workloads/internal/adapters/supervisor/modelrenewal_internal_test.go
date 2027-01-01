// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// The proxy's tokens for models, and what must never happen on the way to them.

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi/workloadapitest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/serverlink/serverlinktest"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

const (
	quoted      = "made-up-answer-that-nobody-may-see"
	modelsToken = "made-up.models.token." // Each has the number of its request behind it.
)

// modelWorld is the server's route for tokens, and a proxy that takes the sets of a supervisor.
type modelWorld struct {
	t        *testing.T
	access   handover.Access
	clock    *serverlinktest.Clock
	status   atomic.Int64
	body     string // In place of the usual one.
	requests atomic.Int32
	sets     atomic.Int32
	ends     sync.Map     // When each token ends, by clock, as the server issued it.
	expires  atomic.Int64 // When the proxy's token ends.
	log      record
}

func newModelWorld(t *testing.T, status int, body string) *modelWorld {
	t.Helper()

	made := new(modelWorld)
	made.t, made.body, made.clock = t, body, serverlinktest.NewClock()
	made.status.Store(int64(status))
	made.access = workloadapitest.Serve(t, made)

	return made
}

// ServeHTTP is the server's. It answers only the supervisor's request for a token for models.
func (m *modelWorld) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	token := modelsToken + strconv.Itoa(int(m.requests.Add(1)))

	asked, err := io.ReadAll(request.Body)
	if err != nil || request.Method != http.MethodPost || request.URL.Path != "/v1/token" ||
		string(asked) != `{"audiences":["llm"]}` ||
		request.Header.Get("Authorization") != "Bearer "+workloadapitest.Token {
		m.t.Errorf("the server got %s %s %s", request.Method, request.URL, asked)
	}

	status, body := int(m.status.Load()), m.body
	switch {
	case body != "":
	case status == http.StatusOK:
		const answer = `{"tokens":[{"audience":"llm","token":%q,"expiresInSeconds":300}],"trustBundle":%s}`

		body = fmt.Sprintf(answer, token, m.access.TrustBundle)
		m.ends.Store(token, m.clock.Now()+proxyLifetime)
	default:
		body = `{"code":"` + quoted + `","detail":"` + quoted + `"}`
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = io.WriteString(writer, body)
}

// take is the proxy's order for a new set, which has the token for models and no other.
func (m *modelWorld) take(writer http.ResponseWriter, request *http.Request) {
	var set api.Access

	sent, err := io.ReadAll(request.Body)
	if err == nil {
		err = json.Unmarshal(sent, &set)
	}

	if err == nil && set.Api == nil && set.Llm != nil &&
		!strings.Contains(string(sent), workloadapitest.Token) {
		if end, issued := m.ends.Load(set.Llm.Token); issued {
			at, _ := end.(time.Duration)
			m.expires.Store(int64(at))
			m.sets.Add(1)
		}
	} else {
		m.t.Errorf("the proxy got %s", sent)
	}

	writer.WriteHeader(http.StatusNoContent)
}

// left is how long the proxy's token still works.
func (m *modelWorld) left() time.Duration { return time.Duration(m.expires.Load()) - m.clock.Now() }

func (m *modelWorld) renewal() *ModelRenewal {
	m.t.Helper()

	made, err := NewModelRenewal(m.access, true)
	if err != nil || made == nil {
		m.t.Fatal(err)

		return new(ModelRenewal) // For the nil analyzer.
	}

	made.clock = m.clock

	return made
}

// serve runs the supervisor's part until the test ends, and returns how the proxy says that its token got refused.
func (m *modelWorld) serve() chan<- struct{} {
	m.t.Helper()

	// Not [pair]: nothing here needs a file descriptor, and it doesn't work on Windows.
	near, far := net.Pipe()
	other, connected := net.Pipe()
	proxy := new(http.Server)
	proxy.Handler, proxy.Protocols = http.HandlerFunc(m.take), new(http.Protocols)
	proxy.Protocols.SetUnencryptedHTTP2(true)

	var served sync.WaitGroup

	served.Go(func() { _ = proxy.Serve(newOneGuest(far)) })

	ctx, stop := context.WithCancel(context.Background())

	m.t.Cleanup(func() {
		stop()

		_ = proxy.Close()

		served.Wait()

		for _, end := range []net.Conn{near, far, other, connected} {
			_ = end.Close()
		}
	})

	orders, err := openOrders(ctx, near)
	if err != nil {
		m.t.Fatal(err)
	}

	said := &inbox{
		messages: nil,
		err:      nil,
		connect:  make(chan struct{}),
		refused:  make(chan struct{}, 1),
	}
	Server{Renewal: m.renewal(), Dial: new(net.Dialer).DialContext, Clock: m.clock}.
		serve(ctx, orders, said, connected, &m.log)

	return said.refused
}

// pass lets this much time go by on the clock, in steps.
func (m *modelWorld) pass(whole, step time.Duration) {
	m.t.Helper()

	end := m.clock.Now() + whole
	eventually(m.t, step, func() bool { return m.clock.Now() >= end }, m.clock)
}

// Over two hours the proxy always has a token with time left, although each lasts 5 minutes. It also gets a new one
// when it says that the server refused the one that it has.
func TestTheProxyAlwaysHasATokenForModels(t *testing.T) {
	t.Parallel()

	world := newModelWorld(t, http.StatusOK, "")
	refused := world.serve()

	eventually(t, 0, func() bool { return world.left() > 0 })

	// The clock moves too little for the token to get old.
	refused <- struct{}{}

	eventually(t, 10*time.Millisecond, func() bool { return world.sets.Load() > 1 }, world.clock)

	for end := world.clock.Now() + 2*time.Hour; world.clock.Now() < end; {
		world.clock.Advance(10 * time.Second)
		eventually(t, 50*time.Millisecond, func() bool {
			if world.left() <= 0 {
				t.Fatalf("no token %s before the end", end-world.clock.Now())
			}

			return world.left() >= renewBefore
		}, world.clock)
	}
}

// A server that's away for an hour gets a try about once a minute, each with one log line, and the proxy gets its
// token soon after the server is back.
func TestAServerThatsAwayGetsNoStormAndThenGivesAToken(t *testing.T) {
	t.Parallel()

	world := newModelWorld(t, http.StatusServiceUnavailable, "")
	world.serve()
	world.pass(time.Hour, 5*time.Second)

	tries, lines := world.requests.Load(), strings.Count(world.log.String(), "\n")
	if tries < 30 || tries > 130 || lines > int(tries) || lines < int(tries)-1 {
		t.Errorf("%d requests and %d log lines in an hour", tries, lines)
	}

	for _, secret := range []string{quoted, workloadapitest.Token, world.access.Origin[len("https://"):]} {
		if strings.Contains(world.log.String(), secret) {
			t.Errorf("the log has %q", secret)
		}
	}

	world.status.Store(http.StatusOK)

	start := world.clock.Now()
	eventually(t, time.Second, func() bool { return world.left() > 0 }, world.clock)

	if took := world.clock.Now() - start; took > 2*time.Minute {
		t.Errorf("the token came %s after the server", took)
	}
}

// After a refusal that no later try gets past, there's one log line and no further request.
func TestARefusalForGoodIsLoggedOnce(t *testing.T) {
	t.Parallel()

	for status, body := range map[int]string{
		http.StatusUnauthorized: "",
		http.StatusForbidden:    `{"code":"InstanceNotCurrent"}`,
	} {
		world := newModelWorld(t, status, body)
		refused := world.serve()

		eventually(t, 0, func() bool { return world.log.String() != "" })

		refused <- struct{}{}

		world.pass(time.Hour, time.Minute)

		if said := world.log.String(); world.requests.Load() != 1 ||
			strings.Count(said, "\n") != 1 {
			t.Errorf("%d: %d requests, and the log %q", status, world.requests.Load(), said)
		}

		renewal := world.renewal()
		ctx, cancel := context.WithCancel(t.Context())
		_, _ = renewal.Access(ctx) // The refusal.

		cancel()

		_, err := renewal.Access(ctx)
		if !errors.Is(err, context.Canceled) || world.requests.Load() != 2 {
			t.Errorf("%d: %v after %d requests", status, err, world.requests.Load())
		}
	}
}

func TestWithoutAModelAccountNoRequestGoesOut(t *testing.T) {
	t.Parallel()

	world := newModelWorld(t, http.StatusOK, "")

	renewal, err := NewModelRenewal(world.access, false)
	if err != nil || renewal == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	set, err := renewal.Access(t.Context())
	if err != nil || set.Check() != nil || set.LLM != nil || set.API != nil ||
		world.requests.Load() != 0 {
		t.Errorf("got %+v, %v after %d requests", set, err, world.requests.Load())
	}
}

// Never: a token to a server that the trust bundle doesn't prove.
func TestNoTokenForModelsFromAnotherServer(t *testing.T) {
	t.Parallel()

	world := newModelWorld(t, http.StatusOK, "")

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", loopback)
	if err != nil || listener == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	other := spiffetest.NewAuthority(t, workloadapitest.Domain).Server(t)
	world.access.Origin = workloadapitest.Listen(t, listener, other, world)

	_, err = world.renewal().Access(t.Context())
	if !errors.Is(err, workloadapi.ErrWrongServer) || world.requests.Load() != 0 {
		t.Errorf("got %v after %d requests", err, world.requests.Load())
	}
}

// Never: an error with a token, an answer, or an address, and a set out of a wrong answer.
func TestNoErrorOfTheRenewalQuotesAnything(t *testing.T) {
	t.Parallel()

	for body, status := range map[string]int{
		quoted: http.StatusOK,
		`{"tokens":[{"audience":"workload-api","token":"` + quoted + `"}]}`: http.StatusOK,
		`{"code":"` + quoted + `"}`:                                         http.StatusUnauthorized,
		`{"detail":"` + quoted + `"}`:                                       http.StatusForbidden,
		`[` + quoted:                                                        http.StatusInternalServerError,
		`"` + quoted + `"`:                                                  http.StatusFound,
	} {
		world := newModelWorld(t, status, body)
		address := world.access.Origin[len("https://"):]

		set, err := world.renewal().Access(t.Context())
		if err == nil || set.LLM != nil {
			t.Fatalf("%d %s: got a set", status, body)
		}

		// The same renewal's words when nothing answers.
		world.access.Origin = "https://127.0.0.1:2" // Nothing listens there.
		_, away := world.renewal().Access(t.Context())

		said := fmt.Sprint(err, away)
		for _, secret := range []string{quoted, workloadapitest.Token, address, "127.0.0.1"} {
			if !errors.Is(away, workloadapi.ErrAway) || strings.Contains(said, secret) {
				t.Errorf("%d %s: the errors have %q: %s", status, body, secret, said)
			}
		}
	}
}
