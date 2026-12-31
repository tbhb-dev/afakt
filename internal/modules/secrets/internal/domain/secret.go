// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package domain has the rules of secrets that need only values.
package domain

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// Deleting again changes only the reason, such as after a late cleanup.
var transitions = map[secrets.State][]secrets.State{ //nolint:gochecknoglobals // Allowed secret transitions.
	secrets.Ready:         {secrets.NeedsRotation, secrets.Missing, secrets.Deleted},
	secrets.Unchecked:     {secrets.Ready, secrets.NeedsRotation, secrets.Missing, secrets.Deleted},
	secrets.NeedsRotation: {secrets.Missing, secrets.Deleted},
	secrets.Missing:       {secrets.Deleted},
	secrets.Deleted:       {secrets.Deleted},
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// CheckName checks the name of a secret against the database's naming rule.
func CheckName(name string) error {
	if !namePattern.MatchString(name) {
		return secrets.ErrInvalidName
	}

	return nil
}

// CheckTransition rejects a state change that the lifecycle doesn't have.
func CheckTransition(from, next secrets.State) error {
	if !slices.Contains(transitions[from], next) {
		return secrets.ErrTransition
	}

	return nil
}

// CheckForWorkload says whether the proxy of a workload can have a secret's value.
func CheckForWorkload(record secrets.Secret) error {
	switch {
	case record.Type != secrets.GitHubToken:
		return secrets.ErrNotAllowed
	case record.State != secrets.Ready && record.State != secrets.Unchecked:
		return fmt.Errorf("%w: %s", secrets.ErrUnusable, record.State)
	}

	return nil
}

// Key is the key of one version of a secret. The deployment ID keeps two
// servers on one machine apart.
func Key(deploymentID, secretID string, version uint64) string {
	return "afakt/" + deploymentID + "/" + secretID + "/" + strconv.FormatUint(version, 10)
}

// ServerKey is the key of one of the server's own keys. It starts apart from [Key], so that
// nothing that goes through the values of secrets, such as Recover, ever sees one.
func ServerKey(deploymentID, name string) string {
	return "afakt-server/" + deploymentID + "/" + name
}
