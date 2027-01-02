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
// A stored input is the same value if it has the same size and digest.
type CreateWorkloadRequest struct {
	ProjectID, Name, RequestKey string
	TTL                         time.Duration
	Spec                        JobSpec
}

// CreatedWorkload identifies a workload and its first instance. WeakerIsolation is the
// isolation level that a worker had reported before, or empty without such a worker.
type CreatedWorkload struct{ WorkloadID, InstanceID, WeakerIsolation string }

// JobSpec is the stored specification of a job.
type JobSpec struct {
	Type        string                `json:"type"`
	Resources   JobResources          `json:"resources"`
	Containers  []JobContainer        `json:"containers"`
	LLMProfile  string                `json:"llmProfile"`
	Credentials []CredentialReference `json:"credentials"`
	// Workspace is where the files of /workspace come from. Nil starts empty.
	Workspace *JobWorkspace `json:"workspace,omitempty"`
}

// JobResources is the size of the workload's virtual machine.
type JobResources struct {
	VCPUs  int    `json:"vcpus"`
	Memory string `json:"memory"`
}

// JobContainer is the main container of a job.
type JobContainer struct {
	Name    string   `json:"name"`
	Image   string   `json:"image"`
	Command []string `json:"command"`
	// Stdin keeps the main process's standard input open. It excludes StdinContent.
	Stdin bool `json:"stdin,omitempty"`
	// StdinContent is the stored input that the main process gets as its whole
	// standard input.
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
