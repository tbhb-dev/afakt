// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloadproxy

import (
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

// maxOrder is the most bytes of an order. A container with a long command and environment fits.
const maxOrder = 8 << 20

var (
	errContainers  = errors.New("workload proxy: Deps.Containers is nil")
	errNameServers = errors.New("workload proxy: Deps.NameServers is nil")
)

// Containers is what the orders of the supervisor work on: the containers in the guest of one boot.
type Containers interface{ workloads.GuestContainers }

// NameServers takes the host's name servers, which the proxy asks.
type NameServers interface{ workloads.HostNameServers }

// Deps is what a Handler needs.
type Deps struct {
	Containers  Containers
	NameServers NameServers
}

// Handler serves the supervisor's orders.
type Handler struct {
	containers Containers
	servers    NameServers
}

var _ ServerInterface = (*Handler)(nil)

// New returns a handler of the orders.
func New(deps Deps) (*Handler, error) {
	if deps.Containers == nil {
		return nil, errContainers
	}

	if deps.NameServers == nil {
		return nil, errNameServers
	}

	return &Handler{containers: deps.Containers, servers: deps.NameServers}, nil
}

// RegisterHTTP adds the routes to mux.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	HandlerWithOptions(h, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: mux, Middlewares: nil, ErrorHandlerFunc: nil,
	})
}

// GetMessages sends each message as it comes, one to a line.
func (h *Handler) GetMessages(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "application/jsonl")
	writer.WriteHeader(http.StatusOK)

	controller := http.NewResponseController(writer)
	messages := h.containers.Messages()

	for controller.Flush() == nil {
		select {
		case message, open := <-messages:
			if !open || json.MarshalWrite(writer, wire(message)) != nil {
				return
			}

			_, err := writer.Write([]byte{'\n'})
			if err != nil {
				return
			}
		case <-request.Context().Done():
			return
		}
	}
}

// wire is a message as the API has it.
func wire(message workloads.ProxyMessage) api.Message {
	sent := api.Message{
		Type: api.MessageType(message.Kind), Certificate: nil, Stream: nil, Data: nil,
		Code: message.Code, Problem: nil,
	}

	if message.Certificate != "" {
		sent.Certificate = &message.Certificate
	}

	if message.Problem != "" {
		sent.Problem = &message.Problem
	}

	if message.Kind == workloads.ProxyOutput {
		sent.Stream = new(api.MessageStreamStdout)
		if message.Stream == workloads.GuestStderr {
			sent.Stream = new(api.MessageStreamStderr)
		}

		sent.Data = new(base64.StdEncoding.EncodeToString(message.Data))
	}

	return sent
}

// CreateContainer creates the main container.
func (h *Handler) CreateContainer(writer http.ResponseWriter, request *http.Request) {
	var order api.Container

	if !accept(writer, request, &order) {
		return
	}

	done(writer, h.containers.Create(request.Context(), container(order)))
}

func container(order api.Container) workloads.GuestContainer {
	var main workloads.GuestLandlock
	if order.MainLandlock != nil {
		main = workloads.GuestLandlock(*order.MainLandlock)
	}

	return workloads.GuestContainer{
		Name:   order.Name,
		Disk:   order.Disk,
		Digest: order.Digest,
		Names: list(
			order.Names,
		),
		Hold:       false,
		Args:       list(order.Args),
		WorkingDir: text(order.WorkingDir),
		ImageEnv: list(
			order.ImageEnv,
		),
		Env:   list(order.Env),
		User:  order.User,
		TTY:   false,
		Stdin: order.Stdin,
		Security: workloads.GuestSecurity{
			Main: main, Exec: workloads.GuestLandlock(order.ExecLandlock),
		},
		CACertificate: text(order.CaCertificate),
	}
}

func list(values *[]string) []string {
	if values == nil {
		return nil
	}

	return *values
}

func text(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

// StartContainer starts the main container.
func (h *Handler) StartContainer(writer http.ResponseWriter, request *http.Request) {
	done(writer, h.containers.Start(request.Context()))
}

// SendInput gives the main process its whole standard input. It takes the whole body first, so that the guest gets
// nothing of one that's cut short or over the limit.
func (h *Handler) SendInput(writer http.ResponseWriter, request *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, workloads.MaxProxyInput))
	if err != nil || int64(len(data)) != request.ContentLength {
		writer.WriteHeader(http.StatusBadRequest)

		return
	}

	done(writer, h.containers.SendInput(request.Context(), data))
}

