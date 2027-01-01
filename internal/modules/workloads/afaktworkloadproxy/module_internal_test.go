// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/egress"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

// quiet is a Deps with a handover, and nothing of the world around the proxy.
func quiet(sent io.Reader) Deps {
	return Deps{
		Handover: sent, Ready: io.Discard, Log: slog.New(slog.DiscardHandler),
		Link: nil, Guests: nil, Control: nil, Servers: nil, Outside: nil, Roots: nil, Shield: nil,
	}
}

// answered sends a request of a program, and keeps the whole answer in said.
func (w *world) answered(
	client *http.Client,
	said *strings.Builder,
	url, host string,
) (int, string) {
	w.t.Helper()

	status, header, body := w.get(client, url, host)
	fmt.Fprintf(said, "%d %v %s\n", status, header, body)

	return status, body
}

// unsaid fails the test if the token is in an answer that the guest got, or in the proxy's log.
func (w *world) unsaid(answers string) {
	w.t.Helper()

	if strings.Contains(answers, madeUp) || strings.Contains(w.logs.String(), madeUp) {
		w.t.Errorf("the token is in an answer or in the log:\n%s\n%s", answers, w.logs.String())
	}
}

// A program's request reaches GitHub with the token in the place of its own header, and the answer comes back. A
// request with another Host fails. Safety: after all of them, the token is in no log of the proxy and in no answer to
// the guest.
func TestOnlyGitHubGetsTheToken(t *testing.T) {
	t.Parallel()

	around := start(t, nil)
	client := around.client()

	var said strings.Builder

	status, body := around.answered(client, &said, "https://api.github.com/user", "")
	if status != http.StatusOK || body != `{"login":"octo"}` {
		t.Errorf("want the site's answer, got %d %s", status, body)
	}

	requests, headers := around.github.all()
	if !slices.Equal(requests, []string{"GET /user"}) ||
		!slices.Equal(headers[0].Values("Authorization"), []string{"Bearer " + madeUp}) {
		t.Errorf("GitHub got %q with %q", requests, headers[0].Values("Authorization"))
	}

	// Another Host never goes on, with the token or without it.
	for _, host := range []string{elsewhere, "api.github.com.elsewhere.test", "api.github.com:80"} {
		status, _ = around.answered(client, &said, "https://api.github.com/user", host)
		if status != http.StatusBadRequest {
			t.Errorf("Host %s: got %d", host, status)
		}
	}

	if requests, _ = around.github.all(); len(requests) != 1 {
		t.Errorf("a request with another Host reached GitHub: %q", requests)
	}

	around.unsaid(said.String())
}

const (
	elsewhere = "elsewhere.test"
	ownHeader = "token the-program's-own" // What a program of the world sends.
)

// otherSites puts a site behind every name and port that isn't GitHub's API, and returns what the site got. The
// programs trust its certificates, so that their own sessions with it work.
func (w *world) otherSites(names []string) *asked {
	w.t.Helper()

	seen := new(asked)
	site := httptest.NewUnstartedServer(
		http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) { seen.note(request) }),
	)
	site.TLS = serverConfig(w.ca.server(w.t, names[0]), tls.VersionTLS13)
	site.TLS.Certificates = nil
	site.TLS.GetCertificate = func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		return new(w.ca.server(w.t, hello.ServerName)), nil
	}
	site.StartTLS()
	w.t.Cleanup(site.Close)

	address := site.Listener.Addr().String()

	w.outside.others = map[string]string{github + ":8443": address}
	for _, name := range names {
		w.outside.others[name+":443"] = address
	}

	return seen
}

