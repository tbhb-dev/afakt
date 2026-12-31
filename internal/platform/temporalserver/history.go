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
	"path/filepath"
	"strconv"
	"strings"

	"go.temporal.io/server/common/config"
	"go.temporal.io/server/common/persistence/sql/sqlplugin"
	"go.temporal.io/server/common/testing/freeport"
	"go.temporal.io/server/schema/sqlite"
	"go.temporal.io/server/temporal"

	sqliteplugin "go.temporal.io/server/common/persistence/sql/sqlplugin/sqlite"

	"go.tbhb.dev/afakt/internal/platform/atomicfile"
)

// A Temporal that runs on its own can keep a temporal.db in the same folder.
const (
	historyFile = "builtin-temporal.db"
	portFile    = "builtin-temporal.port"
	lowestPort  = 16384
)

// history returns a database that has the schema and the namespace: the file in folder,
// or one in memory without a folder.
func history(ctx context.Context, folder string) (config.SQL, error) {
	var database config.SQL

	database.PluginName = sqliteplugin.PluginName

	if folder == "" {
		// Temporal sets up the schema of a database in memory itself.
		database.DatabaseName = rand.Text()
		database.ConnectAttributes = map[string]string{"mode": "memory", "cache": "shared"}
	} else {
		path := filepath.Join(folder, historyFile)
		// SQLite reads the name as part of a URI.
		escape := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23")
		database.DatabaseName = escape.Replace(path)
		// With a write-ahead log, a commit waits for the disk once, and with SQLite's
		// rollback journal four times. Temporal commits one change at a time, so on a
		// slow or busy disk its own work holds back the start of a workflow. A commit
		// still survives a power failure.
		database.ConnectAttributes = map[string]string{
			"mode": "rw", "journal_mode": "wal", "synchronous": "full",
		}

		// SQLite would let other accounts read a file that it makes itself. Its
		// log gets the same mode as this file.
		err := atomicfile.Create(path)
		if err == nil {
			err = setUpSchema(ctx, database.DatabaseName)
		}

		if err != nil {
			return database, fmt.Errorf("%s: %w", historyFile, err)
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

var errHistoryBusy = errors.New("another connection still uses the history")

// schemaTransaction is what Temporal writes its schema to, with Exec alone.
type schemaTransaction struct {
	sqlplugin.AdminDB // Nil, because Temporal calls nothing else.

	exec func(statement string, args ...any) error
}

func (s schemaTransaction) Exec(statement string, args ...any) error {
	return s.exec(statement, args...)
}

// setUpSchema fills an empty database, in one transaction. A server that ends in the
// middle leaves it empty.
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

	schema.exec = func(statement string, args ...any) error {
		_, err := transaction.ExecContext(ctx, statement, args...)

		return errors.Join(err)
	}

	err = sqlite.SetupSchemaOnDB(schema)
	if err == nil {
		err = transaction.Commit()
	}

	if err != nil {
		return fmt.Errorf("set up the schema: %w", err)
	}

	return nil
}

// checkpoint moves what the write-ahead log of the history has into its file, so that
// the file of a stopped server is whole by itself. SQLite does this when the last
// connection to a database closes, and Temporal leaves its own open.
func checkpoint(ctx context.Context, name string) error {
	connection, err := sql.Open("sqlite", "file:"+name+"?_pragma=busy_timeout(1000)")
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}

	defer func() { _ = connection.Close() }()

	var busy, logged, moved int

	err = connection.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").
		Scan(&busy, &logged, &moved)
	if err != nil {
		return fmt.Errorf("checkpoint: %w", err)
	}

	if busy != 0 {
		return errHistoryBusy
	}

	return nil
}

// choosePorts returns a port for each service of Temporal, the frontend's first.
func choosePorts(ctx context.Context, folder string, log *slog.Logger) ([]int, error) {
	frontend, err := frontendPort(ctx, folder, log)
	if err != nil {
		return nil, err
	}

	ports := []int{frontend}
	for len(ports) < len(temporal.DefaultServices) {
		// Without a folder, the frontend's port is still free and can come up again.
		if port := freeport.MustGetFreePort(); port != frontend {
			ports = append(ports, port)
		}
	}

	return ports, nil
}

// frontendPort returns a free port. With a folder, it's the same one from one start to
// the next, unless another program has it.
func frontendPort(ctx context.Context, folder string, log *slog.Logger) (int, error) {
	if folder == "" {
		return freeport.MustGetFreePort(), nil
	}

	path := filepath.Join(folder, portFile)

	kept, err := atomicfile.Read(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, fmt.Errorf("read the port from before: %w", err)
	}

	port, err := strconv.Atoi(string(kept))
	if err == nil {
		err = checkFree(ctx, port)
	}

	if err == nil {
		return port, nil
	}

	if len(kept) > 0 {
		log.WarnContext(ctx, "Temporal can't have its port from before, so its address "+
			"is new. Restart the workers with it.", "error", err)
	}

	// Linux, macOS, and Windows give the ports from 32768 on to outgoing connections. Any
	// of these could have the port at the next start, so keep one from below.
	for port = 0; port == 0 || checkFree(ctx, port) != nil; {
		port = lowestPort + freeport.MustGetFreePort()%lowestPort
	}

	err = atomicfile.Replace(path, []byte(strconv.Itoa(port)))
	if err != nil {
		return 0, fmt.Errorf("keep the port: %w", err)
	}

	return port, nil
}

// checkFree returns nil if this process can listen on the port of the loopback address.
func checkFree(ctx context.Context, port int) error {
	listener, err := new(net.ListenConfig).
		Listen(ctx, "tcp", net.JoinHostPort(loopback, strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("listen on the port: %w", err)
	}

	_ = listener.Close()

	return nil
}
