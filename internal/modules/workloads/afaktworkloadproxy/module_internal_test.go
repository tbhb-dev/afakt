// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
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
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/egress"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// quiet is a Deps with a handover, and nothing of the world around the proxy.
func quiet(sent io.Reader) Deps {
	return Deps{
		Handover: sent, Ready: io.Discard, Log: slog.New(slog.DiscardHandler),
		Guest: nil, Control: nil, Outside: nil, Roots: nil, Shield: nil,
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

	// The model route checks who listens on the server's socket.
	_, err := sockets.Peer(0)
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip("the proxy can't check the server's socket here: tbhb-dev/afakt#2500")
	}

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

	around := start(t, func(document *handover.Document) { document.Credentials = nil })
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

// read takes the next event of a task's output.
func read(t *testing.T, output *guestclient.Output) guestclient.Event {
	t.Helper()

	event, err := output.Next()
	if err != nil {
		t.Fatal(err)
	}

	return event
}

// The supervisor calls the guest on its socket, streams included, and the ready line has the workload's authority.
func TestTheSupervisorReachesTheGuest(t *testing.T) {
	t.Parallel()

	around := start(t, nil)

	if !strings.HasPrefix(around.ready.Certificate, "-----BEGIN CERTIFICATE-----") {
		t.Errorf("the ready line has %q", around.ready.Certificate)
	}

	session, err := guestclient.ConnectPlain(t.Context(), around.control)
	if err != nil || session == nil {
		t.Fatal(err)

		return
	}

	output, err := session.Output(t.Context(), "c1", 0)
	if err != nil || output == nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = output.Close() }()

	if first := read(t, output); string(first.Data) != "hello" {
		t.Errorf("got %q", first.Data)
	}

	if exit := read(t, output); exit.Code == nil || *exit.Code != 7 {
		t.Errorf("got %+v", exit)
	}

	_, err = output.Next()
	if !errors.Is(err, io.EOF) {
		t.Errorf("want the end of the output, got %v", err)
	}
}

// The proxy ends when the supervisor's socket ends, and when the guest's connection does.
func TestEndsWithEitherConnection(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(*world){
		"the supervisor's socket": func(around *world) { _ = around.control.Close() },
		"the guest's connection":  func(around *world) { _ = around.guestEnd.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			around := start(t, nil)
			// A connection that's still open doesn't keep the proxy.
			conn, _ := around.programs.connect(t.Context(), t, "echo.test", 7)

			end(around)

			select {
			case err := <-around.done:
				around.done <- err // The cleanup waits for it too.

				if err != nil {
					t.Errorf("want no error, got %v", err)
				}
			case <-time.After(time.Minute):
				t.Fatal("the proxy didn't end")
			}

			_ = conn.SetReadDeadline(time.Now().Add(time.Minute))

			_, err := io.ReadAll(conn)
			if errors.Is(err, net.ErrClosed) {
				t.Error(err)
			}
		})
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

func buildWithPrivateTargets(t *testing.T, allow []netip.AddrPort) *Module {
	t.Helper()

	document, _ := linkKeys(t)
	document.AllowPrivate = allow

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
