// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmproxy"
)

const (
	agyPostHead = "POST /token HTTP/1.1\r\nHost: oauth2.googleapis.com\r\n"
	wantOKReply = "200  true {\"access_token\":\"placeholder\",\"expires_in\":3600," +
		"\"token_type\":\"Bearer\"}<nil>"
	sizedMode   = "sized"
	chunkedMode = "chunked"
	trailerMode = "trailer"
	tooLargeReq = "413 request-too-large true "
	invalidReq  = "400 invalid-request true "
)

func pipeToken(t *testing.T, req string) (string, <-chan struct{}) {
	t.Helper()

	near, far := net.Pipe()
	done := make(chan struct{})

	go func() {
		defer close(done)

		llmproxy.ServeToken(context.Background(), far, network.AgyOAuthHost)
	}()

	t.Cleanup(func() { _ = near.Close() })

	cli := agent{Conn: near, answers: bufio.NewReader(near)}
	cli.send(req)

	return cli.receive(t), done
}

func TestTokenResponder(t *testing.T) {
	t.Parallel()

	checkContinue(t)

	big := strings.Repeat("a", 64<<10+1)

	for _, row := range [][2]string{
		{fmt.Sprintf("%sContent-Length: %d\r\n\r\n%s", agyPostHead, len(big), big), tooLargeReq},
		{fmt.Sprintf("%sTransfer-Encoding: chunked\r\n\r\n%x\r\n%s\r\n0\r\n\r\n",
			agyPostHead, len(big), big), tooLargeReq},
		{agyPostHead + "Transfer-Encoding: chunked\r\n\r\n0\r\nX-T: 1\r\n\r\n", invalidReq},
		{agyPostHead + "Transfer-Encoding: chunked\r\n\r\nzz\r\n", invalidReq},
	} {
		if got, _ := pipeToken(t, row[0]); !strings.HasPrefix(got, row[1]) {
			t.Fatalf("got %q, want %q", got, row[1])
		}
	}

	rapid.Check(t, func(run *rapid.T) {
		req, want := drawReq(run)
		if got, _ := pipeToken(t, req); !strings.HasPrefix(got, want) {
			run.Fatalf("got %q, want %q", got, want)
		}
	})
}

func checkContinue(t *testing.T) {
	t.Helper()

	near, far := net.Pipe()

	t.Cleanup(func() { _ = near.Close() })

	go llmproxy.ServeToken(t.Context(), far, network.AgyOAuthHost)

	cli := agent{Conn: near, answers: bufio.NewReader(near)}

	cli.send(agyPostHead + "Expect: 100-continue\r\nContent-Length: 2\r\n\r\n")

	if got := cli.receive(t); !strings.HasPrefix(got, "100 ") {
		t.Fatalf("interim: %q", got)
	}

	cli.send("ok")

	if got := cli.receive(t); got != wantOKReply {
		t.Fatalf("reply: %q", got)
	}
}

func drawReq(run *rapid.T) (string, string) {
	method := rapid.SampledFrom([]string{http.MethodPost, http.MethodGet, http.MethodHead}).
		Draw(run, "m")
	target := rapid.SampledFrom([]string{"/token", "/token?x=1", "/token/", "/tokeninfo"}).
		Draw(run, "t")
	host := rapid.SampledFrom([]string{
		network.AgyOAuthHost, network.AgyOAuthHost + ":443", upperAgyHost, "evil",
	}).Draw(run, "h")
	hdr := rapid.SampledFrom([]string{"", "Upgrade: websocket\r\n"}).Draw(run, "u")
	mode := rapid.SampledFrom([]string{"", sizedMode, chunkedMode, trailerMode}).Draw(run, "mode")
	size := rapid.SampledFrom([]int{0, 16, 64 << 10, 64<<10 + 1}).Draw(run, "sz")
	req := formatTokenReq(
		fmt.Sprintf("%s %s HTTP/1.1\r\nHost: %s\r\n%s", method, target, host, hdr), mode, size,
	)

	return req, wantTokenReply(method, target, host, hdr != "", mode, size)
}

