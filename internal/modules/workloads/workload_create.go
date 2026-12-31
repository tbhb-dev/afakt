// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import "time"

// CreateWorkloadRequest is a project's request to create a workload and its first
// instance. Repeating a request key with the same values recovers the original IDs.
type CreateWorkloadRequest struct {
	ProjectID, Name, RequestKey string
	TTL                         time.Duration
	Spec                        Spec
}

// CreatedWorkload identifies a workload and its first instance.
type CreatedWorkload struct{ WorkloadID, InstanceID string }

// Spec is what a workload's caller asked for, as the server stores it.
type Spec struct {
	Resources   SpecResources         `json:"resources"`
	Containers  []SpecContainer       `json:"containers"`
	LLMProfile  string                `json:"llmProfile"`
	Credentials []CredentialReference `json:"credentials"`
}

// SpecResources is the size of the workload's virtual machine.
type SpecResources struct {
	VCPUs  int    `json:"vcpus"`
	Memory string `json:"memory"`
}

// SpecContainer is the main container of a workload.
type SpecContainer struct {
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
}

// GitHubPersonalAccessToken identifies a GitHub token by its name in the
// project's secrets.
type GitHubPersonalAccessToken struct {
	SecretName string `json:"secretName"`
}
