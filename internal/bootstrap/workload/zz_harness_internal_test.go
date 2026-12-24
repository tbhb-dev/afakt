package workload

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"testing"
	"time"
)

func TestZZSupervisor(t *testing.T) {
	dir := os.Getenv("HARNESS")
	if dir == "" {
		t.Skip()
	}

	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	proxy, pem, err := newModelProxy(log, "workload-1", "claude-code:try", dir+"/state/link.sock")
	requireOK(t, err)
	requireOK(t, os.WriteFile(dir+"/ca.pem", pem, 0o600))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go proxy.Run(ctx)

	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != "llm.afakt.internal:443" {
			log.Info("tunnel refused", "method", r.Method, "host", r.Host)
			w.WriteHeader(http.StatusBadGateway)

			return
		}

		up, err := proxy.Connect(ctx, "llm.afakt.internal", 443)
		if err != nil {
			log.Info("tunnel refused", "error", err.Error())
			w.WriteHeader(http.StatusBadGateway)

			return
		}

		log.Info("tunnel open")

		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}

		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\n")

		go func() {
			_, _ = io.Copy(up, conn)
			_ = up.CloseWrite()
		}()

		_, _ = io.Copy(conn, up)
		_ = up.Close()
		_ = conn.Close()

		log.Info("tunnel closed")
	})}

	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:"+os.Getenv("PROXY"))
	requireOK(t, err)
	context.AfterFunc(ctx, func() { _ = server.Close() })
	_ = server.Serve(listener)

	time.Sleep(100 * time.Millisecond)
}
