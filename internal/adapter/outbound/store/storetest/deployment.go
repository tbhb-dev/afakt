// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/typeid"
)

// DeploymentStore is a store that knows its database's own ID.
type DeploymentStore interface {
	DeploymentID(ctx context.Context) (string, error)
}

// Deployment checks the ID of a database that was opened twice, as store and
// reopened, and that another new database has a different one.
func Deployment(t *testing.T, store, reopened, other DeploymentStore, database *sql.DB) {
	t.Helper()

	identifier := deploymentID(t, store)
	if again := deploymentID(t, reopened); again != identifier {
		t.Errorf("the ID was %s, and is %s after another start", identifier, again)
	}

	if another := deploymentID(t, other); another == identifier {
		t.Errorf("two databases have the ID %s", identifier)
	}

	const second = `INSERT INTO deployments (id) VALUES ('019b0000-0000-7000-8000-000000000001')`

	_, err := database.ExecContext(t.Context(), second)
	checkRefusal(t, err, "is_only")
}

// deploymentID wants a UUIDv7 of about now, which SQLite's migration builds itself.
func deploymentID(t *testing.T, store DeploymentStore) string {
	t.Helper()

	identifier, err := store.DeploymentID(t.Context())
	must(t, err)

	uuid, err := typeid.UUID("deployment", identifier)
	must(t, err)

	milliseconds, err := strconv.ParseInt(strings.ReplaceAll(uuid[:13], "-", ""), 16, 64)
	must(t, err)

	age := time.Since(time.UnixMilli(milliseconds)).Abs()
	if age > time.Hour || !regexp.MustCompile(`^.{14}7...-[89ab]`).MatchString(uuid) {
		t.Errorf("%s is %s, %s from now: want a new UUIDv7", identifier, uuid, age)
	}

	return identifier
}
