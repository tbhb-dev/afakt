// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strconv"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	api "go.tbhb.dev/afakt/sdk/go/workloads"
)

// credentialsOf is the credential entries of the API as the module has them.
func credentialsOf(entries *[]api.WorkloadCredential) []workloads.CredentialReference {
	if entries == nil {
		return nil
	}

	var refs []workloads.CredentialReference

	for _, credential := range *entries {
		ref := workloads.CredentialReference{
			Name: credential.Name,
			GitHubPersonalAccessToken: workloads.GitHubPersonalAccessToken{
				SecretName: credential.GithubPersonalAccessToken.SecretName,
			},
			Placeholder: nil,
		}
		if credential.Placeholder != nil {
			ref.Placeholder = &workloads.CredentialPlaceholder{
				EnvNames: credential.Placeholder.EnvNames,
				Generate: credential.Placeholder.Generate,
			}
		}

		refs = append(refs, ref)
	}

	return refs
}

// credentialViews is the credential entries as the API shows them, or nil without one.
func credentialViews(refs []workloads.CredentialReference) *[]api.WorkloadCredential {
	if len(refs) == 0 {
		return nil
	}

	views := make([]api.WorkloadCredential, 0, len(refs))
	for _, reference := range refs {
		view := api.WorkloadCredential{
			Name: reference.Name,
			GithubPersonalAccessToken: api.GitHubPersonalAccessToken{
				SecretName: reference.GitHubPersonalAccessToken.SecretName,
			},
			Placeholder: nil,
		}
		if reference.Placeholder != nil {
			view.Placeholder = &api.CredentialPlaceholder{
				EnvNames: reference.Placeholder.EnvNames, Generate: reference.Placeholder.Generate,
			}
		}

		views = append(views, view)
	}

	return &views
}

// fieldFailure answers an error about one field of a spec, or returns nil.
func fieldFailure(err error) error {
	answer := badField(err)
	if answer == nil {
		answer = credentialFailure(err)
	}

	return answer
}

// credentialFailure answers an error about the credentials of a spec, or returns nil.
func credentialFailure(err error) error {
	if field, ok := errors.AsType[*workloads.CredentialFieldError](err); ok {
		return invalidCredentialField(field.Field, field.Reason)
	}

	if errors.Is(err, workloads.ErrCredentialsUnavailable) {
		return problemdetails.New(http.StatusServiceUnavailable, "CredentialsUnavailable",
			"the server can't read the workload's credential references")
	}

	return nil
}

// specRefusal names the field of a spec that the schema would refuse less clearly.
func specRefusal(body []byte) error {
	var spec struct {
		Credentials []struct {
			Placeholder jsontext.Value `json:"placeholder"`
		} `json:"credentials"`
	}

	if json.Unmarshal(body, &spec) == nil {
		for i, credential := range spec.Credentials {
			err := placeholderRefusal(i, credential.Placeholder)
			if err != nil {
				return err
			}
		}
	}

	err := unpinned(body)
	if err != nil {
		return err
	}

	return badWorkspace(body)
}

// placeholderRefusal names fields rejected by the schema without quoting their values.
func placeholderRefusal(index int, raw jsontext.Value) error {
	if len(raw) == 0 {
		return nil
	}

	var placeholder map[string]jsontext.Value

	field := "credentials[" + strconv.Itoa(index) + "].placeholder"
	err := json.Unmarshal(raw, &placeholder)

	switch {
	case err != nil || placeholder == nil:
		return invalidCredentialField(field, "must be an object")
	case placeholder["value"] != nil:
		return invalidCredentialField(field+".value", "is not supported")
	case placeholder["required"] != nil:
		return invalidCredentialField(field+".required", "is not supported")
	}

	requested := workloads.CredentialPlaceholder{
		EnvNames: nil, Generate: string(placeholder["generate"]) == "true",
	}

	err = json.Unmarshal(placeholder["envNames"], &requested.EnvNames)
	if err != nil {
		requested.EnvNames = nil
	}

	err = requested.Check(field, make(map[string]bool))
	if err != nil {
		return failure(err)
	}

	return nil
}

func invalidCredentialField(field, reason string) error {
	return problemdetails.New(http.StatusBadRequest, "InvalidRequest", "the credential is invalid",
		problemdetails.Field{Name: field, Detail: reason})
}
