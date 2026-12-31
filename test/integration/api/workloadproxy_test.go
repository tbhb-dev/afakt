// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"context"
	"errors"
	"io"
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

	handler, err := workloadproxy.New(workloadproxy.Deps{Containers: guest, NameServers: names})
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

	return []string{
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
		orderDone, orderDone, orderDone, orderDone,
		`200 {"containerdReady":true,"uptimeMs":1000}`,
		`200 {"workspace":true}`,
	}
	got := everyOrder(t, client)

	for at := range want {
		if got[at] != want[at] {
			t.Errorf("order %d got %q, want %q", at, got[at], want[at])
		}
	}

	if strings.Join(guest.orders, ",") != "create main wide,start,input prompt,signal INT" {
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

	for _, path := range []string{"/v1/container", "/v1/container/signal"} {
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

	_, err := workloadproxy.New(workloadproxy.Deps{Containers: nil, NameServers: new(nameServers)})
	if err == nil {
		t.Error("a handler without containers was made")
	}

	_, err = workloadproxy.New(workloadproxy.Deps{Containers: guest, NameServers: nil})
	if err == nil {
		t.Error("a handler without name servers was made")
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
