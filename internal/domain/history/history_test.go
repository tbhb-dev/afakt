// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package history_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/history"
)

const (
	projectID = "project_01kc000000e008000000000001"
	actor     = "actor"
	agentID   = "agent_01kc000000e008000000000001"
)

func valid() history.Change {
	var change history.Change

	change.Kind, change.RecordID, change.ProjectID = history.Project, projectID, projectID
	change.Revision, change.Actor = 1, history.Actor{Kind: history.Operator, ID: ""}
	change.HappenedAt = time.Unix(1, 0)
	change.Fields = []history.Field{{Name: "name", Value: nil}}

	return change
}

func TestCheck(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		edit func(*history.Change)
		want string // Empty for a change that passes.
	}{
		{func(*history.Change) {}, ""},
		{func(c *history.Change) { c.ProjectID = "" }, ""},
		{func(c *history.Change) { c.Actor = history.Actor{Kind: history.Server, ID: ""} }, ""},
		{func(c *history.Change) { c.Actor = history.Actor{Kind: history.Agent, ID: agentID} }, ""},
		{func(c *history.Change) { c.Actor = history.Actor{Kind: history.Account, ID: ""} }, actor},
		{func(c *history.Change) { c.Actor.ID = agentID }, actor},
		{func(c *history.Change) { c.Actor.Kind = "somebody" }, actor},
		{func(c *history.Change) { c.Kind = "Project" }, "kind"},
		{func(c *history.Change) { c.Kind = history.Kind(strings.Repeat("a", 64)) }, "kind"},
		{func(c *history.Change) { c.RecordID = strings.TrimPrefix(projectID, "project_") }, "record ID"},
		{func(c *history.Change) { c.ProjectID = agentID }, "project ID"},
		{func(c *history.Change) { c.Revision = 0 }, "revision"},
		{func(c *history.Change) { c.Reason = strings.Repeat("é", 1024) }, ""},
		{func(c *history.Change) { c.Reason = strings.Repeat("a", 1025) }, "reason"},
		{func(c *history.Change) { c.Reason = "a\x00" }, "reason"},
		{func(c *history.Change) { c.SourceURL = "https://example.com/1" }, ""},
		{func(c *history.Change) { c.SourceURL, c.Revision = "https://example.com/1", 2 }, "source URL"},
		{func(c *history.Change) { c.SourceURL = strings.Repeat("a", 2049) }, "source URL"},
		{func(c *history.Change) { c.HappenedAt = time.Time{} }, "time"},
		{func(c *history.Change) { c.Fields[0].Name = "" }, "fields"},
		{func(c *history.Change) { c.Fields = append(c.Fields, c.Fields[0]) }, "fields"},
	} {
		change := valid()
		test.edit(&change)

		want := "<nil>"
		if test.want != "" {
			want = history.ErrInvalid.Error() + ": " + test.want
		}

		err := change.Check()
		if fmt.Sprint(err) != want || errors.Is(err, history.ErrInvalid) != (test.want != "") {
			t.Errorf("Check(%+v) = %v, want %s", change, err, want)
		}
	}
}

func TestNames(t *testing.T) {
	t.Parallel()

	change := valid()
	change.Kind, change.RecordID, change.ProjectID = "forge-connection", "forge_connection_x", ""

	for got, want := range map[string]string{
		change.Kind.IDPrefix(): "forge_connection",
		change.EventType():     "dev.afakt.forge-connection.changed",
		change.Subject():       "afakt.events._operator.forge-connection.forge_connection_x",
		valid().Subject():      "afakt.events." + projectID + ".project." + projectID,
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