// Safety: the proxy adds the token to no request for another host, whatever name the program connects to and whatever
// its request says in Host. Each name here leads to a site that could get it.
func TestNoOtherHostGetsTheToken(t *testing.T) {
	t.Parallel()

	around := start(t, nil)
	names := []string{"github.com", "uploads.github.com", github + "." + elsewhere, elsewhere}
	other := around.otherSites(names)
	hosts := []string{"", github, github + ":443", "github.com", elsewhere}
	client := around.client()

	var said strings.Builder

	// The other sites get only the program's own header, also when its request says that it's for GitHub's API.
	for _, name := range names {
		for _, host := range hosts {
			around.answered(client, &said, "https://"+name+"/user", host)
		}
	}

	around.answered(client, &said, "https://"+github+":8443/user", github)

	requests, headers := other.all()
	if len(requests) != len(names)*len(hosts)+1 {
		t.Errorf("the other sites got %d requests", len(requests))
	}

	for _, header := range headers {
		if !slices.Equal(header.Values("Authorization"), []string{ownHeader}) {
			t.Errorf("another site got %q", header.Values("Authorization"))
		}
	}

	if got, _ := around.github.all(); len(got) != 0 {
		t.Errorf("GitHub got %q for another name", got)
	}

	sent := around.askGitHub(client, &said, hosts)

	if got, _ := around.github.all(); len(got) != sent {
		t.Errorf("GitHub got %d requests, want %d", len(got), sent)
	}

	if after, _ := other.all(); len(after) != len(requests) {
		t.Errorf("a request for GitHub's name reached another site: %q", after)
	}

	around.unsaid(said.String())
}

// askGitHub connects to each spelling of GitHub's API with each Host. Only a request for that name may go on. It
// returns how many those were.
func (w *world) askGitHub(client *http.Client, said *strings.Builder, hosts []string) int {
	w.t.Helper()

	sent := 0

	for _, name := range []string{github, "API.GitHub.com", github + "."} {
		for _, host := range hosts {
			status, _ := w.answered(client, said, "https://"+name+"/user", host)

			// Without a Host of its own, a request has the name as the program spelled it.
			asks := strings.TrimSuffix(strings.ToLower(cmp.Or(host, name)), ":443")
			want := http.StatusBadRequest

			if asks == github {
				want, sent = http.StatusOK, sent+1
			}

			if status != want {
				w.t.Errorf("name %s, Host %q: got %d, want %d", name, host, status, want)
			}
		}
	}

	return sent
}

// What fails at the site passes back to the program, and a redirect too, which nothing follows. Safety: the token is in
// none of it.
func TestTheSiteRefusesOrRedirects(t *testing.T) {
	t.Parallel()

	around := start(t, nil)
	client := around.client()

	var said strings.Builder

	status, body := around.answered(
		client,
		&said,
		"https://api.github.com/broken",
		"api.github.com:443",
	)
	if status != http.StatusUnauthorized || body != `{"message":"Bad credentials"}` {
		t.Errorf("want the site's refusal, got %d %s", status, body)
	}

	status, _ = around.answered(client, &said, "https://api.github.com/moved", "")
	if status != http.StatusFound ||
		strings.Contains(strings.Join(around.outside.targets(), " "), "elsewhere") {
		t.Errorf("got %d, and the proxy dialed %q", status, around.outside.targets())
	}

	around.unsaid(said.String())
}

// A site that can't be reached gives an error without the token, in the answer and in the log.
func TestGitHubOutOfReach(t *testing.T) {
	t.Parallel()

	around := start(t, nil)
	around.outside.github = ""

	status, _, body := around.get(around.client(), "https://api.github.com/user", "")
	if status != http.StatusBadGateway || strings.Contains(body, madeUp) {
		t.Errorf("got %d %s", status, body)
	}

	logs := around.logs.String()
	if !strings.Contains(logs, "a request to GitHub's API failed") ||
		strings.Contains(logs, madeUp) {
		t.Errorf("the log is %q", logs)
	}
}

