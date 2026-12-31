// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// tokenColumns checks that no column can hold a signed token or a hash of one.
func tokenColumns(t *testing.T, suite *joining) {
	t.Helper()

	rows, err := suite.database.QueryContext(t.Context(), suite.columns)
	must(t, err)

	defer func() { must(t, rows.Close()) }()

	var got []string

	for rows.Next() {
		var column string

		must(t, rows.Scan(&column))
		got = append(got, column)
	}

	must(t, rows.Err())
	slices.Sort(got)

	const want = "created_at expires_at id lasting_public_key updated_at used_at worker_id"
	if strings.Join(got, " ") != want {
		t.Errorf("got the columns %v, want %s", got, want)
	}
}

// newToken checks a token's end and that its ID is random.
func newToken(t *testing.T, suite *joining) {
	t.Helper()

	token := suite.token(t)

	if token.ExpiresAt.Sub(token.CreatedAt) != 5*time.Minute ||
		!token.CreatedAt.Equal(suite.clock.now()) {
		t.Errorf("got a token from %s until %s", token.CreatedAt, token.ExpiresAt)
	}

	// The database's form of the ID shows its version.
	uuid, err := typeid.UUID("worker_token", token.ID)
	must(t, err)

	if uuid[14] != '4' {
		t.Errorf("got the ID %s, want one of version 4", uuid)
	}
}

// tokenList checks the list and the deletion of tokens.
func tokenList(t *testing.T, suite *joining) {
	t.Helper()

	ctx := t.Context()
	first := suite.token(t)

	suite.clock.advance(time.Second)

	second := suite.token(t)
	worker := suite.join(t, joinRequest(second.ID, suite.newKey(t), "studio"))

	listed, err := suite.joins.ListTokens(ctx)
	if err != nil || len(listed) != 2 {
		t.Fatalf("got %v and the tokens %+v", err, listed)

		return
	}

	unused, used := listed[0], listed[1]
	if unused.ID != first.ID || unused.WorkerID != "" || !unused.UsedAt.IsZero() ||
		!unused.ExpiresAt.Equal(first.ExpiresAt) {
		t.Errorf("got the unused token %+v", unused)
	}

	if used.ID != second.ID || used.WorkerID != worker.ID || !used.UsedAt.Equal(suite.clock.now()) {
		t.Errorf("got the used token %+v", used)
	}

	tokenDelete(t, suite, first.ID, second.ID)
}

// tokenDelete deletes the unused one of two tokens, and only that one.
func tokenDelete(t *testing.T, suite *joining, unused, used string) {
	t.Helper()

	ctx := t.Context()

	wantError(t, suite.joins.DeleteToken(ctx, used), workloads.ErrWorkerTokenUsed)
	must(t, suite.joins.DeleteToken(ctx, unused))
	wantError(t, suite.joins.DeleteToken(ctx, unused), workloads.ErrWorkerTokenNotFound)
	wantError(t, suite.joins.DeleteToken(ctx, "none"), workloads.ErrWorkerTokenNotFound)

	request := joinRequest(unused, suite.newKey(t), "attic")
	suite.refused(t, request, workloads.ErrWorkerTokenRefused)

	if left := suite.count(t, "SELECT count(*) FROM worker_tokens"); left != 1 {
		t.Errorf("got %d tokens, want the used one", left)
	}
}

func tokenEnd(t *testing.T, suite *joining) {
	t.Helper()

	key, other := suite.newKey(t), suite.newKey(t)
	used, unused := suite.token(t), suite.token(t)
	worker := suite.join(t, joinRequest(used.ID, key, "studio"))

	suite.clock.advance(workloads.WorkerTokenLifetime - time.Microsecond)

	if again := suite.join(t, joinRequest(used.ID, key, "studio")); again.ID != worker.ID {
		t.Errorf("got %s, want %s", again.ID, worker.ID)
	}

	suite.clock.advance(time.Microsecond)
	suite.refused(t, joinRequest(used.ID, key, "studio"), workloads.ErrWorkerTokenRefused)
	suite.refused(t, joinRequest(unused.ID, other, "attic"), workloads.ErrWorkerTokenRefused)
	suite.refused(t, joinRequest(used.ID, other, "attic"), workloads.ErrWorkerTokenUsed)

	for _, unknown := range []string{"none", typeid.New("worker_token", suite.clock.now(), [10]byte{1})} {
		suite.refused(t, joinRequest(unknown, other, "attic"), workloads.ErrWorkerTokenRefused)
	}
}
