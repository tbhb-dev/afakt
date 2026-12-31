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