// Safety: a request to the model's name goes to the server's socket only as a model request, so a program can't ask the
// socket for the values of credentials.
func TestModelNameReachesOnlyTheModelRoute(t *testing.T) {
	t.Parallel()

	around := start(t, nil)

	status, _, body := around.get(
		around.client(),
		"https://llm.afakt.internal/v1/workloads/wl_1/credentials/values",
		"",
	)

	requests, _ := around.server.all()
	if status != http.StatusOK || body != "a model's answer" ||
		!slices.Equal(requests, []string{"POST /v1/llm/requests"}) {
		t.Errorf("got %d %q, and the server was asked %q", status, body, requests)
	}

	// The model's name leads nowhere on another port or in another spelling, also not to a dialer.
	for name, port := range map[string]uint16{modelName: 80, "LLM.afakt.internal.": 443} {
		_, made := around.programs.connect(t.Context(), t, name, port)

		select {
		case <-made.refused:
		case <-time.After(time.Minute):
			t.Errorf("%s:%d wasn't refused", name, port)
		}
	}

	if dialed := around.outside.targets(); len(dialed) != 0 {
		t.Errorf("the proxy dialed %q", dialed)
	}
}

// Every other destination gets the bytes as they are, both ways, with the end of each direction. One that can't be
// reached is refused.
func TestOtherDestinationsGetTheBytes(t *testing.T) {
	t.Parallel()

	around := start(t, nil)
	conn, _ := around.programs.connect(t.Context(), t, "echo.test", 7)

	_, err := io.WriteString(conn, "as it is")
	if err == nil {
		err = conn.CloseWrite()
	}

	if err != nil {
		t.Fatal(err)
	}

	back, err := io.ReadAll(conn)
	if err != nil || string(back) != "as it is" {
		t.Errorf("got %q and %v", back, err)
	}

	_, made := around.programs.connect(t.Context(), t, "nowhere.test", 443)

	select {
	case <-made.refused:
	case <-time.After(time.Minute):
		t.Error("a destination out of reach wasn't refused")
	}
}

// Without a credential, api.github.com is a destination like any other: the proxy reads none of it.
func TestWithoutACredential(t *testing.T) {
	t.Parallel()

	around := start(t, func(values *handover.Values) { values.Credentials = nil })
	if len(around.module.Hosts()) != 0 {
		t.Fatalf("want no host with a credential, got %v", around.module.Hosts())
	}

	conn, _ := around.programs.connect(t.Context(), t, github, 443)
	_ = conn.CloseWrite()
	_, _ = io.ReadAll(conn)

	if dialed := around.outside.targets(); !slices.Equal(dialed, []string{github + ":443"}) {
		t.Errorf("the proxy dialed %q", dialed)
	}
}

