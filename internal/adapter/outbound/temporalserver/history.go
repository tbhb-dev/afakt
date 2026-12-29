// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.temporal.io/server/common/config"
	"go.temporal.io/server/common/persistence/sql/sqlplugin"
	"go.temporal.io/server/common/testing/freeport"
	"go.temporal.io/server/schema/sqlite"
	"go.temporal.io/server/temporal"

	sqliteplugin "go.temporal.io/server/common/persistence/sql/sqlplugin/sqlite"

	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

const (
	historyFile = "temporal.db"
	portFile    = "temporal.port"
)

// history returns the database with the schema and the namespace: the file in folder, or
// one in memory without a folder.
func history(ctx context.Context, folder string) (config.SQL, error) {
	var database config.SQL

	database.PluginName = sqliteplugin.PluginName

	if folder == "" {
		// Temporal sets up the schema of a database in memory itself.
		database.DatabaseName = rand.Text()
		database.ConnectAttributes = map[string]string{"mode": "memory", "cache": "shared"}
	} else {
		// SQLite reads the name as part of a URI.
		escape := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23")
		database.DatabaseName = escape.Replace(filepath.Join(folder, historyFile))
		database.ConnectAttributes = map[string]string{"mode": "rw"}

		// SQLite would let other accounts read a file that it makes itself. Its
		// journal gets the same mode as this file.
		err := atomicfile.Create(filepath.Join(folder, historyFile))
		if err == nil {
			err = setUpSchema(ctx, database.DatabaseName)
		}

		if err != nil {
			return database, err
		}
	}

	namespaceConfig, err := sqlite.NewNamespaceConfig(clusterName, namespace, false, nil)
	if err == nil {
		// It leaves an existing namespace as it is.
		err = sqlite.CreateNamespaces(&database, namespaceConfig)
	}

	if err != nil {
		return database, fmt.Errorf("create the namespace: %w", err)
	}

	return database, nil
}

// schemaTransaction lets Temporal write its schema in one transaction, with Exec only.
type schemaTransaction struct {
	sqlplugin.AdminDB // Nil, because Temporal calls nothing else.

	ctx context.Context //nolint:containedctx // Exec takes none.
	tx  *sql.Tx
}

func (s schemaTransaction) Exec(statement string, args ...any) error {
	_, err := s.tx.ExecContext(s.ctx, statement, args...)

	return errors.Join(err)
}

// setUpSchema fills an empty database. A server that ends in the middle leaves it empty.
func setUpSchema(ctx context.Context, name string) error {
	connection, err := sql.Open("sqlite", "file:"+name)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}

	defer func() { _ = connection.Close() }()

	transaction, err := connection.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}

	defer func() { _ = transaction.Rollback() }()

	var tables int

	err = transaction.QueryRowContext(ctx,
		"SELECT count(*) FROM sqlite_schema WHERE name = 'namespaces'").Scan(&tables)
	if err != nil || tables > 0 {
		return errors.Join(err)
	}

	var schema schemaTransaction

	schema.ctx, schema.tx = ctx, transaction

	err = sqlite.SetupSchemaOnDB(schema)
	if err == nil {
		err = transaction.Commit()
	}

	if err != nil {
		return fmt.Errorf("set up the schema: %w", err)
	}

	return nil
}

// choosePorts returns a port for each service of Temporal, the frontend's first. With a
// folder, that one stays the same from one start to the next, unless it's taken.
func choosePorts(ctx context.Context, folder string, log *slog.Logger) ([]int, error) {
	// It's open while the others are chosen, so that none of them gets its port.
	listener, err := listenFrontend(ctx, folder, log)
	if err != nil {
		return nil, err
	}

	defer func() { _ = listener.Close() }()

	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		return nil, fmt.Errorf("read the port: %w", err)
	}

	frontend, err := strconv.Atoi(port)
	if err != nil {
		return nil, fmt.Errorf("read the port: %w", err)
	}

	ports := []int{frontend}
	for range temporal.DefaultServices[1:] {
		ports = append(ports, freeport.MustGetFreePort())
	}

	if folder != "" {
		err = atomicfile.Replace(filepath.Join(folder, portFile), []byte(port))
		if err != nil {
			return nil, fmt.Errorf("keep the port: %w", err)
		}
	}

	return ports, nil
}

func listenFrontend(ctx context.Context, folder string, log *slog.Logger) (net.Listener, error) {
	var (
		before []byte
		err    error
		tcp    net.ListenConfig
	)

	if folder != "" {
		//nolint:gosec // The server's own folder.
		before, err = os.ReadFile(filepath.Join(folder, portFile))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("read the port from before: %w", err)
		}
	}

	if len(before) > 0 {
		listener, err := tcp.Listen(ctx, "tcp", net.JoinHostPort(loopback, string(before)))
		if err == nil {
			return listener, nil
		}

		log.WarnContext(ctx, "Temporal can't have its port from before, so its address "+
			"is new. Restart the workers with it.", "error", err)
	}

	listener, err := tcp.Listen(ctx, "tcp", loopback+":0")
	if err != nil {
		return nil, fmt.Errorf("listen: %w", err)
	}

	return listener, nil
}
