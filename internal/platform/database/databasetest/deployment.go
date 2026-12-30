// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package databasetest

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// Deployment checks the ID of a database that was opened twice, that another
// new database has a different one, and that no database gets a second one.
func Deployment(t *testing.T, empty Empty) {
	t.Helper()

	open, inspect := empty(t)

	db, err := open()
	must(t, err)

	identifier := deploymentID(t, db)

	must(t, db.Close())

	reopened, err := open()
	must(t, err)

	t.Cleanup(func() { must(t, reopened.Close()) })

	if again := deploymentID(t, reopened); again != identifier {
		t.Errorf("the ID was %s, and is %s after another start", identifier, again)
	}

	other, _ := opened(t, empty)
	if another := deploymentID(t, other); another == identifier {
		t.Errorf("two databases have the ID %s", identifier)
	}

	const second = `INSERT INTO deployments (id) VALUES ('019b0000-0000-7000-8000-000000000001')`

	_, err = inspect.ExecContext(t.Context(), second)
	if err == nil || !strings.Contains(err.Error(), "is_only") {
		t.Errorf("a second deployment: %v, want an error about is_only", err)
	}
}

// deploymentID wants a UUIDv7 of about now, which SQLite's migration builds itself.
func deploymentID(t *testing.T, db *database.DB) string {
	t.Helper()

	identifier, err := db.DeploymentID(t.Context())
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
