// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/privatefolder"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const (
	workerLockFile     = "worker.lock"
	telemetryStopLimit = 5 * time.Second
	linkDialTimeout    = 5 * time.Second
	backoffMultiplier  = 2

	defaultProbeInitialBackoff = 100 * time.Millisecond
	defaultProbeMaxBackoff     = 5 * time.Second
	defaultProbeInterval       = 500 * time.Millisecond
)

var (
	errSharedWorkerFolder = errors.New(
		"a second worker needs its own --data-dir or AFAKT_STORAGE_ASSETS",
	)
	errRelativeLinkPath = errors.New("server link socket path must be absolute")
	errLinkNotSocket    = errors.New("server link path is a symlink or not a Unix socket")
	errLinkOtherUser    = errors.New("server link socket belongs to another user")
	errLinkPeerOther    = errors.New("server on link socket does not run as this user")
)

type probeTiming struct {
	initialBackoff time.Duration
	maxBackoff     time.Duration
	interval       time.Duration
}

func defaultProbeTiming() probeTiming {
	return probeTiming{
		initialBackoff: defaultProbeInitialBackoff,
		maxBackoff:     defaultProbeMaxBackoff,
		interval:       defaultProbeInterval,
	}
}

type workerLock struct {
	lock     *files.Lock
	path     string
	released atomic.Bool
}

// Held only reports a local release because the OS holds the file lock until unlock or exit.
func (l *workerLock) Held(context.Context) error {
	if l.released.Load() {
		return ownership.ErrServerLockLost
	}

	return nil
}

// Release frees the lock. Releasing twice succeeds.
func (l *workerLock) Release() error {
	if l.released.Swap(true) {
		return nil
	}

	err := l.lock.Unlock()
	if err != nil {
		return fmt.Errorf("release worker folder lock: %w", err)
	}

	return nil
}

func acquireWorkerFolder(
	ctx context.Context, dataDir string, log *slog.Logger,
) (*workerLock, string, error) {
	err := privatefolder.Prepare(ctx, log, dataDir, "worker")
	if err != nil {
		return nil, "", fmt.Errorf("prepare worker data folder: %w", err)
	}

	realDir, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		return nil, "", fmt.Errorf("resolve worker data folder: %w", err)
	}

	lockPath := filepath.Join(realDir, workerLockFile)

	err = atomicfile.Create(lockPath)
	if err != nil {
		return nil, "", fmt.Errorf("create worker lock file: %w", err)
	}

	lock, err := files.TryLock(lockPath, files.Exclusive)
	if errors.Is(err, files.ErrLocked) {
		return nil, "", fmt.Errorf(
			"another afakt worker uses the folder %s: %w", realDir, errSharedWorkerFolder,
		)
	}

	if err != nil {
		return nil, "", fmt.Errorf("lock worker data folder: %w", err)
	}

	return &workerLock{lock: lock, path: lockPath, released: atomic.Bool{}}, lockPath, nil
}

// linkConn owns the single HTTP client shared by every worker module and tracks
// whether the server's link.sock is currently reachable.
//
// cmd/afakt-server-next serves HTTP/1.1 on link.sock without unencrypted HTTP/2
// and exposes no health route there yet, so this client uses HTTP/1.1 and treats
// a verified Unix socket connection (same owner and peer user) as reachable.
type linkConn struct {
	socket string
	uid    int
	timing probeTiming
	//nolint:forbidigo // Local Unix socket transport verified by owner and peer UID.
	transport *http.Transport
	//nolint:forbidigo // Shared client for the local Unix socket server link.
	client    *http.Client
	reachable atomic.Bool
}

//nolint:forbidigo // Builds the single shared client for the local Unix socket server link.
func newLinkConn(socket string, timing probeTiming) *linkConn {
	link := &linkConn{
		socket:    socket,
		uid:       os.Geteuid(),
		timing:    timing,
		transport: nil,
		client:    nil,
		reachable: atomic.Bool{},
	}

	transport := new(http.Transport)
	transport.DialContext = link.dial

	client := new(http.Client)
	client.Transport = transport
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	link.transport = transport
	link.client = client

	return link
}

