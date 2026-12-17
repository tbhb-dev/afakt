// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package oci

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/distribution/distribution/v3/configuration"
	"github.com/distribution/distribution/v3/registry/handlers"
	"github.com/sirupsen/logrus"

	// Register the filesystem and S3 drivers for Distribution storage configuration.
	_ "github.com/distribution/distribution/v3/registry/storage/driver/filesystem"
	_ "github.com/distribution/distribution/v3/registry/storage/driver/s3-aws"
)

// Start runs a loopback registry with temporary disk storage until the caller closes it.
func Start(ctx context.Context, log *slog.Logger) (string, func() error, error) {
	root, err := os.MkdirTemp("", "afakt-oci-*")
	if err != nil {
		return "", nil, fmt.Errorf("registry storage: %w", err)
	}

	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, errors.Join(fmt.Errorf("registry listen: %w", err), os.RemoveAll(root))
	}

	var cfg configuration.Configuration

	cfg.Storage = configuration.Storage{"filesystem": {"rootdirectory": root}}
	// Distribution uses the standard logrus logger. Keep startup chatter off the CLI JSON stream.
	logrus.SetLevel(logrus.ErrorLevel)

	app := handlers.NewApp(ctx, &cfg)

	const timeout = 5 * time.Second

	srv := &http.Server{ //nolint:exhaustruct_v5 // Use net/http defaults for optional hooks.
		Handler:           app,
		ReadHeaderTimeout: timeout,
	}

	addr := listener.Addr().String()
	go func() {
		err := srv.Serve(listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.ErrorContext(ctx, "registry stopped", "error", err)
		}
	}()

	return addr, func() error {
		drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
		defer cancel()

		return errors.Join(srv.Shutdown(drain), app.Shutdown(), os.RemoveAll(root))
	}, nil
}
