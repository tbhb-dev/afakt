// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/workloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

var errGuestGone = errors.New("the guest is gone")

// orderDone is the answer to an order without a body that got done.
const orderDone = "204 "

// containers stands in for the guest of one boot. With a failure, each order gets it.
type containers struct {
	failure  error
	messages []workloads.ProxyMessage
	orders   []string
}

func (c *containers) Messages() <-chan workloads.ProxyMessage {
	messages := make(chan workloads.ProxyMessage, len(c.messages))
	for _, message := range c.messages {
		messages <- message
	}

	close(messages)

	return messages
}

func (c *containers) Hydrate(
	_ context.Context, wanted workloads.GuestHydration,
) (workloads.WorkspaceStatus, error) {
	c.orders = append(c.orders, "hydrate "+wanted.Git.Repository+" "+wanted.Git.Ref)

	return workloads.WorkspaceStatus{Commit: "c0ffee", Branch: "agent/fix"}, c.failure
}

func (c *containers) Create(_ context.Context, container workloads.GuestContainer) error {
	c.orders = append(c.orders, "create "+container.Name+" "+string(container.Security.Main))

	return c.failure
}

func (c *containers) Start(context.Context) error {
	c.orders = append(c.orders, "start")

	return c.failure
}

func (c *containers) SendInput(_ context.Context, data []byte) error {
	c.orders = append(c.orders, "input "+string(data))

	return c.failure
}

func (c *containers) Signal(_ context.Context, signal workloads.GuestSignal) error {
	c.orders = append(c.orders, "signal "+string(signal))

	return c.failure
}

func (c *containers) Health(context.Context) (workloads.GuestHealth, error) {
	return workloads.GuestHealth{Uptime: time.Second, ContainerdReady: true}, c.failure
}

func (c *containers) Patch(_ context.Context, from string) ([]byte, error) {
	c.orders = append(c.orders, "patch "+from)

	return []byte("diff --git"), c.failure
}

func (c *containers) Save(context.Context) (bool, error) { return true, c.failure }

// nameServers records the name servers that the proxy got.
type nameServers struct{ got [][]netip.AddrPort }

func (n *nameServers) SetServers(servers []netip.AddrPort) { n.got = append(n.got, servers) }

func ordersClient(t *testing.T, guest *containers, servers ...*nameServers) (string, *api.Client) {
	t.Helper()

	names := new(nameServers)
	if len(servers) > 0 {
		names = servers[0]
	}

	handler, err := workloadproxy.New(workloadproxy.Deps{
		Containers: guest, NameServers: names, Server: newLink(),
	})
	if err != nil || handler == nil {
		t.Fatal(err)

		return "", new(api.Client)
	}

	routes := http.NewServeMux()
	handler.RegisterHTTP(routes)

	server := httptest.NewServer(routes)
	t.Cleanup(server.Close)

	client, err := api.NewClient(server.URL, api.WithHTTPClient(server.Client()))
	if err != nil || client == nil {
		t.Fatal(err)

		return "", new(api.Client)
	}

	return server.URL, client
}