// dial opens a Unix socket connection to the server only if both the socket file
// and the peer process belong to this user, matching internal/adapter/outbound/serverapi.
func (l *linkConn) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	if !filepath.IsAbs(l.socket) {
		return nil, fmt.Errorf("%w: %q", errRelativeLinkPath, l.socket)
	}

	owner, err := files.SocketOwner(l.socket)

	switch {
	case errors.Is(err, errors.ErrUnsupported):
		return nil, fmt.Errorf("check server link socket: %w", err)
	case errors.Is(err, os.ErrInvalid):
		return nil, fmt.Errorf("%w: %q", errLinkNotSocket, l.socket)
	case err != nil:
		return nil, fmt.Errorf("server link socket unavailable: %w", err)
	case owner != l.uid:
		return nil, fmt.Errorf("%w: %q", errLinkOtherUser, l.socket)
	}

	//nolint:forbidigo // Local Unix socket dial bounded by linkDialTimeout.
	dialer := new(net.Dialer)
	dialer.Timeout = linkDialTimeout

	conn, err := dialer.DialUnix(ctx, "unix", nil, &net.UnixAddr{Name: l.socket, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("dial server link socket: %w", err)
	}

	// Re-check peer credentials after dial in case the socket path was replaced.
	err = sockets.CheckPeer(conn, l.uid, sockets.Peer)
	if err != nil {
		_ = conn.Close()

		return nil, fmt.Errorf("%w: %q: %w", errLinkPeerOther, l.socket, err)
	}

	return conn, nil
}

func (l *linkConn) ready(context.Context) bool {
	return l.reachable.Load()
}

func (l *linkConn) probe(ctx context.Context) error {
	probeCtx, cancel := context.WithTimeout(ctx, linkDialTimeout)
	defer cancel()

	conn, err := l.dial(probeCtx, "unix", l.socket)
	if err != nil {
		return err
	}

	_ = conn.Close()

	return nil
}

func (l *linkConn) run(ctx context.Context, log *slog.Logger) error {
	backoff := l.timing.initialBackoff
	wasReady := false
	logged := false

	for ctx.Err() == nil {
		var wait time.Duration

		wasReady, wait, backoff = l.probeStep(ctx, log, wasReady, logged, backoff)
		logged = true

		if !waitOrDone(ctx, wait) {
			break
		}
	}

	return nil
}

func (l *linkConn) probeStep(
	ctx context.Context,
	log *slog.Logger,
	wasReady, logged bool,
	backoff time.Duration,
) (bool, time.Duration, time.Duration) {
	err := l.probe(ctx)
	if ctx.Err() != nil {
		return wasReady, 0, backoff
	}

	if err == nil {
		l.reachable.Store(true)

		if !wasReady || !logged {
			log.InfoContext(ctx, "server link reachable")
		}

		return true, l.timing.interval, l.timing.initialBackoff
	}

	l.reachable.Store(false)

	if wasReady || !logged {
		log.WarnContext(ctx, "server link unreachable", "error", err, "retry_in", backoff)
	}

	return false, backoff, min(backoff*backoffMultiplier, l.timing.maxBackoff)
}

func waitOrDone(ctx context.Context, wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// connections holds the shared resources opened before modules start and closed
// after modules and health stop.
type connections struct {
	release   func()
	telemetry *telemetry.Providers
	link      *linkConn
}

// connect locks the data folder, starts telemetry, and prepares the shared HTTP
// client for the server's link.sock. It succeeds even when the server is not up yet.
func connect(
	ctx context.Context,
	log *slog.Logger,
	cfg workerConfig,
	version string,
	lookup func(string) (string, bool),
	timing probeTiming,
) (connections, error) {
	acquire := func(lockCtx context.Context) (ownership.Acquired, string, error) {
		lock, path, err := acquireWorkerFolder(lockCtx, cfg.dataDir, log)

		return ownership.Acquired{Lock: lock}, path, err
	}

	_, release, err := ownership.Take(ctx, acquire, nil, false, log)
	if err != nil {
		return connections{}, fmt.Errorf("acquire data folder lock: %w", err)
	}

	providers, err := telemetry.New(ctx, programName, version, lookup)
	if err != nil {
		release()

		return connections{}, fmt.Errorf("start telemetry: %w", err)
	}

	return connections{
		release:   release,
		telemetry: providers,
		link:      newLinkConn(cfg.linkSocket, timing),
	}, nil
}

// close closes idle link connections, flushes telemetry, and releases the folder lock last.
func (c connections) close(ctx context.Context) {
	if c.link != nil && c.link.transport != nil {
		c.link.transport.CloseIdleConnections()
	}

	if c.telemetry != nil {
		c.telemetry.Stop(telemetryStopLimit)
	}

	if c.release != nil {
		c.release()
	}
}
