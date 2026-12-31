// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// What must never happen to the supervisor's identity.

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// Each refusal that means that the instance is over.
func TestIdentityReadsEachWayToSayThatTheInstanceEnded(t *testing.T) {
	t.Parallel()

	var nothing Grant

	for code, ended := range map[string]bool{
		"InstanceEnded": true, "InstanceSuperseded": true, "InstanceNotCurrent": true,
		"AudienceNotAllowed": false, "Forbidden": false,
	} {
		got := readAnswer(403, fmt.Appendf(nil, `{"code":%q}`, code), nothing, "llm")
		if errors.Is(got.err, ErrInstanceEnded) != ended {
			t.Errorf("403 %s: %v", code, got.err)
		}
	}

	if got := readAnswer(
		500,
		[]byte(`{"code":"InstanceEnded"}`),
		nothing,
		"llm",
	); errors.Is(
		got.err,
		ErrInstanceEnded,
	) {
		t.Error("a 500 ended the instance")
	}
}

// No error quotes an answer, however the answer is wrong.
func TestIdentityNeverQuotesAnAnswer(t *testing.T) {
	t.Parallel()

	const marker = "made-up-value-that-nobody-may-see"

	asked := Grant{
		Token:  serverlink.Token{Value: spiffe.Secret{}, Left: 0},
		Bundle: spiffe.Bundle{},
		Origin: "https://127.0.0.1:1",
	}

	for _, status := range []int{200, 401, 403, 500} {
		for _, body := range []string{
			marker,
			`{"code":"` + marker + `","detail":"` + marker + `"}`,
			`{"tokens":[{"audience":"llm","token":"` + marker + `","expiresInSeconds":"` + marker + `"}]}`,
			`{"tokens":[{"audience":"llm","token":"` + marker + `","expiresInSeconds":300}],"trustBundle":{"` +
				marker + `":1}}`,
			`{"tokens":[{"audience":"llm","token":"` + marker,
		} {
			got := readAnswer(status, []byte(body), asked, "llm")
			if got.err == nil || strings.Contains(got.err.Error(), marker) ||
				got.token.Value.Reveal() != "" {
				t.Errorf("%d %s: %+v", status, body, got.err)
			}
		}
	}
}
