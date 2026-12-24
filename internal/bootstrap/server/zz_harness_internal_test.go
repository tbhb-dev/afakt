package server

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
)

type fileValues struct{ dir string }

func (f fileValues) path(key string) string {
	return filepath.Join(f.dir, base64.RawURLEncoding.EncodeToString([]byte(key)))
}

func (f fileValues) state() error {
	if _, err := os.Stat(f.dir + "/../locked"); err == nil {
		return port.ErrSecretStoreLocked
	}

	return nil
}

func (f fileValues) Put(_ context.Context, key string, value []byte) error {
	return os.WriteFile(f.path(key), value, 0o600)
}

func (f fileValues) Get(_ context.Context, key string) ([]byte, error) {
	if err := f.state(); err != nil {
		return nil, err
	}

	data, err := os.ReadFile(f.path(key))
	if err != nil {
		return nil, port.ErrSecretNotFound
	}

	return data, nil
}
func (f fileValues) Delete(_ context.Context, key string) error { return os.Remove(f.path(key)) }
func (f fileValues) List(_ context.Context, prefix string) ([]string, error) {
	var keys []string

	entries, _ := os.ReadDir(f.dir)
	for _, entry := range entries {
		key, _ := base64.RawURLEncoding.DecodeString(entry.Name())
		if strings.HasPrefix(string(key), prefix) {
			keys = append(keys, string(key))
		}
	}

	return keys, f.state()
}

func (f fileValues) Status(context.Context) (port.SecretValueStoreCapabilities, error) {
	return port.SecretValueStoreCapabilities{}, f.state()
}

func TestZZServer(t *testing.T) {
	dir := os.Getenv("HARNESS")
	if dir == "" {
		t.Skip()
	}

	state, values := dir+"/state", fileValues{dir + "/values"}
	if _, err := os.Stat(state + "/server.db"); err != nil {
		requireOK(t, os.MkdirAll(values.dir, 0o700))
		createProfile(t, state, values)
	}

	cfg := listenerConfig("127.0.0.1", dir+"/s.sock")
	cfg.Folders.Store, cfg.Folders.Link = state, state+"/link.sock"

	pem, err := os.ReadFile(dir + "/provider.pem")
	requireOK(t, err)

	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(pem)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	started := time.Now()
	err = run(ctx, log, cfg, values, nil, func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, "127.0.0.1:"+os.Getenv("PROVIDER"))
	}, roots)
	log.Info("run returned", "error", err, "after", time.Since(started).String())
}
