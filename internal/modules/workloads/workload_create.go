// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"regexp"
	"strconv"
	"time"
)

// CreateWorkloadRequest is a project's request to create a workload and its first
// instance. Repeating a request key with the same values recovers the original IDs.
type CreateWorkloadRequest struct {
	ProjectID, Name, RequestKey string
	TTL                         time.Duration
	Spec                        JobSpec
}

// CreatedWorkload identifies a workload and its first instance.
type CreatedWorkload struct{ WorkloadID, InstanceID string }

// JobSpec is the stored specification of a job.
type JobSpec struct {
	Type        string                `json:"type"`
	Resources   JobResources          `json:"resources"`
	Containers  []JobContainer        `json:"containers"`
	LLMProfile  string                `json:"llmProfile"`
	Credentials []CredentialReference `json:"credentials"`
}

// JobResources is the size of the workload's virtual machine.
type JobResources struct {
	VCPUs  int      `json:"vcpus"`
	Memory string   `json:"memory"`
	Disks  JobDisks `json:"disks"`
}

// JobDisks are the sizes of the writable disks of a job, each with its unit, as
// in 64GiB. In a request, an empty size asks for the server's default. In a
// stored spec, both sizes are there.
type JobDisks struct {
	Workspace string `json:"workspace"`
	Scratch   string `json:"scratch"`
}

// JobContainer is the main container of a job.
type JobContainer struct {
	Name    string   `json:"name"`
	Image   string   `json:"image"`
	Command []string `json:"command"`
	// StdinContent is the stored input that the main process gets as its whole
	// standard input. Nil gives it none.
	StdinContent *ContentRef `json:"stdinContent,omitempty"`
}

// CredentialReference names a credential and the saved secret that supplies it.
type CredentialReference struct {
	Name                      string                    `json:"name"`
	GitHubPersonalAccessToken GitHubPersonalAccessToken `json:"githubPersonalAccessToken"`
	Placeholder               *CredentialPlaceholder    `json:"placeholder,omitempty"`
}

// CredentialPlaceholder requests a generated substitute for the named variables.
type CredentialPlaceholder struct {
	EnvNames []string `json:"envNames"`
	Generate bool     `json:"generate"`
}

// Check reserves the placeholder's names within the spec and reports an invalid field.
func (placeholder CredentialPlaceholder) Check(field string, seen map[string]bool) error {
	if !placeholder.Generate {
		return &CredentialFieldError{Field: field + ".generate", Reason: "must be true"}
	}

	if len(placeholder.EnvNames) == 0 || len(placeholder.EnvNames) > MaxPlaceholderEnvNames {
		return &CredentialFieldError{
			Field: field + ".envNames", Reason: "must contain one to four names",
		}
	}

	for index, name := range placeholder.EnvNames {
		if !ValidPlaceholderEnvName(name) || seen[name] {
			return &CredentialFieldError{
				Field:  field + ".envNames[" + strconv.Itoa(index) + "]",
				Reason: "must be a valid, unique name that afakt does not use",
			}
		}

		seen[name] = true
	}

	return nil
}

// CredentialFieldError identifies an invalid field without quoting its value.
type CredentialFieldError struct {
	Field, Reason string
}

func (e *CredentialFieldError) Error() string { return e.Field + ": " + e.Reason }

func (*CredentialFieldError) Unwrap() error { return ErrInvalidWorkload }

// MaxPlaceholderEnvNames caps the names per credential.
const MaxPlaceholderEnvNames = 4

var placeholderEnvName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// ValidPlaceholderEnvName reports whether afakt can assign a placeholder to the name.
func ValidPlaceholderEnvName(name string) bool {
	switch name {
	case "HOME", "HOSTNAME", "CURL_CA_BUNDLE", "SSL_CERT_FILE", "GIT_SSL_CAINFO",
		"ANTHROPIC_BASE_URL", "CLAUDE_CODE_OAUTH_TOKEN", "NODE_EXTRA_CA_CERTS",
		"CODEX_CA_CERTIFICATE", "CLOUD_CODE_URL", "USER_INFO_OVERRIDE_URL", "AGY_CA_CERT":
		return false
	default:
		return placeholderEnvName.MatchString(name)
	}
}

// GitHubPersonalAccessToken identifies a GitHub token by its name in the
// project's secrets.
type GitHubPersonalAccessToken struct {
	SecretName string `json:"secretName"`
}
