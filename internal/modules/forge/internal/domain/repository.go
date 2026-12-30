// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"strings"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// ProjectID returns a project's ID in the form with the prefix. No project has
// an ID that isn't one.
func ProjectID(value string) (string, error) {
	identifier, err := typeid.Parse("project", value)
	if err != nil {
		return "", forge.ErrProjectNotFound
	}

	return identifier, nil
}

// NormalizeRepository checks a new repository, and returns it with the forge's
// address in its one spelling, also at the start of the repository's address.
// Its error names the first wrong field, and never has a value.
func NormalizeRepository(wanted forge.NewRepository) (forge.NewRepository, error) {
	address, err := ParseAddress(wanted.ForgeAddress)
	if err != nil {
		return forge.NewRepository{}, err
	}

	repository, atForge := rebase(wanted.Address, address)

	err = check(
		field{"installation's external ID", isExternalID(wanted.InstallationExternalID)},
		field{"external ID", isExternalID(wanted.ExternalID)},
		field{"name", isName(wanted.Name)},
		field{"address", atForge && len(repository) <= maxAddress && isPrintable(repository)},
	)
	if err != nil {
		return forge.NewRepository{}, err
	}

	wanted.ForgeAddress, wanted.Address = address, repository

	return wanted, nil
}

// rebase puts the forge's address at the start of a repository's address, if
// the repository is at that forge, however its address spells it.
func rebase(repository, forgeAddress string) (string, bool) {
	scheme, rest, _ := strings.Cut(repository, "://")
	host, path, _ := strings.Cut(rest, "/")
	origin, err := ParseAddress(scheme + "://" + host)

	return forgeAddress + "/" + path, err == nil && origin == forgeAddress && path != ""
}
