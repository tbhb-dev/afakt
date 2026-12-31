// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import "time"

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
