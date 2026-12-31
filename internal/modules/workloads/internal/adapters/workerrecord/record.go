// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workerrecord keeps what a worker knows about its server and isn't secret,
// in one file in the worker's own folder.
package workerrecord

import (
	"crypto/rand"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/platform/atomicfile"
)

const file = "server.json"

var (
	// ErrNoServer means that the worker has no server.
	ErrNoServer = errors.New("the worker has no server")

	errIncomplete = errors.New(
		"a server needs its address, its trust domain and its trust bundle",
	)
)

// Server is what a worker keeps of its server after a join.
type Server struct {
	Address     string         `json:"address"`
	TrustDomain string         `json:"trustDomain"`
	TrustBundle jsontext.Value `json:"trustBundle"`
	// WorkerID is the ID that the server gave the worker, or empty before that.
	WorkerID string `json:"workerId,omitempty"`
}

func (s *Server) check() error {
	if s.Address == "" || s.TrustDomain == "" || s.TrustBundle.Kind() != '{' {
		return errIncomplete
	}

	return nil
}

// record is the file.
type record struct {
	// KeyID names the item of the worker's lasting key. It stays when the worker
	// forgets its server, so that the worker finds the key again.
	KeyID  string  `json:"keyId,omitempty"`
	Server *Server `json:"server,omitempty"`
}

// Folder is a worker's own folder. Its methods are for one program at a time.
type Folder struct {
	Path string
	// Writer replaces the folder's files. Only tests set it.
	Writer atomicfile.Writer
}

// Read returns the server, or [ErrNoServer].
func (f Folder) Read() (Server, error) {
	var none Server

	kept, err := f.load()

	switch {
	case err != nil:
		return none, err
	case kept.Server == nil:
		return none, ErrNoServer
	default:
		return *kept.Server, nil
	}
}

// Write keeps server in place of the one that the folder has, if it has one.
func (f Folder) Write(server Server) error {
	err := server.check()
	if err != nil {
		return err
	}

	kept, err := f.load()
	if err != nil {
		return err
	}

	kept.Server = &server

	return f.save(kept)
}

// SetTrustBundle replaces the server's trust bundle, and nothing else. It fails with
// [ErrNoServer] without a server.
func (f Folder) SetTrustBundle(bundle jsontext.Value) error {
	server, err := f.Read()
	if err != nil {
		return err
	}

	server.TrustBundle = bundle

	return f.Write(server)
}

// Remove forgets the server. The name of the worker's key stays.
func (f Folder) Remove() error {
	kept, err := f.load()
	if err != nil {
		return err
	}

	kept.Server = nil

	return f.save(kept)
}

// KeyID returns the random ID in the name of the worker's key, and makes one for a
// folder that has none. A file that can't be read is an error, not a new ID.
func (f Folder) KeyID() (string, error) {
	kept, err := f.load()
	if err != nil || kept.KeyID != "" {
		return kept.KeyID, err
	}

	kept.KeyID = rand.Text()

	err = f.save(kept)
	if err != nil {
		return "", err
	}

	return kept.KeyID, nil
}

// load reads the file. A missing one has nothing.
func (f Folder) load() (record, error) {
	var kept, none record

	path := filepath.Join(f.Path, file)
	data, err := atomicfile.Read(path)

	if errors.Is(err, fs.ErrNotExist) {
		return none, nil
	}

	if err == nil {
		err = json.Unmarshal(data, &kept)
	}

	if err == nil && kept.Server != nil {
		err = kept.Server.check()
	}

	if err != nil {
		return none, fmt.Errorf("read the worker's server in %s: %w", path, err)
	}

	return kept, nil
}

func (f Folder) save(kept record) error {
	path := filepath.Join(f.Path, file)

	data, err := json.Marshal(kept)
	if err == nil {
		err = f.Writer.Replace(path, data)
	}

	if err != nil {
		return fmt.Errorf("write the worker's server to %s: %w", path, err)
	}

	return nil
}
