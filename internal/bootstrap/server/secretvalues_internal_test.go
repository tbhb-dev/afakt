// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore"
	"go.tbhb.dev/afakt/internal/config"
)

// A server with a key file keeps a sign-in in its database, and after a restart gives
// the gateway the same value. It uses the system's store on no system, and on Linux
// that one has nothing to give.
func TestSecretInDatabaseAfterRestart(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	key := strings.Repeat("made-up?", 4)
	encoded := base64.StdEncoding.EncodeToString([]byte(key))
	state, path := stateFolder(t), filepath.Join(t.TempDir(), "key")
	requireOK(t, os.WriteFile(path, []byte(encoded+"\n"), 0o600))

	withKey := func(cfg *config.Config) { cfg.SecretKeyFile = path }
	next, upstream := standIn(t)
	send, stop := startSignIns(t, &logs, state, secretstore.New(), func(string) {},
		upstream, withKey)

	_, created := send(createRoute, signIn())

	var record struct {
		ID string `json:"id"`
	}

	requireOK(t, json.Unmarshal([]byte(created), &record))

	_, profile := send("POST /api/v1/llm-profiles",
		fmt.Sprintf(`{"provider":"claude-code","name":"try","secretID":%q}`, record.ID))

	requireOK(t, stop())

	_, stop = startSignIns(t, &logs, state, secretstore.New(), nil, upstream, withKey)

	// The provider checks that it gets the value.
	finish(t, next, supervisor(t, filepath.Join(state, "link.sock"))(http.StatusOK, "one "))
	requireOK(t, stop())

	all := logs.String() + created + profile
	checkNoValue(t, state, all) // The database file is in state.

	if strings.Contains(all, encoded) || strings.Contains(all, key) {
		t.Errorf("the key left its file: %s", all)
	}
}