// sent gives the proxy one order, and returns the status and the body of the answer.
func sent(t *testing.T, order func() (*http.Response, error)) string {
	t.Helper()

	response, err := order()
	if err != nil || response == nil {
		t.Fatal(err)

		return ""
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	return strconv.Itoa(response.StatusCode) + " " + string(body)
}

const done = "204 "

// theEnd reads the messages until the output and the main process have ended.
func (w *world) theEnd() []string {
	w.t.Helper()

	var got []string

	for ended := 0; ended < 2; {
		said := w.message()

		text, err := json.Marshal(said)
		if err != nil {
			w.t.Fatal(err)
		}

		got = append(got, string(text))

		if said.Type == api.MessageTypeOutputEnd || said.Type == api.MessageTypeExited {
			ended++
		}
	}

	slices.Sort(got)

	return got
}

// The proxy carries out each order of the supervisor in the guest, and says what happens to the main container: its
// output, that some got lost, its end, and the guest's exit code.
func TestTheSupervisorsOrders(t *testing.T) {
	t.Parallel()

	around := start(t, nil)
	if !strings.HasPrefix(around.certificate, "-----BEGIN CERTIFICATE-----") {
		t.Errorf("the first message has %q", around.certificate)
	}

	around.createAndStart(t)

	want := []string{
		`{"code":7,"type":"exited"}`,
		`{"data":"aGVsbG8=","stream":"stdout","type":"output"}`,
		`{"type":"outputEnd"}`,
		`{"type":"outputGap"}`,
	}
	if got := around.theEnd(); !slices.Equal(got, want) {
		t.Errorf("the proxy said %q", got)
	}

	around.signalsHealthAndSave(t)
	around.askedInOrder(t)
}

func (w *world) createAndStart(t *testing.T) {
	t.Helper()

	created := sent(t, func() (*http.Response, error) {
		return w.supervisor.CreateContainer(t.Context(), api.Container{
			Name:          "main",
			Disk:          "image",
			Digest:        "sha256:" + strings.Repeat("a", 64),
			User:          "1000",
			Stdin:         false,
			Args:          new([]string{"true"}),
			ExecLandlock:  api.ContainerExecLandlockNone,
			MainLandlock:  new(api.ContainerMainLandlockLaunch),
			Names:         nil,
			Env:           new([]string{"A=b"}),
			ImageEnv:      nil,
			WorkingDir:    new("/workspace"),
			CaCertificate: &w.certificate,
		})
	})
	started := sent(
		t,
		func() (*http.Response, error) { return w.supervisor.StartContainer(t.Context()) },
	)

	if created != done || started != done {
		t.Fatalf("the create got %q, and the start %q", created, started)
	}
}

func (w *world) signalsHealthAndSave(t *testing.T) {
	t.Helper()

	signal := func(name api.SignalSignal) string {
		return sent(t, func() (*http.Response, error) {
			return w.supervisor.SignalContainer(t.Context(), api.Signal{Signal: name})
		})
	}
	health := sent(t, func() (*http.Response, error) { return w.supervisor.GetHealth(t.Context()) })

	for got, want := range map[string]string{
		signal(api.SignalSignalTERM): done,
		signal(api.SignalSignalKILL): `502 {"kind":"notFound","message":"` + errNoSite.Error() +
			`","reason":"no_container"}`,
		health: `200 {"containerdReady":true,"uptimeMs":3000}`,
	} {
		if got != want {
			t.Errorf("an order got %s, want %s", got, want)
		}
	}

	save := sent(
		t,
		func() (*http.Response, error) { return w.supervisor.SaveWorkspace(t.Context()) },
	)
	if save != `200 {"workspace":true}` {
		t.Errorf("the save got %s", save)
	}
}

// askedInOrder checks what the guest was asked: the clock comes before the container, which has what was ordered.
func (w *world) askedInOrder(t *testing.T) {
	t.Helper()

	asked := make([]string, 0, cap(w.orders))
	for len(w.orders) > 0 {
		asked = append(asked, <-w.orders)
	}

	if len(asked) != 5 || asked[0] != "clock" || !strings.HasPrefix(asked[1], "create ") ||
		asked[2] != "start main as main" || asked[3] != "signal main TERM" || asked[4] != "shutdown" {
		t.Fatalf("the guest was asked %q", asked)
	}

	for _, part := range []string{
		"Name:main", "Disk:image", "Args:[true]", "Env:[A=b]", "WorkingDir:/workspace", "User:1000",
		"Hold:false", "TTY:false", "Stdin:false", "Security:{Main:launch Exec:none}",
		"CACertificate:-----BEGIN CERTIFICATE-----",
	} {
		if !strings.Contains(asked[1], part) {
			t.Errorf("the container lacks %s", part)
		}
	}
}

// Safety: what the control socket says about an order that didn't get done is fixed text, apart from the guest's own
// refusal.
func TestRefusedOrders(t *testing.T) {
	t.Parallel()

	const (
		failed      = "the call to the guest failed"
		sessionGone = "session_ended"
		notPassed   = "relay_failed"
	)

	answered := func(status int, reason, message string) error {
		return &guestclient.GuestError{Status: status, Reason: reason, Message: message}
	}

	for _, one := range []struct {
		cause   error
		kind    workloads.GuestErrorKind
		reason  string
		message string
	}{
		{guestclient.ErrBusy, workloads.GuestResourceExhausted, "too_many_requests", guestclient.ErrBusy.Error()},
		{guestclient.ErrSlow, workloads.GuestDeadlineExceeded, "guest_slow", guestclient.ErrSlow.Error()},
		{guestclient.ErrSessionEnded, workloads.GuestUnavailable, sessionGone, "guest session ended"},
		{guestclient.ErrViolation, workloads.GuestUnavailable, sessionGone, "guest session ended"},
		{guestclient.ErrConnection, workloads.GuestUnavailable, notPassed, failed},
		{io.ErrUnexpectedEOF, workloads.GuestUnavailable, notPassed, failed},
		{answered(http.StatusOK, "r", "m"), workloads.GuestUnavailable, notPassed, failed},
		{answered(http.StatusBadRequest, "r", "m\xff"), workloads.GuestInvalid, "r", "m"},
		{answered(http.StatusNotFound, "", ""), workloads.GuestNotFound, "", ""},
		{answered(http.StatusConflict, "", ""), workloads.GuestAlreadyExists, "", ""},
		{answered(http.StatusPreconditionFailed, "", ""), workloads.GuestFailedPrecondition, "", ""},
		{answered(http.StatusTooManyRequests, "", ""), workloads.GuestResourceExhausted, "", ""},
		{answered(http.StatusGatewayTimeout, "", ""), workloads.GuestDeadlineExceeded, "", ""},
		{answered(http.StatusBadGateway, "", ""), workloads.GuestUnavailable, "", ""},
		{answered(http.StatusServiceUnavailable, "", ""), workloads.GuestUnavailable, "", ""},
		{answered(499, "", ""), workloads.GuestCanceled, "", ""},
		{answered(http.StatusInternalServerError, "", ""), workloads.GuestInternal, "", ""},
	} {
		got, ok := errors.AsType[*workloads.GuestError](refused(fmt.Errorf("ask: %w", one.cause)))
		if !ok || got.Kind != one.kind || got.Reason != one.reason || got.Error() != one.message {
			t.Errorf("%v: got %+v", one.cause, got)
		}
	}

	if refused(nil) != nil {
		t.Error("an order that's done isn't refused")
	}
}

// Without a supervisor's handler, the proxy doesn't start.
func TestNeedsASupervisor(t *testing.T) {
	t.Parallel()

	module := buildWithPrivateTargets(t, nil)
	module.RegisterModels(noModels{Models: nil})

	err := module.Run(t.Context())
	if !errors.Is(err, errSupervisor) {
		t.Errorf("want %v, got %v", errSupervisor, err)
	}
}

type noModels struct{ connections.Models }

// Liveness: an order that waits for the guest's sign-in ends with the proxy, and so do the messages, also when nobody
// reads them.
func TestOrdersEndWithoutAGuest(t *testing.T) {
	t.Parallel()

	containers := newContainers()
	failed := make(chan error, 1)

	go func() {
		_, err := containers.Save(t.Context())
		failed <- err
	}()

	containers.watch(func() { containers.send(message(workloads.ProxyOutputGap, nil)) })
	containers.abandon()
	containers.end()
	containers.watch(func() { t.Error("a proxy that ends sends nothing more") })

	err := <-failed

	got, ok := errors.AsType[*workloads.GuestError](err)
	if !ok || got.Reason != "session_ended" {
		t.Errorf("got %v", err)
	}

	_, open := <-containers.Messages()
	if open {
		t.Error("the messages are still open")
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	var none workloads.GuestContainer

	for _, err := range []error{
		newContainers().Create(canceled, none),
		newContainers().Start(canceled),
		newContainers().Signal(canceled, "TERM"),
	} {
		if err == nil {
			t.Error("an order without a guest was done")
		}
	}

	_, err = newContainers().Health(canceled)
	if err == nil {
		t.Error("a health without a guest was answered")
	}
}

// The proxy ends when the supervisor's socket ends.
func TestEndsWithTheSupervisor(t *testing.T) {
	t.Parallel()

	around := start(t, nil)
	// A connection that's still open doesn't keep the proxy.
	conn, _ := around.programs.connect(t.Context(), t, "echo.test", 7)

	_ = around.control.Close()
	around.ends(t)

	_ = conn.SetReadDeadline(time.Now().Add(time.Minute))

	_, err := io.ReadAll(conn)
	if errors.Is(err, net.ErrClosed) {
		t.Error(err)
	}
}

// ends waits for the proxy to end without an error.
func (w *world) ends(t *testing.T) {
	t.Helper()

	select {
	case err := <-w.done:
		w.done <- err // The cleanup waits for it too.

		if err != nil {
			t.Errorf("want no error, got %v", err)
		}
	case <-time.After(time.Minute):
		t.Fatal("the proxy didn't end")
	}
}

// stays fails the test if the proxy ends within a moment.
func (w *world) stays(t *testing.T) {
	t.Helper()

	select {
	case err := <-w.done:
		t.Fatalf("the proxy ended by itself: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
}

// createHeld creates and starts a main container that doesn't end, and reads its output to the end.
func createHeld(t *testing.T, around *world) {
	t.Helper()

	created := sent(t, func() (*http.Response, error) {
		return around.supervisor.CreateContainer(t.Context(), api.Container{
			Name:          "held",
			Disk:          "image",
			Digest:        "sha256:" + strings.Repeat("a", 64),
			User:          "1000",
			Stdin:         false,
			Args:          new([]string{"sleep"}),
			ExecLandlock:  api.ContainerExecLandlockNone,
			MainLandlock:  new(api.ContainerMainLandlockLaunch),
			WorkingDir:    new("/workspace"),
			Env:           nil,
			ImageEnv:      nil,
			CaCertificate: nil,
			Names:         nil,
		})
	})
	started := sent(
		t,
		func() (*http.Response, error) { return around.supervisor.StartContainer(t.Context()) },
	)

	if created != done || started != done {
		t.Fatalf("the create got %q, and the start %q", created, started)
	}

	for around.message().Type != api.MessageTypeOutputEnd {
		continue
	}
}

// Safety: a guest whose connection ends doesn't end the proxy, which says so and stays for the supervisor to decide
// what it was. It says nothing about an exit that it doesn't know. Liveness: it says so, refuses orders for the guest,
// and ends with the supervisor.
func TestStaysWithoutItsGuest(t *testing.T) {
	t.Parallel()

	for name, before := range map[string]func(*testing.T, *world){
		"before the container":        func(*testing.T, *world) {},
		"while the main process runs": createHeld,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			around := start(t, nil)
			before(t, around)

			_ = around.guestEnd.Close()

			said := around.message()
			if said.Type != api.MessageTypeDisconnected || said.Problem != nil {
				t.Fatalf("the proxy said %+v", said)
			}

			around.stays(t)

			health := sent(t, func() (*http.Response, error) {
				return around.supervisor.GetHealth(t.Context())
			})
			if !strings.HasPrefix(health, "502 ") || !strings.Contains(health, "session_ended") {
				t.Errorf("an order without a guest got %q", health)
			}

			_ = around.control.Close()
			around.ends(t)
		})
	}
}

// Liveness: the proxy says why, in place of the sign-in or after it, if the guest never signed in or broke the
// protocol. It stays then, too.
func TestSaysWhatWentWrongWithItsGuest(t *testing.T) {
	t.Parallel()

	for name, run := range map[string]struct {
		world func(*testing.T) *world
		want  string
	}{
		"no sign-in": {
			func(t *testing.T) *world {
				t.Helper()

				return launch(t, nil, true)
			},
			"connect to the guest",
		},
		"a broken protocol": {
			func(t *testing.T) *world {
				t.Helper()

				around := start(t, nil)
				close(around.programs)

				return around
			}, guestclient.ErrViolation.Error(),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			around := run.world(t)

			said := around.message()
			if said.Type != api.MessageTypeDisconnected || said.Problem == nil ||
				!strings.Contains(*said.Problem, run.want) {
				t.Fatalf("the proxy said %+v", said)
			}

			around.stays(t)
		})
	}
}

// Why the guest's connection ended is what says that it broke the protocol, if something does.
func TestLossOf(t *testing.T) {
	t.Parallel()

	ended, broke := guestclient.ErrSessionEnded, guestclient.ErrViolation

	for name, loss := range map[string]struct{ session, reports, want error }{
		"the session": {ended, errNoSite, ended},
		"its own":     {broke, errNoSite, broke},
		"the reports": {ended, broke, broke},
		"only them":   {nil, errNoSite, errNoSite},
		"neither":     {nil, nil, ended},
	} {
		got := lossOf(loss.session, loss.reports)
		if !errors.Is(got, loss.want) {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// Safety: a proxy that isn't shut in reads nothing from the guest or the supervisor.
func TestNeedsToBeShutIn(t *testing.T) {
	t.Parallel()

	module := buildWithPrivateTargets(t, nil)
	module.RegisterModels(noModels{Models: nil})

	err := module.RegisterSupervisor(func(workloads.GuestContainers, workloads.HostNameServers) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	})
	if err != nil {
		t.Fatal(err)
	}

	err = module.Run(t.Context())
	if !errors.Is(err, errNotShutIn) {
		t.Errorf("want %v, got %v", errNotShutIn, err)
	}

	module.shutIn = true

	err = module.Run(t.Context())
	if !errors.Is(err, errLink) {
		t.Errorf("want %v, got %v", errLink, err)
	}
}

// Safety: a proxy that can't say that it's shut in, or gets no values after it, fails and doesn't run.
func TestShutInFails(t *testing.T) {
	t.Parallel()

	gone, unheard := io.Pipe()
	_ = gone.Close()

	for name, one := range map[string]struct {
		ready io.Writer
		says  string
	}{
		"nobody hears it": {unheard, "tell the supervisor"},
		"no values come":  {io.Discard, "read the values of the credentials"},
	} {
		var sent bytes.Buffer

		document, _ := linkKeys(t)
		document.SandboxNameServers = []netip.Addr{netip.MustParseAddr("198.51.100.1")}

		err := document.Encode(&sent)
		if err != nil {
			t.Fatal(err)
		}

		// With both connections given, the proxy inherits nothing and this process isn't shut in.
		control, supervisor := net.Pipe()

		t.Cleanup(func() {
			_ = control.Close()
			_ = supervisor.Close()
		})

		deps := quiet(&sent)
		deps.Ready, deps.Guests, deps.Control, deps.Servers = one.ready, newFakePort(), control, noSockets()

		module, err := New(deps)
		if err != nil || module == nil {
			t.Fatal(err)

			return
		}

		err = module.ShutIn()
		if err == nil || !strings.Contains(err.Error(), one.says) || module.shutIn {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// Without the module models there's no authority, so the proxy doesn't start.
func TestNeedsTheModels(t *testing.T) {
	t.Parallel()

	var sent bytes.Buffer

	document, _ := linkKeys(t)

	err := document.Encode(&sent)
	if err != nil {
		t.Fatal(err)
	}

	module, err := New(quiet(&sent))
	if err != nil || module == nil {
		t.Fatal(err)

		return
	}

	err = module.Run(t.Context())
	if !errors.Is(err, errModels) {
		t.Errorf("want %v, got %v", errModels, err)
	}
}

func TestNewRefuses(t *testing.T) {
	t.Parallel()

	document, _ := linkKeys(t)
	document.HostKey = handover.NewKey([]byte("no key " + madeUp))

	var sent bytes.Buffer

	err := document.Encode(&sent)
	if err != nil {
		t.Fatal(err)
	}

	for _, text := range []string{"", sent.String()} {
		_, err := New(quiet(strings.NewReader(text)))
		if err == nil || strings.Contains(err.Error(), madeUp) {
			t.Errorf("got %v", err)
		}
	}
}

type readFunc func([]byte) (int, error)

func (f readFunc) Read(data []byte) (int, error) { return f(data) }

// Safety: the proxy keeps its memory out of crash reports before it reads any of the handover, which has the
// credentials. If the system refuses that, it reads none of it.
func TestShieldsBeforeTheHandover(t *testing.T) {
	t.Parallel()

	for _, refusal := range []error{nil, os.ErrPermission} {
		var steps []string

		deps := quiet(readFunc(func([]byte) (int, error) {
			steps = append(steps, "read")

			return 0, io.EOF
		}))
		deps.Shield = func() error {
			steps = append(steps, "shield")

			return refusal
		}

		_, err := New(deps)

		want := []string{"shield", "read"}
		if refusal != nil {
			want = want[:1]
		}

		if !slices.Equal(steps, want) || refusal != nil && !errors.Is(err, refusal) {
			t.Errorf("refusal %v: got %v after %q, want %q", refusal, err, steps, want)
		}
	}
}

func buildWithPrivateTargets(t *testing.T, allow []netip.AddrPort, networks ...netip.Prefix) *Module {
	t.Helper()

	document, _ := linkKeys(t)
	document.AllowPrivate = allow
	document.Networks = append(document.Networks, networks...)

	var sent bytes.Buffer

	err := document.Encode(&sent)
	if err != nil {
		t.Fatal(err)
	}

	module, err := New(quiet(&sent))
	if err != nil || module == nil {
		t.Fatal(err)

		return new(Module)
	}

	return module
}

// The default dialer enforces the egress policy and allows only the handover's private targets.
func TestDefaultDialerUsesEgressPolicy(t *testing.T) {
	t.Parallel()

	allowed := netip.MustParseAddrPort("10.0.0.1:443")
	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	denied := buildWithPrivateTargets(t, nil)
	for _, host := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254"} {
		_, err := denied.outside.Dial(canceled, host, 443)
		if !errors.Is(err, egress.ErrDenied) {
			t.Errorf("without AllowPrivate, dialing %s: got %v, want egress.ErrDenied", host, err)
		}
	}

	withAllowed := buildWithPrivateTargets(t, []netip.AddrPort{allowed})
	for _, host := range []string{"10.0.0.2", "127.0.0.1"} {
		_, err := withAllowed.outside.Dial(canceled, host, 443)
		if !errors.Is(err, egress.ErrDenied) {
			t.Errorf("unlisted target %s: got %v, want egress.ErrDenied", host, err)
		}
	}

	_, err := withAllowed.outside.Dial(canceled, "10.0.0.1", 443)
	if err == nil || errors.Is(err, egress.ErrDenied) {
		t.Errorf("allowed private target: got %v, want non-policy dial error", err)
	}
}

// The proxy asks each name server of the handover on port 53, also one on the host itself.
func TestEveryNameServerIsAsked(t *testing.T) {
	t.Parallel()

	document, _ := linkKeys(t)
	document.SandboxNameServers = []netip.Addr{
		netip.MustParseAddr("127.0.0.1"),
		netip.MustParseAddr("198.51.100.1"),
	}
	document.Networks = []netip.Prefix{netip.MustParsePrefix("198.51.100.1/24")}
	got := nameServers(document)

	want := []netip.AddrPort{
		netip.MustParseAddrPort("127.0.0.1:53"), netip.MustParseAddrPort("198.51.100.1:53"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Safety: the default dialer refuses the networks that the handover names as the host's, public addresses too.
func TestDefaultDialerKeepsTheHostsNetworksOut(t *testing.T) {
	t.Parallel()

	module := buildWithPrivateTargets(t, nil, netip.MustParsePrefix("93.184.216.34/24"))

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	for _, host := range []string{"93.184.216.34", "93.184.216.99"} {
		_, err := module.outside.Dial(canceled, host, 443)
		if !errors.Is(err, egress.ErrDenied) {
			t.Errorf("dialing %s: got %v, want egress.ErrDenied", host, err)
		}
	}
}