func formatTokenReq(head, mode string, size int) string {
	switch mode {
	case sizedMode:
		return fmt.Sprintf("%sContent-Length: %d\r\n\r\n%s", head, size, strings.Repeat("a", size))
	case chunkedMode:
		if size == 0 {
			return head + "Transfer-Encoding: chunked\r\n\r\n0\r\n\r\n"
		}

		return fmt.Sprintf("%sTransfer-Encoding: chunked\r\n\r\n%x\r\n%s\r\n0\r\n\r\n",
			head, size, strings.Repeat("a", size))
	case trailerMode:
		return head + "Transfer-Encoding: chunked\r\n\r\n0\r\nX-T: 1\r\n\r\n"
	default:
		return head + "\r\n"
	}
}

func validTokenHost(host string) bool {
	return strings.EqualFold(host, network.AgyOAuthHost) ||
		strings.EqualFold(host, network.AgyOAuthHost+":443")
}

func wantTokenReply(method, target, host string, upg bool, mode string, size int) string {
	switch {
	case !validTokenHost(host):
		return "400 ambiguous-authority true "
	case upg:
		return "426 upgrade-refused true "
	case method != http.MethodPost || target != "/token":
		return "404 route-not-allowed true "
	case (mode == sizedMode || mode == chunkedMode) && size > 64<<10:
		return tooLargeReq
	case mode == trailerMode:
		return invalidReq
	default:
		return wantOKReply
	}
}

func TestTokenBodyTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		got, done := pipeToken(t, agyPostHead+"Content-Length: 10\r\n\r\nab")

		if !strings.HasPrefix(got, "408 request-timeout true ") ||
			time.Since(began) != 10*time.Second {
			t.Fatalf("after %s: %q", time.Since(began), got)
		}

		<-done
	})
}

func TestTokenPlaces(t *testing.T) {
	t.Parallel()

	for _, full := range []string{network.ModelName, network.AgyOAuthHost} {
		synctest.Test(t, func(t *testing.T) {
			proxy := start(t, echo, network.AgyOAuthHost, network.AgyOAuthHost)
			first := fillHost(t, proxy, full)

			if full == network.ModelName {
				var config tls.Config

				config.RootCAs, config.ServerName = proxy.roots, network.AgyOAuthHost
				conn := tls.Client(proxy.connectHost(t, network.AgyOAuthHost), &config)
				client := agent{Conn: conn, answers: bufio.NewReader(conn)}
				client.send(agyPostHead + "\r\n")

				if got := client.receive(t); got != wantOKReply {
					t.Fatalf("token: %q", got)
				}
			} else {
				client := proxy.dial(t)
				client.send(plain)

				if got := client.receive(t); !strings.HasPrefix(got, "200 ") {
					t.Fatalf("model: %q", got)
				}
			}

			_ = first.Close()

			synctest.Wait()
			proxy.connectHost(t, full)
		})
	}
}

func fillHost(t *testing.T, proxy workload, host string) *llmproxy.Tunnel {
	t.Helper()

	first := proxy.connectHost(t, host)

	for range 15 {
		proxy.connectHost(t, host)
	}

	conn, err := proxy.proxy.Dial(t.Context(), host, 443)
	if conn != nil || !errors.Is(err, llmproxy.ErrBusy) {
		t.Fatalf("17th connection to %s: %v", host, err)
	}

	return first
}

func TestTokenHostNames(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		authority, _ := newCA(t)
		for _, name := range []string{network.ModelName, network.AgyOAuthHost} {
			_, err := llmproxy.New(authority, link(echo), name)
			if err == nil {
				t.Fatalf("accepted %s as a local token host", name)
			}
		}

		proxy := start(t, echo, network.AgyOAuthHost)

		for _, row := range []struct{ tunnel, sni string }{
			{network.AgyOAuthHost, network.ModelName},
			{network.ModelName, network.AgyOAuthHost},
		} {
			var config tls.Config

			config.RootCAs, config.ServerName = proxy.roots, row.sni

			var named x509.HostnameError

			conn := tls.Client(proxy.connectHost(t, row.tunnel), &config)

			err := conn.HandshakeContext(t.Context())
			if err == nil || errors.As(err, &named) {
				t.Fatalf("tunnel %s with SNI %s: %v", row.tunnel, row.sni, err)
			}
		}
	})
}
