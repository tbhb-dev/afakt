// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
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

func (c *containers) Input(_ context.Context, data []byte) error {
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

func ordersClient(t *testing.T, guest *containers) (string, *api.Client) {
	t.Helper()

	handler, err := workloadproxy.New(workloadproxy.Deps{Containers: guest})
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
		Name: "main", Disk: "image", Digest: "sha256:ab", User: "0", Args: nil, Env: nil,
		ImageEnv: nil, Names: nil, WorkingDir: nil, CaCertificate: nil, Stdin: true,
		ExecLandlock: api.ContainerExecLandlockNone,
		MainLandlock: new(api.ContainerMainLandlockWide),
	}

	return []string{
		answerOf(
			t,
			func() (*http.Response, error) { return client.CreateContainer(ctx, container) },
		),
		answerOf(t, func() (*http.Response, error) { return client.StartContainer(ctx) }),
		answerOf(t, func() (*http.Response, error) {
			return client.SendContainerInputWithBody(
				ctx, "application/octet-stream", strings.NewReader("a prompt"),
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

	if strings.Join(guest.orders, ",") != "create main wide,start,input a prompt,signal INT" {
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

	_, err := workloadproxy.New(workloadproxy.Deps{Containers: nil})
	if err == nil {
		t.Error("a handler without containers was made")
	}
}

// Safety: an input that didn't arrive as long as it was announced, or that's over the limit, doesn't reach the guest,
// so a process never sees the end of a cut one.
func TestWorkloadProxyRefusesACutInput(t *testing.T) {
	t.Parallel()

	const whole = "a prompt"

	for name, sent := range map[string]struct {
		body      io.Reader
		announced int64
	}{
		"cut off":              {strings.NewReader(whole[:4]), int64(len(whole))},
		"of an unknown length": {strings.NewReader(whole), -1},
		"over the limit": {
			strings.NewReader(strings.Repeat("a", workloads.MaxInputSize+1)),
			workloads.MaxInputSize + 1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			guest := &containers{failure: nil, messages: nil, orders: nil}

			handler, err := workloadproxy.New(workloadproxy.Deps{Containers: guest})
			if err != nil || handler == nil {
				t.Fatal(err)

				return
			}

			request := httptest.NewRequestWithContext(
				t.Context(), http.MethodPost, "/v1/container/input", sent.body,
			)
			request.ContentLength = sent.announced

			answer := httptest.NewRecorder()
			handler.SendContainerInput(answer, request)

			if answer.Code != http.StatusBadRequest || len(guest.orders) != 0 {
				t.Errorf("got %d, and the guest was asked %d times", answer.Code, len(guest.orders))
			}
		})
	}
}
