// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package forge

import "go.tbhb.dev/afakt/internal/platform/history"

// IntegrationKind is the kind of an integration in the history and the events.
const IntegrationKind history.Kind = "integration"

// Integration joins a project to an installation.
type Integration struct {
	ID             string
	ProjectID      string
	ConnectionID   string
	InstallationID string
}
