// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// A person replaces a profile's token over the API socket. The workload's next request
// uses the new one, without a restart, though loads of the old one failed meanwhile.
func TestNewTokenReachesWorkload(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	state, values := stateFolder(t), newSlowStore(secretstoretest.NewFake(0))
	createProfile(t, state, values.Fake)

	next, upstream := standIn(t)
	ask := supervisor(t, filepath.Join(state, "link.sock"))
	checking, created := make(chan struct{}), make(chan string, 1)
	send, stop := startSignIns(t, &logs, state, values, func(string) {
		checking <- struct{}{}

		<-checking
	}, upstream)

	go func() { _, answer := send(createRoute, signIn()); created <- answer }()

	<-checking
	values.Fail(secret.ErrSecretStoreLocked)
	ask(http.StatusServiceUnavailable, `{"type":"error"`)
	values.Fail(nil)

	checking <- struct{}{}

	<-values.started
	ask(http.StatusServiceUnavailable, `{"type":"error"`)
	close(values.end)

	_, secretID, _ := strings.Cut(<-created, `"id":"`)
	secretID, _, _ = strings.Cut(secretID, `"`)

	// Until the profile names the new token, the answer says how long to wait.
	text, err := io.ReadAll(ask(http.StatusServiceUnavailable, `{"type":"error"`))
	if err != nil || !strings.Contains(string(text), "after one minute") {
		t.Errorf("a paused load: %s, %v", text, err)
	}

	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(t.Context())
	requireOK(t, err)

	var key llmprofile.Lookup

	key.Ref.Provider, key.Ref.Name = llmprofile.ClaudeCode, "try"
	old, err := store.ReadLLMProfile(t.Context(), defaultProject, key)
	requireOK(t, err)

	_, err = llmprofiles.New(store, store, nil).Update(t.Context(), defaultProject, key,
		old.Profile.ID, old.Profile.Revision, secretID)
	requireOK(t, err)
	requireOK(t, store.Close())

	finish(t, next, ask(http.StatusOK, "one "))
	requireOK(t, stop())
}
