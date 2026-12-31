// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"
)

// Never: an agent that breaks off for no reason. An answer streams for 20 minutes of the clocks, while each token
// lasts 5, and arrives whole. New requests work all along. The server's check of a token reads the computer's clock,
// so the token that the answer began with has a few seconds left on the server.
func TestWorkloadAPIProxyAnswerOutlastsItsTokens(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	proxy := rig.proxy()
	short := rig.almostRunOut(proxy.token)
	proxy.give(short)

	answer := proxy.stream(t.Context())

	const step = 4 * time.Minute

	// By the proxy's clock, each token runs out in the step after it came.
	for range 5 {
		proxy.clock.Advance(step)
		proxy.renew()
		answer.goesOn(t)
		proxy.answers()
	}

	rig.clock.set(5 * step)
	rig.runsOut(short)
	proxy.answers()
	answer.goesOn(t)
	close(answer.call.pieces)

	rest, err := io.ReadAll(answer.body)
	if err != nil || len(rest) != 0 {
		t.Errorf("the end of the long answer: %q, %v", rest, err)
	}

	proxy.checkNoToken()
}

// Never: one agent that ends the others. Of three open answers, one agent hangs up, the provider breaks one off with an
// error and refuses a new request, and the third one's answer arrives whole.
func TestWorkloadAPIProxyOneAgentAloneEnds(t *testing.T) {
	t.Parallel()

	rig := startModels(t)
	proxy := rig.proxy()

	ctx, hangUp := context.WithCancel(t.Context())
	defer hangUp()

	leaving := proxy.stream(ctx)
	failing := proxy.stream(t.Context())
	staying := proxy.stream(t.Context())

	hangUp()

	select {
	case <-leaving.call.closed:
	case <-time.After(startLimit):
		t.Fatal("the provider's connection is still open after its agent hung up")
	}

	failing.call.pieces <- abort

	rest, err := io.ReadAll(failing.body)
	if err == nil {
		t.Errorf("a broken answer looks whole: %q", rest)
	}

	overloaded := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(writer, "overloaded")
	})
	rig.provider.instead.Store(&overloaded)

	if got := proxy.ask(); got.status != http.StatusServiceUnavailable || got.body != "overloaded" {
		t.Errorf("the provider's error: %s", got)
	}

	rig.provider.instead.Store(nil)
	staying.goesOn(t)
	close(staying.call.pieces)

	rest, err = io.ReadAll(staying.body)
	if err != nil || len(rest) != 0 {
		t.Errorf("the end of the third answer: %q, %v", rest, err)
	}

	proxy.checkNoToken()
}

// Never: a request after a restart that never works again. The server restarts 20 times, between requests and during
// one. An open answer breaks off visibly, and the next request works without a new workload.
func TestWorkloadAPIProxyRestarts(t *testing.T) {
	t.Parallel()

	rig := startModels(t, outsideTemporal(t)...)
	proxy := rig.proxy()

	for restart := range 20 {
		if restart%2 == 0 {
			proxy.restart()
		} else {
			open := proxy.stream(t.Context())

			proxy.restart()

			rest, err := io.ReadAll(open.body)
			if err == nil {
				t.Fatalf("restart %d: the open answer looks whole: %q", restart, rest)
			}
		}

		proxy.answers()
	}

	proxy.checkNoToken()
}