// answerOf is the status and the body of an answer.
func answerOf(t *testing.T, send func() (*http.Response, error)) string {
	t.Helper()

	response, err := send()
	if err != nil || response == nil {
		t.Fatal(err)

		return ""
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	return strconv.Itoa(response.StatusCode) + " " + strings.TrimSpace(string(body))
}

func everyOrder(t *testing.T, client *api.Client) []string {
	t.Helper()

	ctx := t.Context()
	container := api.Container{
		Name:          "main",
		Disk:          "image",
		Digest:        "sha256:ab",
		User:          "0",
		Stdin:         true,
		Args:          nil,
		Env:           nil,
		ImageEnv:      nil,
		Names:         nil,
		WorkingDir:    nil,
		CaCertificate: nil,
		ExecLandlock:  api.ContainerExecLandlockNone,
		MainLandlock:  new(api.ContainerMainLandlockWide),
	}

	hydration := api.Hydrate{
		Uid: 1000, Gid: 1000, Names: nil,
		Git: api.HydrateGit{
			Repository: "https://example.test/widgets.git", Ref: new("v1"), Branch: nil,
			CreateBranch: false,
		},
	}

	return []string{
		answerOf(
			t,
			func() (*http.Response, error) { return client.HydrateWorkspace(ctx, hydration) },
		),
		answerOf(
			t,
			func() (*http.Response, error) { return client.CreateContainer(ctx, container) },
		),
		answerOf(t, func() (*http.Response, error) { return client.StartContainer(ctx) }),
		answerOf(t, func() (*http.Response, error) {
			return client.SendInputWithBody(
				ctx,
				"application/octet-stream",
				strings.NewReader("prompt"),
			)
		}),
		answerOf(t, func() (*http.Response, error) {
			return client.SignalContainer(ctx, api.Signal{Signal: api.SignalSignalINT})
		}),
		answerOf(t, func() (*http.Response, error) { return client.GetHealth(ctx) }),
		answerOf(t, func() (*http.Response, error) {
			return client.MakePatch(ctx, api.PatchOrder{From: "c0ffee"})
		}),
		answerOf(t, func() (*http.Response, error) { return client.SaveWorkspace(ctx) }),
	}
}

func TestWorkloadProxyOrders(t *testing.T) {
	t.Parallel()

	guest := &containers{
		failure: nil, orders: nil,
		messages: []workloads.ProxyMessage{{
			Kind: workloads.ProxyOutput, Stream: workloads.GuestStderr, Data: []byte("hi"),
			Certificate: "", Code: nil, Problem: "",
		}},
	}
	_, client := ordersClient(t, guest)

	want := []string{
		`200 {"branch":"agent/fix","commit":"c0ffee"}`,
		orderDone, orderDone, orderDone, orderDone,
		`200 {"containerdReady":true,"uptimeMs":1000}`,
		"200 diff --git",
		`200 {"workspace":true}`,
	}
	got := everyOrder(t, client)

	for at := range want {
		if got[at] != want[at] {
			t.Errorf("order %d got %q, want %q", at, got[at], want[at])
		}
	}

	asked := "hydrate https://example.test/widgets.git v1," +
		"create main wide,start,input prompt,signal INT,patch c0ffee"
	if strings.Join(guest.orders, ",") != asked {
		t.Errorf("the guest was asked %q", guest.orders)
	}

	messages := answerOf(
		t,
		func() (*http.Response, error) { return client.GetMessages(t.Context()) },
	)
	if messages != `200 {"data":"aGk=","stream":"stderr","type":"output"}` {
		t.Errorf("got %q", messages)
	}
}

// A guest's refusal reaches the caller with its kind, and its words cut to the limits.
func TestWorkloadProxyRefusals(t *testing.T) {
	t.Parallel()

	for kind, want := range map[workloads.GuestErrorKind]api.RefusalKind{
		workloads.GuestInternal:           api.RefusalKindInternal,
		workloads.GuestInvalid:            api.RefusalKindInvalid,
		workloads.GuestNotFound:           api.RefusalKindNotFound,
		workloads.GuestAlreadyExists:      api.RefusalKindAlreadyExists,
		workloads.GuestFailedPrecondition: api.RefusalKindFailedPrecondition,
		workloads.GuestResourceExhausted:  api.RefusalKindResourceExhausted,
		workloads.GuestDeadlineExceeded:   api.RefusalKindDeadlineExceeded,
		workloads.GuestUnavailable:        api.RefusalKindUnavailable,
		workloads.GuestCanceled:           api.RefusalKindCanceled,
	} {
		guest := &containers{
			messages: nil, orders: nil,
			failure: &workloads.GuestError{
				Kind:   kind,
				Reason: strings.Repeat("r", workloads.MaxProxyReason+1),
				Err:    errGuestGone,
			},
		}
		_, client := ordersClient(t, guest)

		for _, got := range everyOrder(t, client) {
			if got != `502 {"kind":"`+string(want)+`","message":"the guest is gone","reason":"`+
				strings.Repeat("r", workloads.MaxProxyReason)+`"}` {
				t.Errorf("kind %d got %q", kind, got)
			}
		}
	}
}

// An order that isn't one of the API's does nothing.
func TestWorkloadProxyRefusesAnotherOrder(t *testing.T) {
	t.Parallel()

	guest := &containers{failure: nil, messages: nil, orders: nil}
	address, _ := ordersClient(t, guest)

	for _, path := range []string{"/v1/container", "/v1/container/signal", "/v1/workspace/patch"} {
		request, err := http.NewRequestWithContext(
			t.Context(), http.MethodPost, address+path, strings.NewReader(`{"command":["sh"]}`),
		)
		if err != nil || request == nil {
			t.Fatal(err)

			return
		}

		got := answerOf(t, func() (*http.Response, error) { return http.DefaultClient.Do(request) })
		if got != "400 " || len(guest.orders) != 0 {
			t.Errorf("%s got %q and asked %q", path, got, guest.orders)
		}
	}

	for name, deps := range map[string]workloadproxy.Deps{
		"containers":   {Containers: nil, NameServers: new(nameServers), Server: newLink()},
		"name servers": {Containers: guest, NameServers: nil, Server: newLink()},
		"a link":       {Containers: guest, NameServers: new(nameServers), Server: nil},
	} {
		_, err := workloadproxy.New(deps)
		if err == nil {
			t.Error("a handler was made without", name)
		}
	}
}

// idle is a guest that says nothing, so that its stream of messages stays open.
type idle struct{ *containers }

func (idle) Messages() <-chan workloads.ProxyMessage { return nil }

// link stands in for the proxy's link to the server.
type link struct {
	sets            []serverlink.Access
	wanted, refused chan struct{}
}

func newLink() *link {
	return &link{sets: nil, wanted: make(chan struct{}, 1), refused: make(chan struct{}, 1)}
}

func (l *link) Replace(access serverlink.Access) error {
	err := access.Check()
	if err != nil {
		return fmt.Errorf("take the set: %w", err)
	}

	l.sets = append(l.sets, access)

	return nil
}

func (l *link) Wanted() <-chan struct{}  { return l.wanted }
func (l *link) Refused() <-chan struct{} { return l.refused }

const (
	modelToken   = "secret-model-token"
	refusedOrder = "400 "
)

// accessClient serves the orders with this link, over a guest that says nothing.
func accessClient(t *testing.T, taken *link) (string, *api.Client) {
	t.Helper()

	handler, err := workloadproxy.New(workloadproxy.Deps{
		Containers:  idle{&containers{failure: nil, messages: nil, orders: nil}},
		NameServers: new(nameServers),
		Server:      taken,
	})
	if err != nil || handler == nil {
		t.Fatal(err)

		return "", new(api.Client)
	}

	routes := http.NewServeMux()
	handler.RegisterHTTP(routes)

	server := httptest.NewServer(routes)
	t.Cleanup(server.Close)

	client, err := api.NewClient(server.URL, api.WithHTTPClient(server.Client()))
	if err != nil || client == nil {
		t.Fatal(err)

		return "", new(api.Client)
	}

	return server.URL, client
}

func goodAccess(t *testing.T) api.Access {
	t.Helper()

	bundle, err := spiffetest.NewAuthority(t, "prod.example.com").Bundle(t).Marshal()
	if err != nil {
		t.Fatal(err)
	}

	return api.Access{
		Origin:      "https://api.example.com:8443",
		TrustDomain: "prod.example.com",
		TrustBundle: string(bundle),
		Llm:         &api.AccessToken{Token: modelToken, ExpiresInMs: 1500},
		Api:         nil,
	}
}

// A set reaches the link with each of its parts, and one with a wrong part doesn't. No answer quotes a token.
func TestWorkloadProxyAccess(t *testing.T) {
	t.Parallel()

	taken := newLink()
	_, client := accessClient(t, taken)
	good := goodAccess(t)
	replace := func(access api.Access) string {
		return answerOf(
			t,
			func() (*http.Response, error) { return client.ReplaceAccess(t.Context(), access) },
		)
	}

	if got := replace(good); got != orderDone || len(taken.sets) != 1 {
		t.Fatalf("got %q and %d sets", got, len(taken.sets))
	}

	set := taken.sets[0]
	if set.Origin != good.Origin || set.Bundle.TrustDomain().String() != good.TrustDomain ||
		set.LLM == nil || set.LLM.Value.Reveal() != modelToken ||
		set.LLM.Left != 1500*time.Millisecond || set.API != nil {
		t.Errorf("the link got %+v", set)
	}
}

// A set with a wrong part leaves the link as it was.
func TestWorkloadProxyRefusesAWrongAccess(t *testing.T) {
	t.Parallel()

	taken := newLink()
	_, client := accessClient(t, taken)
	good := goodAccess(t)

	for name, change := range map[string]func(*api.Access){
		"trust domain": func(a *api.Access) { a.TrustDomain = "Not A Domain" },
		"bundle":       func(a *api.Access) { a.TrustBundle = "{}" },
		"origin":       func(a *api.Access) { a.Origin = "http://api.example.com" },
	} {
		wrong := good
		change(&wrong)

		got := answerOf(
			t,
			func() (*http.Response, error) { return client.ReplaceAccess(t.Context(), wrong) },
		)
		if got != refusedOrder || len(taken.sets) != 0 {
			t.Errorf("a wrong %s got %q", name, got)
		}
	}
}

// There's no place for another service's token: an order that's taken without one is refused with one.
func TestWorkloadProxyTakesNoOtherToken(t *testing.T) {
	t.Parallel()

	taken := newLink()
	address, _ := accessClient(t, taken)

	send := func(order any) string {
		body, err := json.Marshal(order)
		if err != nil {
			t.Fatal(err)
		}

		request, err := http.NewRequestWithContext(
			t.Context(), http.MethodPut, address+"/v1/access", bytes.NewReader(body),
		)
		if err != nil || request == nil {
			t.Fatal(err)

			return ""
		}

		request.Header.Set("Content-Type", "application/json")

		return answerOf(
			t,
			func() (*http.Response, error) { return http.DefaultClient.Do(request) },
		)
	}
	good := goodAccess(t)

	if got := send(good); got != orderDone || len(taken.sets) != 1 {
		t.Fatalf("the order without another token got %q and %d sets", got, len(taken.sets))
	}

	another := struct {
		api.Access

		WorkloadAPI *api.AccessToken `json:"workloadApi"`
	}{Access: good, WorkloadAPI: &api.AccessToken{Token: modelToken, ExpiresInMs: 1500}}

	if got := send(another); got != refusedOrder || len(taken.sets) != 1 {
		t.Errorf("a token for the workload API got %q and %d sets", got, len(taken.sets))
	}
}

// What the link has to say goes out with the other messages.
func TestWorkloadProxyLinkMessages(t *testing.T) {
	t.Parallel()

	taken := newLink()

	_, client := accessClient(t, taken)
	taken.wanted <- struct{}{}

	stream, err := client.GetMessages(t.Context())
	if err != nil || stream == nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = stream.Body.Close() }()

	lines := bufio.NewReader(stream.Body)
	next := func(want string) {
		line, err := lines.ReadString('\n')
		if err != nil || strings.TrimSpace(line) != want {
			t.Errorf("got %q, %v, want %q", line, err, want)
		}
	}

	next(`{"type":"connect"}`)

	taken.refused <- struct{}{}

	next(`{"type":"refused"}`)
}

