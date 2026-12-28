// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package chart_test renders the server's Helm chart with the pinned Helm
// program, without a cluster or the network.
package chart_test

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const (
	chart = "deploy/helm/afakt-server"
	data  = "test/e2e/chart/testdata/"
	// pgURL is how Helm names the value postgres.url.
	pgURL = "'/postgres/url'"
)

// helm runs the pinned Helm program on the chart, with folders of its own.
func helm(t *testing.T, command string, args ...string) (string, string, error) {
	t.Helper()

	program := os.Getenv("HELM")
	if program == "none" {
		t.Skip("no Helm is pinned for this system")
	}

	args = append([]string{command, chart}, args...)
	home := t.TempDir()

	//nolint:gosec // The test runs the Helm program that Bazel pins.
	cmd := exec.CommandContext(t.Context(), program, args...)
	cmd.Env = []string{
		"HOME=" + home,
		"HELM_CACHE_HOME=" + home,
		"HELM_CONFIG_HOME=" + home,
		"HELM_DATA_HOME=" + home,
	}

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()

	return stdout.String(), stderr.String(), err
}

func TestChartRefusesValues(t *testing.T) {
	t.Parallel()

	// Each case changes the small values. Helm has to name what it refuses.
	for name, test := range map[string]struct{ values, want string }{
		"no PostgreSQL":   {"postgres: {url: null}", "'/postgres': missing property 'url'"},
		"empty address":   {"postgres: {url: ''}", pgURL},
		"no Temporal":     {"temporal: {address: null}", "'/temporal': missing property 'address'"},
		"no namespace":    {"temporal: {namespace: ''}", "'/temporal/namespace'"},
		"no NATS":         {"nats: {url: null}", "'/nats': missing property 'url'"},
		"no secret key":   {"postgres: {passwordSecret: {key: null}}", "missing property 'key'"},
		"no secret name":  {"nats: {credentialsSecret: {name: ''}}", "'/nats/credentialsSecret/name'"},
		"no digest":       {"image: {digest: ''}", "'/image/digest'"},
		"short digest":    {"image: {digest: 'sha256:0123'}", "'/image/digest'"},
		"tag":             {"image: {repository: 'example.com/a:latest'}", "'/image/repository'"},
		"password":        {"postgres: {url: 'postgres://u:hunter2@db/a'}", pgURL},
		"slash":           {"postgres: {url: 'postgres://u:hunter2/@db/a'}", pgURL},
		"direct":          {"postgres: {directUrl: 'postgres://:hunter2@db'}", "'/postgres/directUrl'"},
		"query":           {"postgres: {url: 'postgres://db/a?password=hunter2'}", pgURL},
		"later query":     {"postgres: {url: 'postgres://db/a?x=1&PassWord=hunter2'}", pgURL},
		"encoded key":     {"postgres: {url: 'postgres://db?%70assword=hunter2'}", pgURL},
		"key password":    {"postgres: {url: 'postgres://db?sslpassword=hunter2'}", pgURL},
		"not a URL":       {"postgres: {url: 'host=db password=hunter2'}", pgURL},
		"NATS user":       {"nats: {url: 'nats://hunter2@nats:4222'}", "'/nats/url'"},
		"NATS password":   {"nats: {url: 'nats://u:hunter2@nats:4222'}", "'/nats/url'"},
		"unknown value":   {"replicas: 2", "'replicas' not allowed"},
		"unknown setting": {"postgres: {password: hunter2}", "'password' not allowed"},
		"unknown image":   {"image: {tag: latest}", "'tag' not allowed"},
		"unknown address": {"temporal: {tls: true}", "'tls' not allowed"},
		"unknown NATS":    {"nats: {token: hunter2}", "'token' not allowed"},
		"unknown webhook": {"webhooks: {gitlab: {}}", "'gitlab' not allowed"},
		"unknown secret": {
			"webhooks: {github: {secret: {name: a, key: b, value: hunter2}}}", "'value' not allowed",
		},
		"unknown request": {"resources: {request: {}}", "'request' not allowed"},
		"unknown rule":    {"tolerations: [{keys: a}]", "'keys' not allowed"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			values := filepath.Join(t.TempDir(), "values.yaml")

			err := os.WriteFile(values, []byte(test.values), 0o600)
			if err != nil {
				t.Fatal(err)
			}

			out, message, err := helm(t, "template", "-f", data+"small.values.yaml", "-f", values)
			if err == nil {
				t.Fatalf("Helm renders %s:\n%s", test.values, out)
			}

			if !strings.Contains(message, test.want) || strings.Contains(message, "hunter2") {
				t.Errorf("%s: want %s and no password in:\n%s", test.values, test.want, message)
			}
		})
	}
}

