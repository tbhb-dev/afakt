// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"io"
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
