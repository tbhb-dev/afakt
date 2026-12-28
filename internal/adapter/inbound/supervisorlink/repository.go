// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	bundleLimit   = 2 * time.Minute  // For Git, before the answer starts.
	progressLimit = 30 * time.Second // For each part of the answer.
)

var errBrokeOff = errors.New("the bundle broke off")

// Repositories has the repositories of the launches that wait for a worker.
type Repositories interface {
	// Bundle makes the bundle of a launch, once. It returns [agent.ErrNoRepository] if the
	// launch has none, or none anymore. ctx limits only the making. The caller closes the
	// bundle.
	Bundle(ctx context.Context, launchID string) (workload.BundleInfo, io.ReadCloser, error)
}

// repository answers a worker with the bundle of its launch. Without repositories, no
// launch has one.
func repository(log *slog.Logger, repositories Repositories) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		// ServeMux would also send HEAD to a route for GET, and each call uses up the bundle.
		if request.Method != http.MethodGet {
			writer.Header().Set("Allow", http.MethodGet)
			http.Error(writer, "only GET", http.StatusMethodNotAllowed)

			return
		}

		// Git can take longer than the server's own limit.
		_ = http.NewResponseController(writer).SetWriteDeadline(time.Time{})

		ctx, launchID := request.Context(), request.PathValue("launch")

		err := answer(ctx, writer, repositories, launchID)
		if err != nil {
			repositoryProblem(ctx, log, writer, launchID, err)
		}
	}
}

func answer(
	ctx context.Context, writer http.ResponseWriter, repositories Repositories, launchID string,
) error {
	info, bundle, err := makeBundle(ctx, repositories, launchID)
	if err != nil {
		return err
	}

	defer func() { _ = bundle.Close() }()

	header := writer.Header()
	header.Set("Content-Type", "application/octet-stream")
	header.Set("Cache-Control", "no-store")
	header.Set("Content-Length", strconv.FormatInt(info.Size, 10))
	header.Set("Afakt-Repository-Source", info.Source)
	header.Set("Afakt-Repository-Commit", info.Commit)

	err = send(ctx, writer, bundle)
	if err != nil {
		return fmt.Errorf("%w: %w", errBrokeOff, err)
	}

	return nil
}

// repositoryProblem logs an error, and answers it if the answer hasn't started.
func repositoryProblem(
	ctx context.Context, log *slog.Logger, writer http.ResponseWriter, launchID string, err error,
) {
	switch {
	case errors.Is(err, errBrokeOff):
		// The worker knows the size, so it can't take a part for the whole.
		log.WarnContext(ctx, "no whole repository for a launch", "launch", launchID, "error", err)
	case errors.Is(err, agent.ErrNoRepository):
		http.Error(writer, "no repository", http.StatusNotFound)
	default:
		// The error can name the person's folder, so the log gets only its kind.
		log.WarnContext(ctx, "couldn't bundle the repository of a launch",
			"launch", launchID, "timeout", errors.Is(err, context.DeadlineExceeded))
		http.Error(writer, "no bundle", http.StatusInternalServerError)
	}
}

func makeBundle(
	ctx context.Context, repositories Repositories, launchID string,
) (workload.BundleInfo, io.ReadCloser, error) {
	if repositories == nil {
		return workload.BundleInfo{}, nil, agent.ErrNoRepository
	}

	ctx, cancel := context.WithTimeout(ctx, bundleLimit)
	defer cancel()

	return repositories.Bundle(ctx, launchID)
}

// send writes the bundle for as long as it gets ahead. The end of ctx also ends a write
// that waits for the worker.
func send(ctx context.Context, writer http.ResponseWriter, bundle io.Reader) error {
	control, ended := http.NewResponseController(writer), make(chan struct{})

	stop := context.AfterFunc(ctx, func() {
		defer close(ended)

		_ = control.SetWriteDeadline(time.Now())
	})
	defer func() {
		if !stop() {
			<-ended // Nobody may use the writer after the handler.
		}
	}()

	// It sets the limit first and then looks at ctx, whose end sets a limit too.
	extend := func() error {
		err := control.SetWriteDeadline(time.Now().Add(progressLimit))

		return errors.Join(err, ctx.Err())
	}

	// Without its other methods, the bundle can't write everything as one part.
	_, err := io.Copy(parts{writer, extend}, struct{ io.Reader }{bundle})
	if err != nil {
		return fmt.Errorf("send the bundle: %w", err)
	}

	err = extend()
	if err != nil {
		return err
	}

	return control.Flush()
}

// parts gives each write its own time limit.
type parts struct {
	io.Writer

	extend func() error
}

func (p parts) Write(data []byte) (int, error) {
	err := p.extend()
	if err != nil {
		return 0, err
	}

	return p.Writer.Write(data)
}
