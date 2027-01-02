// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloadproxy

import (
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

// maxOrder is the most bytes of an order. A container with a long command and environment fits.
const maxOrder = 8 << 20

var (
	errContainers  = errors.New("workload proxy: Deps.Containers is nil")
	errNameServers = errors.New("workload proxy: Deps.NameServers is nil")
	errServer      = errors.New("workload proxy: Deps.Server is nil")
)

// Containers is what the orders of the supervisor work on: the containers in the guest of one boot.
type Containers interface{ workloads.GuestContainers }

// NameServers takes the host's name servers, which the proxy asks.
type NameServers interface{ workloads.HostNameServers }

// Server is the proxy's link to the server.
type Server interface {
	// Replace takes what the proxy needs to reach the server, in place of all that it had.
	Replace(access serverlink.Access) error
	// Wanted receives when the link needs the supervisor to connect a socket.
	Wanted() <-chan struct{}
	// Refused receives when the server has refused a token.
	Refused() <-chan struct{}
}

// Deps is what a Handler needs.
type Deps struct {
	Containers  Containers
	NameServers NameServers
	Server      Server
}

// Handler serves the supervisor's orders.
type Handler struct {
	containers Containers
	servers    NameServers
	server     Server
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

	if deps.Server == nil {
		return nil, errServer
	}

	return &Handler{
		containers: deps.Containers, servers: deps.NameServers, server: deps.Server,
	}, nil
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
	wanted, refused := h.server.Wanted(), h.server.Refused()

	for controller.Flush() == nil {
		var said api.Message

		select {
		case message, open := <-messages:
			if !open {
				return
			}

			said = wire(message)
		case <-wanted:
			said = wire(linkMessage(workloads.ProxyConnect))
		case <-refused:
			said = wire(linkMessage(workloads.ProxyRefused))
		case <-request.Context().Done():
			return
		}

		if json.MarshalWrite(writer, said) != nil {
			return
		}

		_, err := writer.Write([]byte{'\n'})
		if err != nil {
			return
		}
	}
}

// linkMessage is a message about the link to the server, which has nothing but its kind.
func linkMessage(kind workloads.ProxyMessageKind) workloads.ProxyMessage {
	return workloads.ProxyMessage{
		Kind: kind, Certificate: "", Stream: 0, Data: nil, Code: nil, Problem: "",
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

// HydrateWorkspace puts the files of a repository into the workspace.
func (h *Handler) HydrateWorkspace(writer http.ResponseWriter, request *http.Request) {
	var order api.Hydrate

	if !accept(writer, request, &order) {
		return
	}

	status, err := h.containers.Hydrate(request.Context(), hydration(order))
	if err != nil {
		refuse(writer, err)

		return
	}

	said := api.Hydrated{Commit: cut(status.Commit, workloads.MaxProxyCommit), Branch: nil}
	if status.Branch != "" {
		said.Branch = new(cut(status.Branch, workloads.MaxProxyBranch))
	}

	answer(writer, http.StatusOK, said)
}

func hydration(order api.Hydrate) workloads.GuestHydration {
	return workloads.GuestHydration{
		UID: order.Uid, GID: order.Gid, Names: list(order.Names),
		Git: &workloads.JobGit{
			Repository:   order.Git.Repository,
			Ref:          text(order.Git.Ref),
			Branch:       text(order.Git.Branch),
			CreateBranch: order.Git.CreateBranch,
		},
	}
}

// ReplaceAccess takes a new set for the link to the server. Its answers quote nothing of the set, which has tokens.
func (h *Handler) ReplaceAccess(writer http.ResponseWriter, request *http.Request) {
	var order api.Access

	if !accept(writer, request, &order) {
		return
	}

	access, err := serverAccess(order)
	if err == nil {
		err = h.server.Replace(access)
	}

	if err != nil {
		writer.WriteHeader(http.StatusBadRequest)

		return
	}

	writer.WriteHeader(http.StatusNoContent)
}

func serverAccess(order api.Access) (serverlink.Access, error) {
	var none serverlink.Access

	domain, err := spiffe.ParseTrustDomain(order.TrustDomain)
	if err != nil {
		return none, fmt.Errorf("read the trust domain: %w", err)
	}

	bundle, err := spiffe.ParseBundle(domain, []byte(order.TrustBundle))
	if err != nil {
		return none, fmt.Errorf("read the trust bundle: %w", err)
	}

	return serverlink.Access{
		Origin: order.Origin,
		Bundle: bundle,
		LLM:    serverToken(order.Llm),
		API:    serverToken(order.Api),
	}, nil
}

func serverToken(given *api.AccessToken) *serverlink.Token {
	if given == nil {
		return nil
	}

	return &serverlink.Token{
		Value: spiffe.NewSecret(
			given.Token,
		),
		Left: time.Duration(given.ExpiresInMs) * time.Millisecond,
	}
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