func TestChartLint(t *testing.T) {
	t.Parallel()

	for _, values := range []string{"small", "full"} {
		out, message, err := helm(t, "lint", "--strict", "-f", data+values+".values.yaml")
		if err != nil {
			t.Errorf("lint with the %s values: %v\n%s%s", values, err, out, message)
		}
	}
}

func decode(t *testing.T, text []byte) []map[string]any {
	t.Helper()

	var objects []map[string]any

	for documents := yaml.NewDecoder(bytes.NewReader(text)); ; {
		var object map[string]any

		err := documents.Decode(&object)
		if errors.Is(err, io.EOF) {
			return objects
		}

		if err != nil {
			t.Fatal(err)
		}

		objects = append(objects, object)
	}
}

type pod struct {
	Automount    *bool  `yaml:"automountServiceAccountToken"`
	ServiceLinks *bool  `yaml:"enableServiceLinks"`
	Security     fields `yaml:"securityContext"`
	Containers   []struct {
		Image    string   `yaml:"image"`
		Security fields   `yaml:"securityContext"`
		EnvFrom  []fields `yaml:"envFrom"`
		Env      []struct {
			Name  string `yaml:"name"`
			Value string `yaml:"value"`
			From  fields `yaml:"valueFrom"`
		} `yaml:"env"`
		Mounts []struct {
			Name string `yaml:"name"`
			Path string `yaml:"mountPath"`
		} `yaml:"volumeMounts"`
	} `yaml:"containers"`
	InitContainers []fields `yaml:"initContainers"`
	Volumes        []fields `yaml:"volumes"`
	// Others has the fields that aren't named above, such as hostNetwork.
	Others fields `yaml:",inline"`
}

type fields = map[string]any

func TestChartObjects(t *testing.T) {
	t.Parallel()

	checksums := map[string]string{}

	for _, name := range []string{"small", "full"} {
		out, message, err := helm(t, "template", "--name-template", "afakt-server",
			"-f", data+name+".values.yaml")
		if err != nil {
			t.Fatalf("%v\n%s", err, message)
		}

		want, err := fs.ReadFile(os.DirFS(data), name+".yaml")
		if err != nil {
			t.Fatal(err)
		}

		objects := decode(t, []byte(out))
		if !reflect.DeepEqual(objects, decode(t, want)) {
			t.Errorf("the %s values don't render %s.yaml, but:\n%s", name, name, out)
		}

		var values struct {
			Config string `yaml:"config"`
		}

		text, err := fs.ReadFile(os.DirFS(data), name+".values.yaml")
		if err == nil {
			err = yaml.Unmarshal(text, &values)
		}

		if err != nil {
			t.Fatal(err)
		}

		checksums[checkObjects(t, objects, values.Config)] = name
	}

	if len(checksums) != 2 {
		t.Errorf("another config.toml keeps the pod's checksum: %v", checksums)
	}
}

// checkObjects checks what has to hold for any values, whatever the expected files
// say. It returns the checksum that restarts the pod.
func checkObjects(t *testing.T, objects []map[string]any, config string) string {
	t.Helper()

	var checksum string

	for _, object := range objects {
		switch object["kind"] {
		case "ConfigMap":
			if !reflect.DeepEqual(object["data"], fields{"config.toml": config}) {
				t.Errorf("the ConfigMap holds %v, not the value config", object["data"])
			}
		case "ServiceAccount":
			if object["automountServiceAccountToken"] != false {
				t.Error("the ServiceAccount mounts its token")
			}
		case "Deployment":
			checksum = checkDeployment(t, object)
		}
	}

	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(checksum) {
		t.Errorf("checksum/config is %q", checksum)
	}

	return checksum
}

