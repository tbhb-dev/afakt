// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import "time"

// CreateWorkloadRequest is a project's request to create a workload and its first
// instance. Repeating a request key with the same values recovers the original IDs.
type CreateWorkloadRequest struct {
	ProjectID, Name, RequestKey string
	TTL                         time.Duration
	Spec                        JobSpec
}

// DefaultImage is the image of a workload whose caller names none.
const DefaultImage = "ghcr.io/tbhb-dev/afakt-base-alpine:latest"

// CreatedWorkload identifies a workload and its first instance.
type CreatedWorkload struct{ WorkloadID, InstanceID string }

// JobSpec is the stored specification of a job.
type JobSpec struct {
	Type        string                `json:"type"`
	Resources   JobResources          `json:"resources"`
	Containers  []JobContainer        `json:"containers"`
	LLMProfile  string                `json:"llmProfile"`
	Credentials []CredentialReference `json:"credentials"`
	// AllowPrivate lists private IPv4 targets, each as ADDRESS:PORT, that every
	// instance of the workload may reach.
	AllowPrivate []string `json:"allowPrivate,omitempty"`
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
