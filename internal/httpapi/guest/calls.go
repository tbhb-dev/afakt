// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest

import (
	"context"
	"errors"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

var _ ServerInterface = (*Handler)(nil)

// serve runs one call and sends what it answers.
func (h *Handler) serve(writer http.ResponseWriter, request *http.Request, spec call, task work) {
	result, err := h.run(request.Context(), spec, task)
	_ = answer(writer, result, err) // The host has the failure in its answer.
}

// accept reads a request's JSON into params and checks it. It answers a request that it refuses, and reports
// whether the call goes on.
func accept[T any](
	writer http.ResponseWriter, request *http.Request, params *T, check func(T) error,
) bool {
	err := decode(writer, request, params)
	if err == nil {
		err = check(*params)
	}

	if err != nil {
		fail(writer, err)
	}

	return err == nil
}

// Health says whether the guest works.
func (h *Handler) Health(writer http.ResponseWriter, request *http.Request) {
	spec := ordinary(quickLimit)
	spec.health = true

	h.serve(writer, request, spec, func(ctx context.Context) (any, error) {
		health, err := h.guest.Health(ctx)

		return guestclient.Health{
			UptimeMs:        int(health.Uptime.Milliseconds()),
			ContainerdReady: &health.ContainerdReady,
		}, err
	})
}

// Hello hears the host's first call.
func (h *Handler) Hello(writer http.ResponseWriter, request *http.Request) {
	h.serve(writer, request, ordinary(quickLimit), func(ctx context.Context) (any, error) {
		return guestclient.Hello{}, h.guest.Hello(ctx)
	})
}

// SyncClock sets the guest's clock.
func (h *Handler) SyncClock(writer http.ResponseWriter, request *http.Request) {
	var params guestclient.Clock
	if !accept(writer, request, &params, checkClock) {
		return
	}

	h.serve(writer, request, ordinary(quickLimit), func(ctx context.Context) (any, error) {
		now, err := time.Parse(time.RFC3339Nano, params.Now)
		if err != nil {
			return nil, invalid(err)
		}

		return nil, h.guest.SetClock(ctx, now)
	})
}

// CreateContainer creates a container.
func (h *Handler) CreateContainer(writer http.ResponseWriter, request *http.Request) {
	var params guestclient.ContainerCreate
	if !accept(writer, request, &params, checkContainer) {
		return
	}

	h.serve(writer, request, ordinary(0), func(ctx context.Context) (any, error) {
		applied, err := h.guest.CreateContainer(ctx, container(params))

		return guestclient.ContainerCreated{Applied: security(applied)}, err
	})
}

func container(params guestclient.ContainerCreate) workloads.GuestContainer {
	var main workloads.GuestLandlock
	if params.Security.Main != nil {
		main = workloads.GuestLandlock(params.Security.Main.Landlock)
	}

	return workloads.GuestContainer{
		Name:       params.Name,
		Disk:       params.Disk,
		Digest:     params.Digest,
		Hold:       params.Hold,
		Names:      texts(params.Names),
		Args:       texts(params.Args),
		WorkingDir: text(params.WorkingDir),
		ImageEnv:   texts(params.ImageEnv),
		Env:        texts(params.Env),
		User:       params.User,
		TTY:        params.Tty,
		Stdin:      params.Stdin,
		Security: workloads.GuestSecurity{
			Main: main, Exec: workloads.GuestLandlock(params.Security.Exec.Landlock),
		},
		CACertificate: text(params.CaCertificate),
	}
}

func security(applied workloads.GuestSecurity) guestclient.Security {
	result := guestclient.Security{
		Exec: guestclient.TaskSecurity{Landlock: guestclient.LandlockRules(applied.Exec)},
		Main: nil,
	}
	if applied.Main != "" {
		result.Main = &guestclient.TaskSecurity{Landlock: guestclient.LandlockRules(applied.Main)}
	}

	return result
}

// StartContainer starts a created container.
func (h *Handler) StartContainer(
	writer http.ResponseWriter,
	request *http.Request,
	name guestclient.ContainerName,
) {
	var params guestclient.ContainerStart
	if !accept(writer, request, &params, checkStart) {
		return
	}

	h.serve(writer, request, ordinary(0), func(ctx context.Context) (any, error) {
		started, err := h.guest.StartContainer(ctx, workloads.GuestStart{
			Container: name, TaskID: text(params.TaskId), Size: size(params.TtySize),
		})

		return guestclient.Started{Started: started}, err
	})
}

// SignalContainer sends a signal to a container's first process.
func (h *Handler) SignalContainer(
	writer http.ResponseWriter,
	request *http.Request,
	name guestclient.ContainerName,
) {
	h.signal(writer, request, func(ctx context.Context, signal workloads.GuestSignal) error {
		return h.guest.SignalContainer(ctx, name, signal)
	})
}

// SignalTask sends a signal to a command.
func (h *Handler) SignalTask(
	writer http.ResponseWriter,
	request *http.Request,
	callID guestclient.TaskId,
) {
	h.signal(writer, request, func(ctx context.Context, signal workloads.GuestSignal) error {
		return h.guest.SignalTask(ctx, callID, signal)
	})
}

func (h *Handler) signal(
	writer http.ResponseWriter, request *http.Request,
	send func(context.Context, workloads.GuestSignal) error,
) {
	var params guestclient.Signal
	if !accept(writer, request, &params, checkSignal) {
		return
	}

	h.serve(writer, request, ordinary(0), func(ctx context.Context) (any, error) {
		return nil, send(ctx, workloads.GuestSignal(params.Signal))
	})
}

// Exec starts a command.
func (h *Handler) Exec(writer http.ResponseWriter, request *http.Request) {
	var params guestclient.Exec
	if !accept(writer, request, &params, checkExec) {
		return
	}

	spec := ordinary(0)
	spec.id = params.Id

	h.serve(writer, request, spec, func(ctx context.Context) (any, error) {
		started, err := h.guest.Exec(ctx, workloads.GuestCommand{
			ID:        params.Id,
			Container: text(params.Container),
			Args:      params.Command.Args,
			Env:       texts(params.Command.Env),
			Dir:       text(params.Command.Dir),
			TTY:       params.Tty != nil && *params.Tty,
			Size:      size(params.TtySize),
		})

		return guestclient.Started{Started: started}, err
	})
}

// CancelCall cancels an exec or a diff. It doesn't wait for it, and isn't counted.
func (h *Handler) CancelCall(
	writer http.ResponseWriter,
	_ *http.Request,
	callID guestclient.TaskId,
) {
	h.cancel(callID)
	writer.WriteHeader(http.StatusNoContent)
}

// Shutdown ends the containers and saves the disks. Serve returns once the answer has left.
func (h *Handler) Shutdown(writer http.ResponseWriter, request *http.Request) {
	var params guestclient.Shutdown
	if !accept(writer, request, &params, checkShutdown) {
		return
	}

	grace := time.Duration(number(params.GraceMs)) * time.Millisecond
	spec := ordinary(saveLimit + grace)
	spec.shutdown = true

	result, err := h.run(request.Context(), spec, func(ctx context.Context) (any, error) {
		saved, err := h.guest.Shutdown(ctx, grace)
		result := guestclient.ShutdownResult{Saved: []guestclient.SavedDisk{}}

		for _, disk := range saved {
			result.Saved = append(result.Saved, guestclient.SavedDisk(disk))
		}

		return result, err
	})

	// A shutdown that already runs reports for itself.
	if errors.Is(err, errShutdown) {
		fail(writer, err)

		return
	}

	defer h.stopping.Done()

	err = answer(writer, result, err)
	if err == nil {
		err = http.NewResponseController(writer).Flush()
	}

	h.off <- err
}