// checkDeployment returns the checksum of the pod that it checks.
func checkDeployment(t *testing.T, object fields) string {
	t.Helper()

	var deployment struct {
		Spec struct {
			Template struct {
				Metadata struct {
					Annotations map[string]string `yaml:"annotations"`
				} `yaml:"metadata"`
				Spec pod `yaml:"spec"`
			} `yaml:"template"`
		} `yaml:"spec"`
	}

	text, err := yaml.Marshal(object)
	if err == nil {
		err = yaml.Unmarshal(text, &deployment)
	}

	if err != nil {
		t.Fatal(err)
	}

	checkPod(t, deployment.Spec.Template.Spec)

	return deployment.Spec.Template.Metadata.Annotations["checksum/config"]
}

func check(t *testing.T, holds bool, what string) {
	t.Helper()

	if !holds {
		t.Error("the pod breaks: " + what)
	}
}

// checkPod checks the restricted standard for pods, and that each Secret reaches
// the server as a file that only its user and group read.
func checkPod(t *testing.T, spec pod) {
	t.Helper()

	check(t, spec.Automount != nil && !*spec.Automount, "no token")
	check(t, spec.ServiceLinks != nil && !*spec.ServiceLinks, "no service links")

	for _, namespace := range []string{"hostNetwork", "hostPID", "hostIPC"} {
		check(t, spec.Others[namespace] == nil, "no "+namespace)
	}

	check(t, reflect.DeepEqual(spec.Security, fields{
		"runAsNonRoot": true, "runAsUser": 65532, "runAsGroup": 65532, "fsGroup": 65532,
		"seccompProfile": fields{"type": "RuntimeDefault"},
	}), "the user, group and seccomp profile")
	check(t, len(spec.Containers) == 1 && len(spec.InitContainers) == 0, "one container")
	checkContainers(t, spec, checkVolumes(t, spec.Volumes))
}

// checkVolumes returns the names of the volumes that hold a Secret.
func checkVolumes(t *testing.T, volumes []fields) map[string]bool {
	t.Helper()

	secrets := map[string]bool{}

	for _, volume := range volumes {
		name, _ := volume["name"].(string)
		secret, isSecret := volume["secret"].(fields)
		_, isConfig := volume["configMap"]
		_, isEmpty := volume["emptyDir"]

		check(t, len(volume) == 2 && (isSecret || isConfig || isEmpty), "volume types")

		if isSecret {
			secrets[name] = true

			check(t, secret["defaultMode"] == 0o440, "Secret files with the mode 0440")
		}
	}

	return secrets
}

func checkContainers(t *testing.T, spec pod, secrets map[string]bool) {
	t.Helper()

	for _, container := range spec.Containers {
		check(t, regexp.MustCompile(`^[^@]+@sha256:[0-9a-f]{64}$`).MatchString(container.Image),
			"an image by digest")
		check(t, reflect.DeepEqual(container.Security, fields{
			"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true,
			"capabilities": fields{"drop": []any{"ALL"}},
		}), "no privileges, no capabilities and a read-only root")
		check(t, len(container.EnvFrom) == 0, "no variables from a whole object")

		paths := map[string]bool{}
		for _, mount := range container.Mounts {
			paths[mount.Path] = secrets[mount.Name]
		}

		for _, variable := range container.Env {
			_, field := variable.From["fieldRef"]
			check(t, variable.From == nil || field, variable.Name+" without a Secret's content")

			if strings.HasSuffix(variable.Name, "_FILE") {
				folder := filepath.Dir(variable.Value)
				check(t, paths[folder], variable.Name+" names a mounted Secret")
			}
		}
	}
}
