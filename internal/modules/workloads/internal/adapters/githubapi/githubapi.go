// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package githubapi

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/egress"
)

// Host is the one host that gets the token.
const Host = "api.github.com"

const (
	httpsPort = 443
	idleLimit = 90 * time.Second
	// handshakeLimit bounds the TLS handshake with the site, as in Go's own default transport.
	handshakeLimit = 10 * time.Second
)

// Config is what the handler needs.
type Config struct {
	Token handover.Token
	// Dialer looks up Host and connects to it.
	Dialer connections.Dialer
	// Roots are the authorities of the site's certificate. Nil means the system's.
	Roots *x509.CertPool
	Log   *slog.Logger
}

// New returns the handler of the requests that programs send to [Host], inside an encrypted session that has ended
// here. It goes on with a request only if its Host is that name too, and then only with the token, which takes the
// place of any Authorization header. It doesn't follow a redirect.
func New(config Config) http.Handler {
	transport := new(http.Transport) //nolint:forbidigo // GitHub clients retry for themselves.
	// The address of the request never counts: only Host is looked up and dialed.
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return config.Dialer.Dial(ctx, Host, httpsPort)
	}

	var trust tls.Config

	trust.MinVersion, trust.ServerName, trust.RootCAs = tls.VersionTLS12, Host, config.Roots
	transport.TLSClientConfig = &trust
	transport.ForceAttemptHTTP2, transport.DisableCompression = true, true
	transport.IdleConnTimeout, transport.TLSHandshakeTimeout = idleLimit, handshakeLimit

	proxy := new(httputil.ReverseProxy)
	proxy.Transport, proxy.FlushInterval = transport, -1
	// Go's own lines can quote what a program sent.
	proxy.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	proxy.Rewrite = func(request *httputil.ProxyRequest) {
		request.Out.URL.Scheme, request.Out.URL.Host, request.Out.Host = "https", Host, Host
		request.Out.Trailer = nil // A program could put a header of its own there.
		request.Out.Header.Del("Upgrade")
		request.Out.Header.Set("Authorization", "Bearer "+config.Token.Reveal())
	}
	proxy.ErrorHandler = func(writer http.ResponseWriter, request *http.Request, err error) {
		if request.Context().Err() != nil {
			return // The program is gone.
		}

		config.Log.WarnContext(
			request.Context(),
			"a request to GitHub's API failed",
			"reason",
			cause(err),
		)
		refuse(writer, http.StatusBadGateway, "the request to api.github.com failed")
	}

	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case !strings.EqualFold(request.Host, Host) && !strings.EqualFold(request.Host, Host+":443"):
			refuse(
				writer,
				http.StatusMisdirectedRequest,
				"the request has to be for api.github.com",
			)
		case request.Method == http.MethodConnect || request.Header.Get("Upgrade") != "":
			refuse(writer, http.StatusBadRequest, "tunnels and upgrades aren't supported")
		default:
			proxy.ServeHTTP(writer, request)
		}
	})
}

// The errors whose texts the log gets are used as pointers.
var (
	_ error = (*tls.CertificateVerificationError)(nil)
	_ error = (*net.DNSError)(nil)
	_ error = (*net.OpError)(nil)
)

// cause is what the log gets about a request that failed. The text of an error can quote what a program sent, so only
// errors about the connection to the site give theirs.
func cause(err error) string {
	certificate, isCertificate := errors.AsType[*tls.CertificateVerificationError](err)
	lookup, isLookup := errors.AsType[*net.DNSError](err)
	network, isNetwork := errors.AsType[*net.OpError](err)

	switch {
	case isCertificate && certificate != nil:
		return "the site's certificate: " + certificate.Err.Error()
	case isLookup && lookup != nil:
		return lookup.Error()
	case errors.Is(err, egress.ErrDenied):
		return err.Error()
	case isNetwork && network != nil:
		return network.Error()
	}

	return fmt.Sprintf("an error of type %T", err)
}

// refuse answers a request in the shape of GitHub's errors, so that its clients show the message.
func refuse(writer http.ResponseWriter, status int, message string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)

	// Each message is a constant without a quote.
	_, _ = io.WriteString(writer, `{"message":"afakt: `+message+`"}`+"\n")
}