// Nothing that prints a set or a token shows it.
func TestWorkloadProxyAccessPrintsAMask(t *testing.T) {
	t.Parallel()

	token := api.AccessToken{Token: modelToken, ExpiresInMs: 1}
	access := api.Access{
		Llm:         &token,
		Api:         &token,
		Origin:      "https://api.example.com",
		TrustBundle: "",
		TrustDomain: "",
	}

	var logged bytes.Buffer

	slog.New(slog.NewJSONHandler(&logged, nil)).
		Info("x", "access", access, "token", token, "pointer", &token)

	for _, printed := range []string{
		logged.String(), fmt.Sprint(access, token, &token, &access), fmt.Sprintf("%+v %#v %s", access, token, token),
	} {
		if strings.Contains(printed, "secret") && !strings.Contains(printed, "[secret]") ||
			strings.Contains(printed, modelToken) {
			t.Errorf("a token shows in %q", printed)
		}
	}
}

// The supervisor's name servers reach the proxy whole, and an entry that isn't an address with a port refuses all.
func TestWorkloadProxyNameServers(t *testing.T) {
	t.Parallel()

	servers := new(nameServers)
	_, client := ordersClient(t, &containers{failure: nil, messages: nil, orders: nil}, servers)

	for _, test := range []struct {
		send []string
		want string
	}{
		{[]string{"127.0.0.53:53", "[2606:4700::1111]:53"}, orderDone},
		{[]string{"127.0.0.53:53", "resolver.test:53"}, "400 "},
	} {
		got := answerOf(t, func() (*http.Response, error) {
			return client.SetNameServers(t.Context(), api.NameServers{Servers: test.send})
		})
		if got != test.want {
			t.Errorf("%q: got %q", test.send, got)
		}
	}

	want := []netip.AddrPort{
		netip.MustParseAddrPort("127.0.0.53:53"), netip.MustParseAddrPort("[2606:4700::1111]:53"),
	}
	if len(servers.got) != 1 || !slices.Equal(servers.got[0], want) {
		t.Errorf("the proxy got %v", servers.got)
	}
}
