// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"golang.org/x/mod/semver"
)

// versions returns what to say about the versions after a failed answer from path, or ""
// if they can't explain it. code is "" if the client can't read the answer.
func (c *Client) versions(
	ctx context.Context, path, code string, status int, raw []byte,
) string {
	switch code {
	case "", "invalid-request", "unknown-provider", "unknown-type":
		// An older server gives these codes for a field or a value that it doesn't know.
	default:
		return ""
	}

	switch path {
	case healthPath: // Watch has no time for another question.
		return ""
	case statusPath: // This is the answer already.
		return c.compareStatus(status, raw)
	default:
		return c.otherVersion(ctx)
	}
}

// otherVersion asks the server for its version, and says how it differs from the client's.
// Without a difference or a usable answer, it returns "".
func (c *Client) otherVersion(ctx context.Context) string {
	if c.version == "" {
		return ""
	}

	ctx, cancel := context.WithTimeout(ctx, statusLimit)
	defer cancel()

	ask := call{http.MethodGet, statusPath, nil, statusLimit, maxStatus, false}

	status, _, raw, err := c.send(ctx, ask, "")
	if err != nil {
		return ""
	}

	return c.compareStatus(status, raw)
}

// compareStatus is otherVersion for an answer that's already here.
func (c *Client) compareStatus(status int, raw []byte) string {
	var server struct {
		Version string `json:"version"`
		PID     int    `json:"pid"`
	}

	// This accepts unknown fields, unlike decode, because a newer server can have more of
	// them. maxStatus still limits the answer.
	err := json.Unmarshal(raw, &server)
	if err != nil || status != http.StatusOK || server.PID <= 0 ||
		c.version == "" || server.Version == c.version {
		return ""
	}

	// Neither form can control the terminal.
	valid := semver.IsValid(server.Version)
	if !valid && server.Version != "dev" {
		return ""
	}

	order := 0 // Unknown, as for a dev build.
	if valid && semver.IsValid(c.version) {
		order = semver.Compare(server.Version, c.version)
	}

	return advice(c.version, server.Version, order, server.PID)
}

// advice says what to do about two versions. order is below 0 if the server is older, and
// 0 if nobody knows.
func advice(own, server string, order, pid int) string {
	if order > 0 {
		return fmt.Sprintf("This afakt (%s) is older than the running afakt server (%s). "+
			"Update it.", own, server)
	}

	which := ""
	if pid > 1 { // In a container, the server is process 1. Outside, that's the system.
		which = fmt.Sprintf(", which is process %d,", pid)
	}

	restart := "Stop the server" + which + " and start it again: afakt server start"
	if order < 0 {
		return fmt.Sprintf("The running afakt server (%s) is older than this afakt (%s). %s",
			server, own, restart)
	}

	return fmt.Sprintf("The running afakt server (%s) and this afakt (%s) have different "+
		"versions. %s", server, own, restart)
}