// SignalContainer sends the main container a signal.
func (h *Handler) SignalContainer(writer http.ResponseWriter, request *http.Request) {
	var order api.Signal

	if !accept(writer, request, &order) {
		return
	}

	done(writer, h.containers.Signal(request.Context(), workloads.GuestSignal(order.Signal)))
}

// GetHealth asks the guest for its health.
func (h *Handler) GetHealth(writer http.ResponseWriter, request *http.Request) {
	health, err := h.containers.Health(request.Context())
	if err != nil {
		refuse(writer, err)

		return
	}

	answer(writer, http.StatusOK, api.Health{
		UptimeMs: int(health.Uptime.Milliseconds()), ContainerdReady: health.ContainerdReady,
	})
}

// SaveWorkspace shuts the guest down.
func (h *Handler) SaveWorkspace(writer http.ResponseWriter, request *http.Request) {
	saved, err := h.containers.Save(request.Context())
	if err != nil {
		refuse(writer, err)

		return
	}

	answer(writer, http.StatusOK, api.Saved{Workspace: saved})
}

// SetNameServers replaces the name servers that the guest's lookups go to.
func (h *Handler) SetNameServers(writer http.ResponseWriter, request *http.Request) {
	var order api.NameServers

	if !accept(writer, request, &order) {
		return
	}

	servers := make([]netip.AddrPort, 0, len(order.Servers))

	for _, given := range order.Servers {
		server, err := netip.ParseAddrPort(given)
		if err != nil {
			writer.WriteHeader(http.StatusBadRequest)

			return
		}

		servers = append(servers, server)
	}

	h.servers.SetServers(servers)
	writer.WriteHeader(http.StatusNoContent)
}

// accept reads an order. It answers one that it can't read.
func accept(writer http.ResponseWriter, request *http.Request, order any) bool {
	err := json.UnmarshalRead(
		http.MaxBytesReader(writer, request.Body, maxOrder), order, json.RejectUnknownMembers(true),
	)
	if err != nil {
		writer.WriteHeader(http.StatusBadRequest)

		return false
	}

	return true
}

func done(writer http.ResponseWriter, err error) {
	if err != nil {
		refuse(writer, err)

		return
	}

	writer.WriteHeader(http.StatusNoContent)
}

// refuse answers an order that didn't get done.
func refuse(writer http.ResponseWriter, failed error) {
	refusal := api.Refusal{Kind: api.RefusalKindInternal, Reason: "", Message: failed.Error()}

	if guest, ok := errors.AsType[*workloads.GuestError](failed); ok {
		refusal.Kind, refusal.Reason = kind(guest.Kind), guest.Reason
	}

	refusal.Reason = cut(refusal.Reason, workloads.MaxProxyReason)
	refusal.Message = cut(refusal.Message, workloads.MaxProxyProblem)

	answer(writer, http.StatusBadGateway, refusal)
}

func kind(guest workloads.GuestErrorKind) api.RefusalKind {
	switch guest {
	case workloads.GuestInvalid:
		return api.RefusalKindInvalid
	case workloads.GuestNotFound:
		return api.RefusalKindNotFound
	case workloads.GuestAlreadyExists:
		return api.RefusalKindAlreadyExists
	case workloads.GuestFailedPrecondition:
		return api.RefusalKindFailedPrecondition
	case workloads.GuestResourceExhausted:
		return api.RefusalKindResourceExhausted
	case workloads.GuestDeadlineExceeded:
		return api.RefusalKindDeadlineExceeded
	case workloads.GuestUnavailable:
		return api.RefusalKindUnavailable
	case workloads.GuestCanceled:
		return api.RefusalKindCanceled
	case workloads.GuestInternal:
	}

	return api.RefusalKindInternal
}

// cut shortens text to limit bytes of valid UTF-8.
func cut(text string, limit int) string {
	return strings.ToValidUTF8(text[:min(len(text), limit)], "")
}

func answer(writer http.ResponseWriter, status int, body any) {
	data, err := json.Marshal(body)
	if err != nil {
		data = nil // The supervisor refuses an answer without its body.
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)

	_, _ = writer.Write(data) // The supervisor is gone, and there's nobody to tell.
}
